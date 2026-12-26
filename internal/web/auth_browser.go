package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tgbot-skeleton/internal/repository"
	"tgbot-skeleton/internal/service"
)

// SetBrowserLogins enables browser challenges only where the bot can receive
// trusted Telegram updates. The public webhook handler must never approve them.
func (r *Router) SetBrowserLogins(logins *service.BrowserLogins) {
	r.browserLogins = logins
}

func (r *Router) setupBrowserLoginRoutes() {
	protection := http.NewCrossOriginProtection()
	for _, path := range []string{"/auth/browser/start", "/auth/browser/poll", "/auth/browser/cancel"} {
		limit := r.browserLoginLimit(path, KeyFuncIP)
		r.mux.Handle(path, protection.Handler(limit.Wrap(r.handleBrowserLogin)))
	}
}

func (r *Router) setupTelegramLinkRoutes(auth *AuthMiddleware) {
	protection := http.NewCrossOriginProtection()
	for _, path := range []string{"/api/auth/telegram/start", "/api/auth/telegram/poll", "/api/auth/telegram/cancel"} {
		limit := r.browserLoginLimit(path, KeyFuncIPAndUserIDFromContext)
		r.mux.Handle(path, protection.Handler(auth.RequireAuth(limit.Wrap(r.handleTelegramLink))))
	}
}

func (r *Router) browserLoginLimit(path string, key func(*http.Request) string) *RateLimitMiddleware {
	// Polling at two-second intervals needs its own bucket to leave OTP and
	// Mini App rate limits untouched, including behind a shared NAT.
	policy := r.getRateLimitPolicy(r.config.WebApp.RateLimitAuthRequestOTPPerIP, r.config.WebApp.RateLimitBurstMultiplier)
	if strings.HasSuffix(path, "/poll") {
		policy = RateLimitPolicy{RequestsPerWindow: 300, WindowDuration: time.Minute, BurstSize: 300}
	}
	return NewRateLimitMiddleware(r.rateLimiter, r.logger, policy, func(req *http.Request) string {
		return path + ":" + key(req)
	})
}

func (r *Router) browserLoginReady(w http.ResponseWriter, req *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	if req.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return false
	}
	if r.browserLogins == nil || r.bot == nil || r.bot.Self.UserName == "" {
		http.Error(w, "Browser login unavailable", http.StatusServiceUnavailable)
		return false
	}
	return true
}

func (r *Router) writeBrowserChallenge(w http.ResponseWriter, prefix, id, secret, code string, ok bool) {
	if !ok {
		http.Error(w, "Browser login unavailable", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, map[string]any{
		"url":    "https://t.me/" + r.bot.Self.UserName + "?start=" + prefix + id,
		"secret": secret, "code": code, "expires_in": int(service.BrowserLoginTTL / time.Second),
	})
}

func browserSecret(w http.ResponseWriter, req *http.Request) string {
	// Never accept credentials from a URL.
	req.Body = http.MaxBytesReader(w, req.Body, 4096)
	secret := req.PostFormValue("secret")
	if secret == "" {
		http.Error(w, "Missing browser secret", http.StatusBadRequest)
	}
	return secret
}

func (r *Router) handleBrowserLogin(w http.ResponseWriter, req *http.Request) {
	if !r.browserLoginReady(w, req) {
		return
	}
	if req.URL.Path == "/auth/browser/start" {
		id, secret, code, ok := r.browserLogins.Start()
		r.writeBrowserChallenge(w, service.BrowserLoginPrefix, id, secret, code, ok)
		return
	}
	secret := browserSecret(w, req)
	if secret == "" {
		return
	}
	status, telegramID, username := r.browserLogins.Poll(secret, req.URL.Path == "/auth/browser/cancel")
	if status != "approved" {
		writeJSON(w, map[string]string{"status": status})
		return
	}
	r.issueTelegramSession(w, telegramID, &username)
}

func (r *Router) handleTelegramLink(w http.ResponseWriter, req *http.Request) {
	if !r.browserLoginReady(w, req) {
		return
	}
	userID := getUserIDFromContext(req.Context())
	if userID <= 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	users, ok := r.userRepo.(*repository.UserRepository)
	if !ok || users == nil {
		http.Error(w, "Telegram linking unavailable", http.StatusServiceUnavailable)
		return
	}
	if req.URL.Path == "/api/auth/telegram/start" {
		user, err := users.GetUserByID(userID)
		if err != nil {
			http.Error(w, "Could not read profile", http.StatusInternalServerError)
			return
		}
		email, err := users.GoogleEmail(req.Context(), userID)
		if err != nil {
			http.Error(w, "Could not read profile", http.StatusInternalServerError)
			return
		}
		if user == nil || user.TelegramID != 0 || email == "" {
			http.Error(w, "Profile cannot link Telegram", http.StatusConflict)
			return
		}
		id, secret, code, ok := r.browserLogins.StartLink(userID)
		r.writeBrowserChallenge(w, service.BrowserLinkPrefix, id, secret, code, ok)
		return
	}

	secret := browserSecret(w, req)
	if secret == "" {
		return
	}
	var confirmID int64
	cancel := req.URL.Path == "/api/auth/telegram/cancel"
	if raw := req.PostFormValue("confirm"); !cancel && raw != "" {
		var err error
		confirmID, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || confirmID <= 0 {
			http.Error(w, "Invalid confirmation", http.StatusBadRequest)
			return
		}
	}
	status, telegramID, username := r.browserLogins.PollLink(secret, userID, confirmID, cancel)
	switch status {
	case "confirm":
		writeJSON(w, map[string]any{"status": status, "telegram_id": telegramID, "telegram_username": username})
		return
	case "approved":
		// Only the identity from a trusted private Telegram chat is persisted.
		err := users.LinkTelegram(req.Context(), userID, telegramID, username)
		if errors.Is(err, repository.ErrIdentityConflict) {
			http.Error(w, "Telegram account already linked", http.StatusConflict)
			return
		}
		if err != nil {
			http.Error(w, "Could not link Telegram", http.StatusInternalServerError)
			return
		}
		status = "linked"
	}
	writeJSON(w, map[string]string{"status": status})
}
