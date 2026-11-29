package web

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"tgbot-skeleton/internal/ai"
)

type conversationAlternative struct {
	Text  string `json:"text"`
	Reply string `json:"reply"`
}

// A comparison belongs to one confirmed turn. It can also be read from a journey,
// but never changes its cursor, canonical history, or task and activity counters.
func (r *Router) handleConversationAlternative(w http.ResponseWriter, req *http.Request, sessionID, userID int64) {
	seq, err := strconv.Atoi(req.URL.Query().Get("reply_seq"))
	if err != nil || seq < 2 {
		http.Error(w, "Invalid reply sequence", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(req.Context(), 45*time.Second)
	defer cancel()
	query := `SELECT reply.id, reply.alternative, s.scenario_id, c.code, c.target_lang
		FROM conversation_messages reply
		JOIN conversation_messages learner ON learner.session_id=reply.session_id AND learner.seq=reply.seq-1 AND learner.role='user'
		JOIN conversation_sessions s ON s.id=reply.session_id
		JOIN user_courses uc ON uc.id=s.user_course_id
		JOIN courses c ON c.id=uc.course_id
		WHERE s.id=? AND uc.user_id=? AND reply.seq=? AND reply.role='assistant'`
	var id, scenarioID int64
	var saved []byte
	var course, lang string
	err = r.db.QueryRowContext(ctx, query, sessionID, userID, seq).Scan(&id, &saved, &scenarioID, &course, &lang)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Reply unavailable", http.StatusConflict)
		return
	}
	if err != nil {
		http.Error(w, "Could not read reply", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	if len(saved) > 0 {
		writeJSON(w, json.RawMessage(saved))
		return
	}
	if req.Method == http.MethodGet {
		writeJSON(w, nil)
		return
	}

	var body struct {
		Text string `json:"text"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, req.Body, 16<<10)).Decode(&body) != nil {
		http.Error(w, "Invalid text", http.StatusBadRequest)
		return
	}
	text := strings.TrimSpace(strings.ReplaceAll(body.Text, ai.ControlSentinel, ""))
	if text == "" || utf8.RuneCountInString(text) > 1500 {
		http.Error(w, "Invalid text length", http.StatusBadRequest)
		return
	}
	svc := r.aiSvc()
	if svc == nil {
		http.Error(w, "Conversation AI unavailable", http.StatusServiceUnavailable)
		return
	}
	scenario, err := r.conversationRepo.GetScenarioByID(ctx, scenarioID)
	if err != nil || scenario == nil {
		http.Error(w, "Scenario unavailable", http.StatusInternalServerError)
		return
	}
	// Exclude BOTH sides of the original turn before substituting the alternative.
	rows, err := r.db.QueryContext(ctx, `SELECT role,content FROM (
		SELECT seq,role,content FROM conversation_messages WHERE session_id=? AND seq<? AND role IN ('user','assistant')
		ORDER BY seq DESC LIMIT ?) prior ORDER BY seq`, sessionID, seq-1, conversationHistoryLimit)
	if err != nil {
		http.Error(w, "Could not read history", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	var history []ai.Message
	for rows.Next() {
		var m ai.Message
		if err := rows.Scan(&m.Role, &m.Content); err != nil {
			http.Error(w, "Could not read history", http.StatusInternalServerError)
			return
		}
		history = append(history, m)
	}
	if rows.Err() != nil {
		http.Error(w, "Could not read history", http.StatusInternalServerError)
		return
	}
	// Claim just this turn across devices and pods. The short, renewable-on-retry
	// lease lets the provider run without holding a database connection.
	var started time.Time
	err = r.db.QueryRowContext(ctx, `UPDATE conversation_messages SET alternative_started_at=clock_timestamp()
		WHERE id=? AND alternative IS NULL
		AND (alternative_started_at IS NULL OR alternative_started_at < NOW()-INTERVAL '1 minute')
		AND NOT EXISTS (SELECT 1 FROM conversation_messages WHERE session_id=? AND seq>?)
		RETURNING alternative_started_at`, id, sessionID, seq).Scan(&started)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Reply is busy or the conversation has advanced", http.StatusConflict)
		return
	}
	if err != nil {
		http.Error(w, "Could not reserve reply", http.StatusInternalServerError)
		return
	}
	savedReply := false
	defer func() {
		if savedReply {
			return
		}
		cleanup, done := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer done()
		_, _ = r.db.ExecContext(cleanup, `UPDATE conversation_messages SET alternative_started_at=NULL
			WHERE id=? AND alternative_started_at=?`, id, started)
	}()
	result, err := svc.ConversationTurnSplit(ctx, ai.ConversationTurnSplitInput{
		NPCPrompt: buildNPCReplyPrompt(svc.ConversationNPCPromptForCourse(course), lang, scenario, false),
		History:   history, UserMessage: text, MaxTokens: 500,
	})
	if err != nil || strings.TrimSpace(result.VisibleContent) == "" {
		http.Error(w, "NPC reply unavailable", http.StatusBadGateway)
		return
	}
	alt := conversationAlternative{Text: text, Reply: result.VisibleContent}
	raw, err := json.Marshal(alt)
	if err != nil {
		http.Error(w, "Could not encode reply", http.StatusInternalServerError)
		return
	}
	var stored int64
	err = r.db.QueryRowContext(ctx, `UPDATE conversation_messages
		SET alternative=CAST(? AS jsonb), alternative_started_at=NULL
		WHERE id=? AND alternative_started_at=? RETURNING id`, string(raw), id, started).Scan(&stored)
	if err != nil {
		http.Error(w, "Could not save alternative", http.StatusInternalServerError)
		return
	}
	savedReply = true
	writeJSON(w, alt)
}
