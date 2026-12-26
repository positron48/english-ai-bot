package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"tgbot-skeleton/internal/config"
	"tgbot-skeleton/internal/googleauth"
	"tgbot-skeleton/internal/models"
	"tgbot-skeleton/internal/repository"
	"tgbot-skeleton/internal/testutil"

	"go.uber.org/zap"
)

const (
	googleTestClient     = "web.apps.googleusercontent.com"
	googleTestEmail      = "learner@example.test"
	googleTestBot        = "local-test-bot"
	googleTestTelegramID = 900101
)

// Stub only Google's signature verification. Each credential is bound to the
// nonce the browser received. Two subjects deliberately share a display email.
type googleTestVerifier struct{}

func (googleTestVerifier) Verify(_ context.Context, credential, nonce string) (googleauth.Identity, error) {
	sub, signedNonce, ok := strings.Cut(credential, ":")
	if !ok || nonce == "" || signedNonce != nonce || (sub != "first" && sub != "second") {
		return googleauth.Identity{}, errors.New("invalid test credential")
	}
	return googleauth.Identity{Subject: sub, Email: googleTestEmail}, nil
}

type googleTestResponse struct {
	ClientID      string          `json:"client_id"`
	State         string          `json:"state"`
	Nonce         string          `json:"nonce"`
	Status        string          `json:"status"`
	Ticket        string          `json:"ticket"`
	Email         string          `json:"email"`
	Access        string          `json:"access_token"`
	Refresh       string          `json:"refresh_token"`
	ID            int64           `json:"id"`
	TelegramID    int64           `json:"telegram_id"`
	GoogleEmail   string          `json:"google_email"`
	GoogleEnabled bool            `json:"google_enabled"`
	Tier          models.UserTier `json:"subscription_tier"`
}

type googleTestBrowser struct {
	t      *testing.T
	router *Router
}

func setupGoogleAuth(t *testing.T, clientID string) (*googleTestBrowser, int64) {
	t.Helper()
	db := testutil.SetupTestDB(t)
	logger := zap.NewNop()
	cfg := &config.Config{WebApp: config.WebAppConfig{JWTSecret: "local-google-test", GoogleClientID: clientID}}
	r := NewRouter(logger, cfg, db, nil, nil, nil, nil)
	t.Cleanup(r.rateLimiter.Stop)
	users := repository.NewUserRepository(db, logger)
	member, err := users.GetOrCreateUser(googleTestTelegramID)
	if err != nil {
		t.Fatal(err)
	}
	if err := users.UpdateSubscriptionTier(member.ID, models.TierPro); err != nil {
		t.Fatal(err)
	}
	r.SetDependencies(users, nil, nil, nil, googleTestBot)
	if clientID != "" {
		r.google.verifier = googleTestVerifier{}
	}
	return &googleTestBrowser{t, r}, member.ID
}

