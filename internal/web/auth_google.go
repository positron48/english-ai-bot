package web

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"tgbot-skeleton/internal/googleauth"
	"tgbot-skeleton/internal/models"
	"tgbot-skeleton/internal/repository"
)

type googleVerifier interface {
	Verify(context.Context, string, string) (googleauth.Identity, error)
}

// Short-lived, single-use state for the GIS JS callback. Only the nonce is
// passed to Google. The browser keeps state and tickets out of URLs and storage.
type googleAttempt struct {
	owner    int64
	expires  time.Time
	nonce    string
	identity googleauth.Identity
}

type googleSignIn struct {
	clientID string
	verifier googleVerifier
	mu       sync.Mutex
	attempts map[string]googleAttempt
}

func (g *googleSignIn) save(a googleAttempt) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	for k, item := range g.attempts {
		if !item.expires.After(now) {
			delete(g.attempts, k)
		}
	}
	if len(g.attempts) >= 4096 {
		return ""
	}
	key := rand.Text()
	a.expires = now.Add(10 * time.Minute)
	g.attempts[key] = a
	return key
}

// A profile challenge belongs to the account that requested it. A guest
// ticket can also be linked after the user signs into their Telegram account.
func (g *googleSignIn) take(key string, userID int64, verified bool) (googleAttempt, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	a, ok := g.attempts[key]
	if !ok || (a.identity.Subject != "") != verified || (a.owner != userID && (!verified || a.owner != 0)) {
		return googleAttempt{}, false
	}
	delete(g.attempts, key)
	return a, a.expires.After(time.Now())
}

func (r *Router) setupGoogleLoginRoutes() {
	if id := strings.TrimSpace(r.config.WebApp.GoogleClientID); id != "" {
		r.google = &googleSignIn{clientID: id, verifier: googleauth.New(id), attempts: make(map[string]googleAttempt)}
	}
	r.googleRoute("/auth/google/start", r.startGoogle)
	r.googleRoute("/auth/google/verify", r.verifyGoogle)
	r.googleRoute("/auth/google/create", r.finishGoogle)
}

func (r *Router) setupGoogleLinkRoutes(auth *AuthMiddleware) {
	r.googleRoute("/api/auth/google/start", auth.RequireAuth(r.startGoogle))
	r.googleRoute("/api/auth/google/verify", auth.RequireAuth(r.verifyGoogle))
	r.googleRoute("/api/auth/google/link", auth.RequireAuth(r.finishGoogle))
}

func (r *Router) googleRoute(path string, handler http.HandlerFunc) {
	policy := r.getRateLimitPolicy(r.config.WebApp.RateLimitAuthTelegramPerIP, r.config.WebApp.RateLimitBurstMultiplier)
	limit := NewRateLimitMiddleware(r.rateLimiter, r.logger, policy, func(req *http.Request) string { return path + ":" + KeyFuncIP(req) })
	r.mux.Handle(path, http.NewCrossOriginProtection().Handler(limit.Wrap(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if req.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.google == nil || r.getAuthMiddleware() == nil {
			if path == "/auth/google/start" {
				writeJSON(w, map[string]string{"client_id": ""})
				return
			}
			http.Error(w, "Google sign-in unavailable", http.StatusServiceUnavailable)
			return
		}
		req.Body = http.MaxBytesReader(w, req.Body, 16384)
		handler(w, req)
	})))
}

func (r *Router) startGoogle(w http.ResponseWriter, req *http.Request) {
	nonce := rand.Text()
	state := r.google.save(googleAttempt{owner: getUserIDFromContext(req.Context()), nonce: nonce})
	if state == "" {
		http.Error(w, "Try again later", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, map[string]string{"client_id": r.google.clientID, "nonce": nonce, "state": state})
}

func (r *Router) verifyGoogle(w http.ResponseWriter, req *http.Request) {
	var body struct{ State, Credential string }
	if json.NewDecoder(req.Body).Decode(&body) != nil || body.Credential == "" {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	ctx := req.Context()
	owner := getUserIDFromContext(ctx)
	attempt, ok := r.google.take(body.State, owner, false)
	if !ok {
		http.Error(w, "Sign-in expired", http.StatusBadRequest)
		return
	}
	identity, err := r.google.verifier.Verify(ctx, body.Credential, attempt.nonce)
	if err != nil || identity.Subject == "" || identity.Email == "" {
		http.Error(w, "Invalid Google credential", http.StatusBadRequest)
		return
	}
	users := r.getAuthMiddleware().userRepo
	user, err := users.GetUserByGoogleSub(ctx, identity.Subject)
	if err != nil {
		googleFailure(w, err)
		return
	}
	if user != nil {
		if owner != 0 {
			googleFailure(w, repository.ErrIdentityConflict)
			return
		}
		// Update display metadata only after resolving an existing subject.
		if err := users.LinkGoogle(ctx, user.ID, identity.Subject, identity.Email); err != nil {
			googleFailure(w, err)
			return
		}
		r.issueGoogleSession(w, user)
		return
	}
	// No write on first contact. The account owner chooses to keep their
	// Telegram profile or explicitly start a new one.
	ticket := r.google.save(googleAttempt{owner: owner, identity: identity})
	if ticket == "" {
		http.Error(w, "Try again later", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, map[string]string{"status": "unlinked", "ticket": ticket, "email": identity.Email})
}

func (r *Router) finishGoogle(w http.ResponseWriter, req *http.Request) {
	var body struct{ Ticket string }
	if json.NewDecoder(req.Body).Decode(&body) != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	ctx := req.Context()
	owner := getUserIDFromContext(ctx)
	a, ok := r.google.take(body.Ticket, owner, true)
	if !ok {
		http.Error(w, "Confirmation expired", http.StatusBadRequest)
		return
	}
	users := r.getAuthMiddleware().userRepo
	if owner > 0 {
		if err := users.LinkGoogle(ctx, owner, a.identity.Subject, a.identity.Email); err != nil {
			googleFailure(w, err)
			return
		}
		writeJSON(w, map[string]string{"status": "linked"})
		return
	}
	user, err := users.CreateGoogleUser(ctx, a.identity.Subject, a.identity.Email)
	if err != nil {
		googleFailure(w, err)
		return
	}
	r.issueGoogleSession(w, user)
}

func (r *Router) issueGoogleSession(w http.ResponseWriter, user *models.User) {
	access, refresh, err := r.getAuthMiddleware().GenerateTokenPair(user.ID, user.TelegramID)
	if err != nil || access == "" || refresh == "" {
		googleFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"success": true, "status": "approved", "token_type": "Bearer", "access_token": access, "refresh_token": refresh})
}

func googleFailure(w http.ResponseWriter, err error) {
	if errors.Is(err, repository.ErrIdentityConflict) {
		http.Error(w, "Sign-in method already linked", http.StatusConflict)
		return
	}
	http.Error(w, "Could not complete sign-in", http.StatusInternalServerError)
}
