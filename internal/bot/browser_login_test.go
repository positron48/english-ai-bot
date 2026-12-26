package bot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"tgbot-skeleton/internal/repository"
	"tgbot-skeleton/internal/testutil"
	"tgbot-skeleton/internal/web"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"go.uber.org/zap"
)

// Use the production bot wiring, HTTP routes, PostgreSQL and JWT code; only
// Telegram is simulated. The callback comes from the actual inline button.
func browserLoginTestBot(t *testing.T) (*Bot, *repository.UserRepository, *web.JWTService, <-chan url.Values) {
	t.Helper()
	messages := make(chan url.Values, 8)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/getMe"):
			fmt.Fprint(w, `{"ok":true,"result":{"id":10,"is_bot":true,"first_name":"Demo","username":"demo_bot"}}`)
			return
		case strings.HasSuffix(r.URL.Path, "/sendMessage"):
			_ = r.ParseForm()
			messages <- r.PostForm
		}
		fmt.Fprint(w, `{"ok":true,"result":{}}`)
	}))
	t.Cleanup(server.Close)
	logger := zap.NewNop()
	users := repository.NewUserRepository(testutil.SetupTestDB(t), logger)
	cfg := testBotConfig(t)
	cfg.Telegram.Token = "test-token"
	cfg.Telegram.APIBaseURL = server.URL + "/bot%s/%s"
	cfg.WebApp.PublicURL = "https://linglow.example.test"
	b, err := New(cfg, logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.db.Close() })
	jwt, err := web.NewJWTService(cfg, logger)
	if err != nil {
		t.Fatal(err)
	}
	return b, users, jwt, messages
}