func (b *googleTestBrowser) call(path, bearer string, body map[string]string, want int) googleTestResponse {
	b.t.Helper()
	var req *http.Request
	if path == "/api/me" {
		req = httptest.NewRequest(http.MethodGet, path, nil)
	} else {
		if body == nil {
			body = map[string]string{}
		}
		data, err := json.Marshal(body)
		if err != nil {
			b.t.Fatal(err)
		}
		req = httptest.NewRequest(http.MethodPost, path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	return b.send(req, want)
}

func (b *googleTestBrowser) telegram(id int64) googleTestResponse {
	b.t.Helper()
	form := url.Values{"initData": {buildValidInitData(id, googleTestBot)}}
	req := httptest.NewRequest(http.MethodPost, "/auth/telegram", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return b.send(req, 200)
}

func (b *googleTestBrowser) send(req *http.Request, want int) googleTestResponse {
	b.t.Helper()
	path := req.URL.Path
	w := httptest.NewRecorder()
	b.router.ServeHTTP(w, req)
	if w.Code != want {
		b.t.Fatalf("%s: HTTP %d, want %d", path, w.Code, want)
	}
	var out googleTestResponse
	if want != http.StatusOK {
		if bytes.Contains(w.Body.Bytes(), []byte("access_token")) || bytes.Contains(w.Body.Bytes(), []byte("refresh_token")) {
			b.t.Fatalf("%s disclosed a session on failure", path)
		}
		return out
	}
	if strings.Contains(path, "/auth/google/") && w.Header().Get("Cache-Control") != "no-store" {
		b.t.Fatalf("%s allows caching sign-in data", path)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		b.t.Fatalf("%s: %v", path, err)
	}
	return out
}

func (b *googleTestBrowser) start(bearer string) googleTestResponse {
	b.t.Helper()
	path := "/auth/google/start"
	if bearer != "" {
		path = "/api" + path
	}
	s := b.call(path, bearer, nil, 200)
	if s.ClientID != googleTestClient || s.Nonce == "" || s.State == "" {
		b.t.Fatal("incomplete Google challenge")
	}
	return s
}

func (b *googleTestBrowser) verify(bearer, sub string, want int) googleTestResponse {
	b.t.Helper()
	s := b.start(bearer)
	path := "/auth/google/verify"
	if bearer != "" {
		path = "/api" + path
	}
	return b.call(path, bearer, map[string]string{"credential": sub + ":" + s.Nonce, "state": s.State}, want)
}

func (b *googleTestBrowser) ticket(bearer, sub string) map[string]string {
	b.t.Helper()
	result := b.verify(bearer, sub, 200)
	if result.Status != "unlinked" || result.Email != googleTestEmail || result.Ticket == "" || result.Access != "" || result.Refresh != "" {
		b.t.Fatal("expected a pending identity without a session")
	}
	return map[string]string{"ticket": result.Ticket}
}

func (b *googleTestBrowser) userCount(want int) {
	b.t.Helper()
	var count int
	if err := b.router.db.QueryRow("SELECT count(*) FROM users").Scan(&count); err != nil {
		b.t.Fatal(err)
	}
	if count != want {
		b.t.Fatalf("found %d users, want %d", count, want)
	}
}

func (b *googleTestBrowser) profile(session googleTestResponse, id, telegramID int64, tier models.UserTier) {
	b.t.Helper()
	if session.Access == "" || session.Refresh == "" {
		b.t.Fatal("missing session tokens")
	}
	me := b.call("/api/me", session.Access, nil, 200)
	if me.ID != id || me.TelegramID != telegramID || me.Tier != tier || !me.GoogleEnabled || me.GoogleEmail != googleTestEmail {
		b.t.Fatalf("unexpected profile: user %d, Telegram %d, tier %s, Google enabled %v", me.ID, me.TelegramID, me.Tier, me.GoogleEnabled)
	}
}

func TestGoogleAuthLinkExistingTelegramAccount(t *testing.T) {
	b, member := setupGoogleAuth(t, googleTestClient)
	otp := repository.NewWebOTPRepository(b.router.db, zap.NewNop())
	b.router.SetOTPRepo(otp)
	code, _, err := otp.GenerateOTP(member, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	pending := b.ticket("", "first")
	b.userCount(1)
	telegram := b.telegram(googleTestTelegramID)
	linked := b.call("/api/auth/google/link", telegram.Access, pending, 200)
	if linked.Status != "linked" || linked.Access != "" || linked.Refresh != "" {
		t.Fatal("link must keep the original session")
	}
	b.call("/api/auth/google/link", telegram.Access, pending, 400)
	b.call("/auth/google/create", "", pending, 400)
	b.profile(telegram, member, googleTestTelegramID, models.TierPro)
	// Both a refresh token and a Telegram code issued before linking still
	// resolve the same profile. A used code must remain single-use.
	b.profile(b.call("/auth/refresh", "", map[string]string{"refresh_token": telegram.Refresh}, 200), member, googleTestTelegramID, models.TierPro)
	useCode := func(want int) googleTestResponse {
		form := url.Values{"user_id": {strconv.FormatInt(member, 10)}, "code": {code}}
		req := httptest.NewRequest(http.MethodPost, "/auth/otp", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return b.send(req, want)
	}
	b.profile(useCode(200), member, googleTestTelegramID, models.TierPro)
	useCode(401)
	login := b.verify("", "first", 200)
	if login.Status != "approved" || login.Ticket != "" {
		t.Fatal("expected direct sign-in")
	}
	b.profile(login, member, googleTestTelegramID, models.TierPro)
	refreshed := b.call("/auth/refresh", "", map[string]string{"refresh_token": login.Refresh}, 200)
	b.profile(refreshed, member, googleTestTelegramID, models.TierPro)
	b.profile(b.telegram(googleTestTelegramID), member, googleTestTelegramID, models.TierPro)
	b.userCount(1)
}

func TestGoogleAuthExplicitRegistrationAndSameEmail(t *testing.T) {
	b, member := setupGoogleAuth(t, googleTestClient)
	telegram := b.telegram(googleTestTelegramID)
	first := b.ticket(telegram.Access, "first")
	b.call("/api/auth/google/link", telegram.Access, first, 200)
	// Another subject with this exact email must not inherit the Pro account.
	ticket := b.ticket("", "second")
	b.userCount(1)
	created := b.call("/auth/google/create", "", ticket, 200)
	if created.Status != "approved" {
		t.Fatal("registration did not issue a session")
	}
	b.call("/auth/google/create", "", ticket, 400)
	newID := b.call("/api/me", created.Access, nil, 200).ID
	if newID == 0 || newID == member {
		t.Fatal("two Google subjects shared an account")
	}
	b.profile(created, newID, 0, models.TierFree)
	b.profile(b.call("/auth/refresh", "", map[string]string{"refresh_token": created.Refresh}, 200), newID, 0, models.TierFree)
	b.profile(b.verify("", "second", 200), newID, 0, models.TierFree)
	b.profile(b.verify("", "first", 200), member, googleTestTelegramID, models.TierPro)
	b.verify(telegram.Access, "second", 409)
	b.userCount(2)
}

func TestGoogleAuthBoundChallengesAndConflicts(t *testing.T) {
	b, member := setupGoogleAuth(t, googleTestClient)
	primary := b.telegram(googleTestTelegramID).Access
	secondary := b.telegram(googleTestTelegramID + 1).Access
	s := b.start(primary)
	b.call("/api/auth/google/verify", secondary, map[string]string{"credential": "first:" + s.Nonce, "state": s.State}, 400)
	b.call("/api/auth/google/link", secondary, b.ticket(primary, "first"), 400)
	b.call("/auth/google/create", "", b.ticket(primary, "first"), 400)
	// A second browser claimed this Google subject after the first verification.
	waiting := b.ticket("", "first")
	registration := b.ticket("", "first")
	b.call("/api/auth/google/link", primary, b.ticket(primary, "first"), 200)
	b.call("/api/auth/google/link", secondary, waiting, 409)
	b.call("/auth/google/create", "", registration, 409)
	b.call("/api/auth/google/link", primary, b.ticket("", "second"), 409)
	b.profile(b.verify("", "first", 200), member, googleTestTelegramID, models.TierPro)
	if b.call("/api/me", secondary, nil, 200).GoogleEmail != "" {
		t.Fatal("wrong account was linked")
	}
	b.userCount(2)
}

func TestGoogleAuthGuards(t *testing.T) {
	b, _ := setupGoogleAuth(t, googleTestClient)
	for _, action := range []string{"start", "verify", "link"} {
		b.call("/api/auth/google/"+action, "", nil, 401)
	}
	for _, path := range []string{
		"/auth/google/start", "/auth/google/verify", "/auth/google/create",
		"/api/auth/google/start", "/api/auth/google/verify", "/api/auth/google/link",
	} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		req.Header.Set("Origin", "https://other.example.test")
		b.send(req, http.StatusForbidden)
		b.send(httptest.NewRequest(http.MethodGet, path, nil), http.StatusMethodNotAllowed)
	}

	s := b.start("")
	b.call("/auth/google/create", "", map[string]string{"ticket": s.State}, 400)
	data := map[string]string{"credential": "first:" + s.Nonce, "state": s.State}
	verified := b.call("/auth/google/verify", "", data, 200)
	b.call("/auth/google/verify", "", data, 400)
	data["state"] = verified.Ticket
	b.call("/auth/google/verify", "", data, 400)
	b.verify("", "invalid", 400)
	s = b.start("")
	b.call("/auth/google/verify", "", map[string]string{"credential": "first:other-nonce", "state": s.State}, 400)
	b.userCount(1)
}

func TestGoogleAuthDisabled(t *testing.T) {
	b, _ := setupGoogleAuth(t, "")
	s := b.call("/auth/google/start", "", nil, 200)
	if s.ClientID != "" || s.State != "" || s.Nonce != "" {
		t.Fatal("disabled Google issued a challenge")
	}
	b.call("/auth/google/verify", "", nil, 503)
	b.call("/auth/google/create", "", nil, 503)
	telegram := b.telegram(googleTestTelegramID)
	if b.call("/api/me", telegram.Access, nil, 200).GoogleEnabled {
		t.Fatal("profile reports a disabled integration as enabled")
	}
}

func TestGoogleAttemptsExpire(t *testing.T) {
	g := &googleSignIn{attempts: make(map[string]googleAttempt)}
	expired := time.Now().Add(-time.Minute)
	g.attempts["challenge"] = googleAttempt{expires: expired, nonce: "unused"}
	g.attempts["ticket"] = googleAttempt{expires: expired, identity: googleauth.Identity{Subject: "verified"}}
	if _, ok := g.take("challenge", 0, false); ok {
		t.Fatal("expired challenge accepted")
	}
	if _, ok := g.take("ticket", 123, true); ok {
		t.Fatal("expired proposal could be linked")
	}
	g.attempts["abandoned"] = googleAttempt{expires: expired}
	fresh := g.save(googleAttempt{owner: 123, nonce: "fresh"})
	if len(g.attempts) != 1 || fresh == "" {
		t.Fatal("abandoned attempts not cleared")
	}
	if _, ok := g.take(fresh, 456, false); ok {
		t.Fatal("challenge switched profiles")
	}
	if a, ok := g.take(fresh, 123, false); !ok || a.nonce != "fresh" {
		t.Fatal("another profile consumed the challenge")
	}
}
