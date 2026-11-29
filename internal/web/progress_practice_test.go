package web

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"tgbot-skeleton/internal/ai"
)

func TestConversationAlternativeKeepsOriginalTurn(t *testing.T) {
	r, fx := setupLinglowConversationHandlersTest(t)
	id := startConversationSession(t, r, fx)
	call := func(method, path, body string, user int64) *httptest.ResponseRecorder {
		req := setUserIDInContext(httptest.NewRequest(method, fmt.Sprintf("/api/linglow/conversation/sessions/%d/%s", id, path), bytes.NewBufferString(body)), user)
		w := httptest.NewRecorder()
		r.handleLinglowConversationSessionByID(w, req)
		return w
	}
	require.Equal(t, 200, call("POST", "message", `{"text":"Hola"}`, fx.userID).Code)
	path := "alternative?reply_seq=3"
	require.Equal(t, "null", string(bytes.TrimSpace(call("GET", path, "", fx.userID).Body.Bytes())))
	// The provider must see the opening and the replacement, exactly once each.
	requests := make(chan []ai.Message, 4)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			Messages []ai.Message `json:"messages"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		requests <- body.Messages
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"Buenas tardes, ¿qué desea?"}}]}`))
	}))
	defer provider.Close()
	r.aiService = ai.NewService(provider.URL, "npc", "test-key", "", zap.NewNop())
	first := call("POST", path, `{"text":"Buenas tardes"}`, fx.userID)
	require.Equal(t, 200, first.Code, first.Body.String())
	require.Contains(t, first.Body.String(), "Buenas tardes")
	require.JSONEq(t, first.Body.String(), call("GET", path, "", fx.userID).Body.String())
	require.JSONEq(t, first.Body.String(), call("POST", path, `{"text":"Buenas tardes"}`, fx.userID).Body.String())
	require.NotEqual(t, 200, call("GET", path, "", fx.userID+1).Code)
	require.Len(t, requests, 1)
	messages := <-requests
	require.Len(t, messages, 3)
	require.Equal(t, "system", messages[0].Role)
	require.Equal(t, "assistant", messages[1].Role)
	require.Equal(t, ai.Message{Role: "user", Content: "Buenas tardes"}, messages[2])
	var turns, count int
	require.NoError(t, r.db.QueryRow(`SELECT turn_count,(SELECT COUNT(*) FROM conversation_messages WHERE session_id=?) FROM conversation_sessions WHERE id=?`, id, id).Scan(&turns, &count))
	require.Equal(t, 1, turns)
	require.Equal(t, 3, count)
}

func TestProgressVoiceSamplesRepeatAndOwnership(t *testing.T) {
	r, fx := setupLinglowConversationHandlersTest(t)
	call := func(method, query string, body []byte, user int64) *httptest.ResponseRecorder {
		req := setUserIDInContext(httptest.NewRequest(method, "/api/linglow/progress/voice-samples?course_code=es_ru"+query, bytes.NewReader(body)), user)
		w := httptest.NewRecorder()
		r.handleProgressVoiceSamples(w, req)
		return w
	}
	wav := make([]byte, 44+3200)
	copy(wav, "RIFF")
	copy(wav[8:], "WAVEfmt ")
	copy(wav[36:], "data")
	for off, v := range map[int]uint32{4: uint32(len(wav) - 8), 16: 16, 24: 16000, 28: 32000, 40: 3200} {
		binary.LittleEndian.PutUint32(wav[off:], v)
	}
	for off, v := range map[int]uint16{20: 1, 22: 1, 32: 2, 34: 16} {
		binary.LittleEndian.PutUint16(wav[off:], v)
	}
	require.JSONEq(t, `{"samples":[],"next_at":null}`, call("GET", "", nil, fx.userID).Body.String())
	require.Equal(t, 400, call("POST", "&previous_id=0", []byte("bad"), fx.userID).Code)
	first := call("POST", "&previous_id=0", wav, fx.userID)
	require.Equal(t, 200, first.Code, first.Body.String())
	var sample progressVoiceSample
	require.NoError(t, json.Unmarshal(first.Body.Bytes(), &sample))
	query := fmt.Sprintf("&id=%d", sample.ID)
	got := call("GET", query, nil, fx.userID)
	require.Equal(t, "audio/wav", got.Header().Get("Content-Type"))
	require.Equal(t, wav, got.Body.Bytes())
	require.NotEqual(t, 200, call("GET", query, nil, fx.userID+1).Code)
	second := fmt.Sprintf("&previous_id=%d", sample.ID)
	require.Equal(t, 409, call("POST", second, wav, fx.userID).Code)
	_, err := r.db.Exec(`UPDATE progress_voice_samples SET recorded_at=NOW()-INTERVAL '31 days' WHERE id=?`, sample.ID)
	require.NoError(t, err)
	require.Equal(t, 409, call("POST", "&previous_id=0", wav, fx.userID).Code)
	require.Equal(t, 200, call("POST", second, wav, fx.userID).Code)
	var timeline struct {
		Samples []progressVoiceSample `json:"samples"`
	}
	require.NoError(t, json.Unmarshal(call("GET", "", nil, fx.userID).Body.Bytes(), &timeline))
	require.Len(t, timeline.Samples, 2)
	require.Equal(t, sample.ID, timeline.Samples[1].ID)
}