func TestBrowserLoginViaPrivateTelegramChat(t *testing.T) {
	b, users, jwt, messages := browserLoginTestBot(t)
	type reply struct {
		URL, Secret, Code, Status string
		ExpiresIn                 int    `json:"expires_in"`
		Access                    string `json:"access_token"`
		Refresh                   string `json:"refresh_token"`
	}
	post := func(action, secret string) reply {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		if secret != "" {
			_ = writer.WriteField("secret", secret)
			_ = writer.WriteField("telegram_id", "999") // untrusted, must be ignored
			_ = writer.Close()
		}
		req := httptest.NewRequest(http.MethodPost, "/auth/browser/"+action, &body)
		if secret != "" {
			req.Header.Set("Content-Type", writer.FormDataContentType())
		}
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		w := httptest.NewRecorder()
		b.webRouter.ServeHTTP(w, req)
		var data reply
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &data) != nil {
			t.Fatalf("invalid %s response, HTTP %d", action, w.Code)
		}
		if action == "poll" && data.Status != "approved" && (data.Access != "" || data.Refresh != "") {
			t.Fatal("unexpected session")
		}
		return data
	}

	// A Telegram handle is optional, including on first sign-up.
	owner := &tgbotapi.User{ID: 55, LanguageCode: "ru"}
	chat := &tgbotapi.Chat{ID: owner.ID, Type: "private"}
	start := func(button int) (reply, tgbotapi.CallbackQuery) {
		t.Helper()
		request := post("start", "")
		arg, ok := strings.CutPrefix(request.URL, "https://t.me/demo_bot?start=")
		if !ok || len(request.Code) != 4 || request.Secret == "" || strings.Contains(arg, request.Secret) || request.ExpiresIn != 300 {
			t.Fatal("invalid challenge")
		}
		message := &tgbotapi.Message{
			Chat:     &tgbotapi.Chat{ID: -1, Type: "group"},
			From:     owner,
			Text:     "/start " + arg,
			Entities: []tgbotapi.MessageEntity{{Type: "bot_command", Length: 6}},
		}
		b.handler.HandleUpdate(t.Context(), tgbotapi.Update{Message: message})
		if len(messages) != 0 {
			t.Fatal("sent a login prompt to a group")
		}
		message.Chat = chat
		b.handler.HandleUpdate(t.Context(), tgbotapi.Update{Message: message})
		if len(messages) != 1 {
			t.Fatal("expected a private login prompt")
		}
		msg := <-messages
		if !strings.Contains(msg.Get("text"), request.Code) || !strings.Contains(msg.Get("text"), "linglow.example.test") ||
			strings.Contains(msg.Encode(), request.Secret) {
			t.Fatal("incorrect comparison prompt")
		}
		var markup tgbotapi.InlineKeyboardMarkup
		if json.Unmarshal([]byte(msg.Get("reply_markup")), &markup) != nil || len(markup.InlineKeyboard) != 1 ||
			len(markup.InlineKeyboard[0]) != 2 || markup.InlineKeyboard[0][0].Text != "Подтвердить вход" ||
			markup.InlineKeyboard[0][1].Text != "Отменить" || markup.InlineKeyboard[0][button].CallbackData == nil {
			t.Fatal("missing confirmation controls")
		}
		return request, tgbotapi.CallbackQuery{
			ID: "answer", From: owner, Data: *markup.InlineKeyboard[0][button].CallbackData,
			Message: &tgbotapi.Message{Chat: chat, MessageID: 22, From: &b.api.Self},
		}
	}
	click := func(q tgbotapi.CallbackQuery) {
		b.handler.HandleUpdate(t.Context(), tgbotapi.Update{CallbackQuery: &q})
	}

	request, denial := start(1)
	click(denial)
	if post("poll", request.Secret).Status != "cancelled" {
		t.Fatal("bot cancellation did not reach the browser")
	}

	request, approval := start(0)
	wrongChat := approval
	wrongChat.From = &tgbotapi.User{ID: 999}
	click(wrongChat)
	if post("poll", request.Secret).Status != "pending" {
		t.Fatal("opened a session before Telegram approval")
	}
	if user, err := users.GetUserByTelegramID(owner.ID); err != nil || user != nil {
		t.Fatal("opening a link must not register the account")
	}
	click(approval)
	result := post("poll", request.Secret)
	user, err := users.GetUserByTelegramID(owner.ID)
	if err != nil || user == nil || user.TelegramUsername != owner.UserName || result.Status != "approved" {
		t.Fatal("could not sign up")
	}
	uid, _, accessErr := jwt.ValidateToken(result.Access)
	rid, refreshErr := jwt.ValidateRefreshToken(result.Refresh)
	if accessErr != nil || refreshErr != nil || uid != user.ID || rid != user.ID {
		t.Fatal("tokens did not identify the Telegram owner")
	}
	click(approval)
	if post("poll", request.Secret).Status != "expired" {
		t.Fatal("replayed a login")
	}

	if _, err := users.PatchUserSettings(user.ID, map[string]any{"current_course_code": "es_ru"}); err != nil {
		t.Fatal(err)
	}
	owner.UserName = "renamed"
	request, approval = start(0)
	click(approval)
	result = post("poll", request.Secret)
	uid, _, accessErr = jwt.ValidateToken(result.Access)
	existing, err := users.GetUserByID(user.ID)
	if accessErr != nil || uid != user.ID || err != nil || existing == nil ||
		existing.TelegramUsername != "renamed" || !strings.Contains(existing.SettingsJSON, "es_ru") {
		t.Fatal("returning sign-in did not preserve the account")
	}

	request, approval = start(0)
	if post("cancel", request.Secret).Status != "cancelled" {
		t.Fatal("could not cancel")
	}
	click(approval)
	if post("poll", request.Secret).Status != "expired" {
		t.Fatal("cancelled request survived")
	}

	// Plain /start also makes the existing OTP flow available, without
	// asking the learner to send a word or create a card first.
	b.handler.HandleUpdate(t.Context(), tgbotapi.Update{Message: &tgbotapi.Message{
		Chat: &tgbotapi.Chat{ID: 56, Type: "private"},
		From: &tgbotapi.User{ID: 56, UserName: "otp_user", LanguageCode: "en"},
		Text: "/start", Entities: []tgbotapi.MessageEntity{{Type: "bot_command", Length: 6}},
	}})
	registered, err := users.GetUserByUsernameOrID("@otp_user")
	if err != nil || registered == nil || registered.TelegramID != 56 || len(messages) != 1 {
		t.Fatal("plain start did not enable OTP")
	}
	if button := (<-messages).Get("reply_markup"); !strings.Contains(button, "Open Linglow") ||
		!strings.Contains(button, "https://linglow.example.test/app/") {
		t.Fatal("plain start lacks the Mini App button")
	}
}

