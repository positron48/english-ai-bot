package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tgbot-skeleton/internal/config"
	"tgbot-skeleton/internal/service"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"go.uber.org/zap"
)

func TestBrowserLoginHTTPGuards(t *testing.T) {
	cfg := &config.Config{WebApp: config.WebAppConfig{RateLimitAuthRequestOTPPerIP: 1, RateLimitBurstMultiplier: 1}}
	r := NewRouter(zap.NewNop(), cfg, nil, nil, nil, nil, nil)
	t.Cleanup(r.rateLimiter.Stop)
	check := func(method, path, body, origin string, expected int) {
		t.Helper()
		req := httptest.NewRequest(method, "/auth/browser/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != expected || strings.Contains(w.Body.String(), "access_token") {
			t.Fatalf("%s %s got %d, want %d", method, path, w.Code, expected)
		}
	}
	check("POST", "poll", "", "", http.StatusServiceUnavailable)
	r.bot = &tgbotapi.BotAPI{Self: tgbotapi.User{UserName: "test_bot"}}
	r.SetBrowserLogins(service.NewBrowserLogins())
	check("POST", "start", "", "https://other.example.test", http.StatusForbidden)
	check("POST", "start", "", "", http.StatusOK)
	check("POST", "start", "", "", http.StatusTooManyRequests)
	check("POST", "poll?secret=ignored", "", "", http.StatusBadRequest)
	check("GET", "poll", "", "", http.StatusMethodNotAllowed)
	check("POST", "poll", "secret=invalid&telegram_id=555", "", http.StatusOK)
	check("POST", "cancel", "secret=invalid", "", http.StatusOK)
}
