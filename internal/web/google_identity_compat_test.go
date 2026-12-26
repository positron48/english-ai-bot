package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tgbot-skeleton/internal/config"
	"tgbot-skeleton/internal/repository"
	"tgbot-skeleton/internal/testutil"

	"go.uber.org/zap"
)

func TestGoogleIdentityAccessAndRefresh(t *testing.T) {
	db := testutil.SetupTestDB(t)
	log := zap.NewNop()
	users := repository.NewUserRepository(db, log)
	google, err := users.CreateGoogleUser(t.Context(), "member", "member@example.test")
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{WebApp: config.WebAppConfig{JWTSecret: "test-only", OTPTTLSeconds: 300}}
	r := NewRouter(log, cfg, db, nil, nil, nil, nil)
	r.SetDependencies(users, nil, nil, nil, "test-only")
	t.Cleanup(r.rateLimiter.Stop)
	otp := repository.NewWebOTPRepository(db, log)
	r.SetOTPRepo(otp)
	ctx := context.WithValue(t.Context(), userIDKey, google.ID)
	if r.IsSuperAdmin(ctx) || r.HasPermission(ctx, PermissionFullAccess) {
		t.Fatal("unconfigured administrator matched a Google-only user")
	}

	_, refresh, err := r.authMiddleware.GenerateTokenPair(google.ID, google.TelegramID)
	if err != nil {
		t.Fatal(err)
	}
	post := func(path, body, contentType string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", contentType)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s returned %d, want %d", path, w.Code, want)
		}
		return w
	}
	response := post("/auth/refresh", fmt.Sprintf(`{"refresh_token":%q}`, refresh), "application/json", http.StatusOK)
	var session struct {
		Access string `json:"access_token"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	id, categories, err := r.authMiddleware.jwtService.ValidateToken(session.Access)
	if err != nil || id != google.ID || len(categories) != 0 {
		t.Fatal("refreshed JWT has unexpected owner or permissions")
	}

	admin := func(token string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("admin/users returned %d, want %d", w.Code, want)
		}
		return w
	}
	admin(session.Access, http.StatusForbidden)
	owner, err := users.GetOrCreateUser(117099)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Admin.TelegramID = owner.TelegramID
	ownerToken, _, err := r.authMiddleware.GenerateTokenPair(owner.ID, owner.TelegramID)
	if err != nil {
		t.Fatal(err)
	}
	list := admin(ownerToken, http.StatusOK)
	var data struct {
		Users []struct {
			ID int64 `json:"id"`
		} `json:"users"`
	}
	if json.Unmarshal(list.Body.Bytes(), &data) != nil || len(data.Users) != 2 || data.Users[0].ID != google.ID {
		t.Fatal("admin list dropped a Google-only account")
	}

	const form = "application/x-www-form-urlencoded"
	post("/auth/request_otp", "username=0", form, http.StatusNotFound)
	if err := users.LinkTelegram(t.Context(), google.ID, 9900088, "old_handle"); err != nil {
		t.Fatal(err)
	}
	code, _, err := otp.GenerateOTP(google.ID, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an old unredeemed code and stale handle after a removed identity.
	if _, err := db.Exec("UPDATE users SET telegram_id=NULL WHERE id=?", google.ID); err != nil {
		t.Fatal(err)
	}
	post("/auth/request_otp", "username=old_handle", form, http.StatusNotFound)
	post("/auth/otp", fmt.Sprintf("user_id=%d&code=%s", google.ID, code), form, http.StatusUnauthorized)
}
