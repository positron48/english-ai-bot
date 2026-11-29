package web

import (
	"database/sql"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"
)

const voiceSampleInterval = 30 * 24 * time.Hour

type progressVoiceSample struct {
	ID         int64     `json:"id"`
	RecordedAt time.Time `json:"recorded_at"`
}

// The browser encodes a mono 16 kHz PCM WAV after trimming leading and trailing silence.
func validProgressWAV(b []byte) bool {
	return len(b) > 44 && (len(b)-44)%2 == 0 && len(b) <= 44+32*32000 &&
		string(b[:4]) == "RIFF" && binary.LittleEndian.Uint32(b[4:8]) == uint32(len(b)-8) &&
		string(b[8:16]) == "WAVEfmt " && binary.LittleEndian.Uint32(b[16:20]) == 16 &&
		binary.LittleEndian.Uint16(b[20:22]) == 1 && binary.LittleEndian.Uint16(b[22:24]) == 1 &&
		binary.LittleEndian.Uint32(b[24:28]) == 16000 && binary.LittleEndian.Uint32(b[28:32]) == 32000 &&
		binary.LittleEndian.Uint16(b[32:34]) == 2 && binary.LittleEndian.Uint16(b[34:36]) == 16 &&
		string(b[36:40]) == "data" && binary.LittleEndian.Uint32(b[40:44]) == uint32(len(b)-44)
}

func (r *Router) handleProgressVoiceSamples(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if req.Method != http.MethodGet && req.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ctx := req.Context()
	user := getUserIDFromContext(ctx)
	course := r.conversationCourseCode(ctx, user, req.URL.Query().Get("course_code"))
	_, uc, _, err := r.resolveConversationCourse(ctx, user, course)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Course not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Could not read course", http.StatusInternalServerError)
		return
	}
	if req.Method == http.MethodPost {
		r.saveProgressVoiceSample(w, req, uc)
		return
	}
	if rawID := req.URL.Query().Get("id"); rawID != "" {
		id, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil || id <= 0 {
			http.Error(w, "Invalid recording", http.StatusBadRequest)
			return
		}
		var data []byte
		err = r.db.QueryRowContext(ctx, `SELECT audio FROM progress_voice_samples WHERE user_course_id=? AND id=?`, uc, id).Scan(&data)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, req)
			return
		}
		if err != nil {
			http.Error(w, "Could not read recording", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(data)
		return
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id,recorded_at FROM progress_voice_samples WHERE user_course_id=? ORDER BY id DESC`, uc)
	if err != nil {
		http.Error(w, "Could not read recordings", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	samples := []progressVoiceSample{}
	for rows.Next() {
		var sample progressVoiceSample
		if err := rows.Scan(&sample.ID, &sample.RecordedAt); err != nil {
			http.Error(w, "Could not read recording", http.StatusInternalServerError)
			return
		}
		samples = append(samples, sample)
	}
	if rows.Err() != nil {
		http.Error(w, "Could not read recordings", http.StatusInternalServerError)
		return
	}
	var due *time.Time
	if len(samples) > 0 {
		next := samples[0].RecordedAt.Add(voiceSampleInterval)
		due = &next
	}
	writeJSON(w, map[string]any{"samples": samples, "next_at": due})
}

func (r *Router) saveProgressVoiceSample(w http.ResponseWriter, req *http.Request, uc int64) {
	previous, err := strconv.ParseInt(req.URL.Query().Get("previous_id"), 10, 64)
	if err != nil || previous < 0 {
		http.Error(w, "Invalid previous recording", http.StatusBadRequest)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, req.Body, 44+32*32000))
	if err != nil || !validProgressWAV(data) {
		http.Error(w, "Invalid recording", http.StatusBadRequest)
		return
	}
	ctx := req.Context()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		http.Error(w, "Database unavailable", http.StatusInternalServerError)
		return
	}
	defer func() { _ = tx.Rollback() }()
	// Serialize the first and subsequent recordings across devices; a stale retry
	// must not create a new sample even if submitted much later.
	if _, err = tx.ExecContext(ctx, `SELECT id FROM user_courses WHERE id=? FOR UPDATE`, uc); err != nil {
		http.Error(w, "Could not save recording", http.StatusInternalServerError)
		return
	}
	var latest progressVoiceSample
	err = tx.QueryRowContext(ctx, `SELECT id,recorded_at FROM progress_voice_samples WHERE user_course_id=? ORDER BY id DESC LIMIT 1`, uc).Scan(&latest.ID, &latest.RecordedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Could not read recordings", http.StatusInternalServerError)
		return
	}
	if previous != latest.ID || time.Now().Before(latest.RecordedAt.Add(voiceSampleInterval)) {
		http.Error(w, "Recording already saved", http.StatusConflict)
		return
	}
	var saved progressVoiceSample
	err = tx.QueryRowContext(ctx, `INSERT INTO progress_voice_samples(user_course_id,audio) VALUES(?,?) RETURNING id,recorded_at`, uc, data).Scan(&saved.ID, &saved.RecordedAt)
	if err != nil || tx.Commit() != nil {
		http.Error(w, "Could not save recording", http.StatusInternalServerError)
		return
	}
	writeJSON(w, struct {
		progressVoiceSample
		NextAt time.Time `json:"next_at"`
	}{saved, saved.RecordedAt.Add(voiceSampleInterval)})
}