func TestBrowserLinkFromGoogleProfile(t *testing.T) {
	b, users, jwt, messages := browserLoginTestBot(t)
	owner, err := users.CreateGoogleUser(t.Context(), "profile", "private@example.test")
	if err != nil {
		t.Fatal(err)
	}
	other, err := users.CreateGoogleUser(t.Context(), "other", "other@example.test")
	if err != nil {
		t.Fatal(err)
	}
	const base = "/api/auth/telegram/"
	type response struct {
		Status, URL, Secret, Code string
		ExpiresIn                 int    `json:"expires_in"`
		TelegramID                int64  `json:"telegram_id"`
		Username                  string `json:"telegram_username"`
	}
	post := func(uid int64, path, body string, want int) response {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if uid > 0 {
			token, err := jwt.GenerateToken(uid, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		b.webRouter.ServeHTTP(w, req)
		if w.Code != want || strings.Contains(w.Body.String(), "access_token") ||
			strings.Contains(w.Body.String(), "refresh_token") || strings.Contains(w.Body.String(), "@example.test") {
			t.Fatalf("unexpected response for %s, HTTP %d (want %d)", path, w.Code, want)
		}
		var result response
		if want == http.StatusOK && (w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &result) != nil) {
			t.Fatalf("invalid response for %s", path)
		}
		return result
	}
	start := func(uid, telegramID int64, approve bool) string {
		t.Helper()
		r := post(uid, base+"start", "", 200)
		arg, ok := strings.CutPrefix(r.URL, "https://t.me/demo_bot?start=")
		if !ok || !strings.HasPrefix(arg, "link_") || len(r.Code) != 4 || r.ExpiresIn != 300 ||
			r.Secret == "" || strings.Contains(arg, r.Secret) {
			t.Fatal("invalid link challenge")
		}
		sender := &tgbotapi.User{ID: telegramID, UserName: "verified", LanguageCode: "ru"}
		chat := &tgbotapi.Chat{ID: sender.ID, Type: "private"}
		b.handler.HandleUpdate(t.Context(), tgbotapi.Update{Message: &tgbotapi.Message{
			Chat: chat, From: sender, Text: "/start " + arg,
			Entities: []tgbotapi.MessageEntity{{Type: "bot_command", Length: 6}},
		}})
		if len(messages) != 1 {
			t.Fatal("expected a linking prompt")
		}
		msg := <-messages
		for _, required := range []string{"Привязать Telegram", "Google", "linglow.example.test", r.Code} {
			if !strings.Contains(msg.Get("text"), required) {
				t.Fatalf("missing %q in link warning", required)
			}
		}
		if strings.Contains(msg.Encode(), r.Secret) || strings.Contains(msg.Get("text"), "@example.test") {
			t.Fatal("revealed the secret or email in Telegram")
		}
		var keyboard tgbotapi.InlineKeyboardMarkup
		if err := json.Unmarshal([]byte(msg.Get("reply_markup")), &keyboard); err != nil ||
			len(keyboard.InlineKeyboard) != 1 || len(keyboard.InlineKeyboard[0]) != 2 ||
			keyboard.InlineKeyboard[0][0].Text != "Привязать Telegram" {
			t.Fatal("invalid link confirmation controls")
		}
		button := 0
		if !approve {
			button = 1
		}
		data := keyboard.InlineKeyboard[0][button].CallbackData
		if data == nil || !strings.HasPrefix(*data, "link:") || len(*data) > 64 {
			t.Fatal("invalid callback")
		}
		b.handler.HandleUpdate(t.Context(), tgbotapi.Update{CallbackQuery: &tgbotapi.CallbackQuery{
			ID: "answer", From: sender, Data: *data,
			Message: &tgbotapi.Message{Chat: chat, MessageID: 22, From: &b.api.Self},
		}})
		return "secret=" + url.QueryEscape(r.Secret)
	}

	for _, action := range []string{"start", "poll", "cancel"} {
		post(0, base+action, "", 401)
	}
	noEmail, err := users.CreateGoogleUser(t.Context(), "unverified", "")
	if err != nil {
		t.Fatal(err)
	}
	post(noEmail.ID, base+"start", "", 409)
	post(owner.ID, base+"poll?secret=ignored", "", 400)
	signIn := post(0, "/auth/browser/start", "", 200)
	publicBody := "secret=" + url.QueryEscape(signIn.Secret)
	for _, action := range []string{"poll", "cancel"} {
		if r := post(owner.ID, base+action, publicBody, 200); r.Status != "expired" {
			t.Fatal("profile accessed a public sign-in challenge")
		}
	}
	if r := post(0, "/auth/browser/cancel", publicBody, 200); r.Status != "cancelled" {
		t.Fatal("profile consumed the sign-in")
	}
	body := start(owner.ID, 404, false)
	if r := post(owner.ID, base+"poll", body, 200); r.Status != "cancelled" || r.TelegramID != 0 {
		t.Fatal("chat cancellation ignored")
	}
	body = start(owner.ID, 404, true)
	post(owner.ID, base+"poll", body+"&confirm=invalid", 400)
	if r := post(owner.ID, base+"cancel", body, 200); r.Status != "cancelled" {
		t.Fatal("browser could not cancel an approved challenge")
	}
	if r := post(owner.ID, base+"poll", body+"&confirm=404", 200); r.Status != "expired" {
		t.Fatal("cancelled link remained active")
	}
	body = start(owner.ID, 404, true)
	for _, action := range []string{"poll", "cancel"} {
		if r := post(0, "/auth/browser/"+action, body, 200); r.Status != "expired" || r.TelegramID != 0 {
			t.Fatal("linking was accessible through public sign-in")
		}
		if r := post(other.ID, base+action, body+"&confirm=404", 200); r.Status != "expired" || r.TelegramID != 0 {
			t.Fatal("linking was accessible from another profile")
		}
	}
	for _, extra := range []string{"&confirm=404", "", "&confirm=111"} {
		r := post(owner.ID, base+"poll", body+extra, 200)
		if r.Status != "confirm" || r.TelegramID != 404 || r.Username != "verified" {
			t.Fatal("expected a separate browser confirmation")
		}
	}
	if r := post(owner.ID, base+"poll?confirm=404", body, 200); r.Status != "confirm" {
		t.Fatal("accepted a browser confirmation from a URL")
	}
	if user, err := users.GetUserByTelegramID(404); err != nil || user != nil {
		t.Fatal("the public QR and chat approval alone must not create or link accounts")
	}
	claim := body + "&confirm=404&telegram_username=wrong&telegram_id=222&user_id=999"
	if r := post(owner.ID, base+"poll", claim, 200); r.Status != "linked" {
		t.Fatal("browser approval did not link Telegram")
	}
	if r := post(owner.ID, base+"poll", claim, 200); r.Status != "expired" {
		t.Fatal("replayed the link")
	}
	post(owner.ID, base+"start", "", 409)
	body = start(other.ID, 404, true)
	post(other.ID, base+"poll", body, 200)
	post(other.ID, base+"poll", body+"&confirm=404", 409)
	got, err := users.GetUserByTelegramID(404)
	if err != nil || got == nil || got.ID != owner.ID || got.TelegramUsername != "verified" {
		t.Fatal("incorrect account or Telegram identity after conflict")
	}
	if u, err := users.GetUserByGoogleSub(t.Context(), "other"); err != nil || u == nil || u.TelegramID != 0 {
		t.Fatal("conflict overwrote another profile")
	}

	// An unrelated link completed while this tab was waiting for confirmation.
	body = start(other.ID, 405, true)
	post(other.ID, base+"poll", body, 200)
	if err := users.LinkTelegram(t.Context(), other.ID, 406, "another"); err != nil {
		t.Fatal(err)
	}
	post(other.ID, base+"poll", body+"&confirm=405", 409)
	if u, err := users.GetUserByGoogleSub(t.Context(), "other"); err != nil || u == nil || u.TelegramID != 406 {
		t.Fatal("concurrent confirmation replaced an existing Telegram account")
	}
}
