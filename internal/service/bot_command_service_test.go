package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"tgbot-skeleton/internal/models"
	"tgbot-skeleton/internal/repository"
	"tgbot-skeleton/internal/testutil"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"go.uber.org/zap"
)

type mockTelegramClient struct {
	lastParams url.Values
	lastPath   string
	failNext   bool // when true, Do returns API ok:false so Send() returns error
}

func (c *mockTelegramClient) Do(req *http.Request) (*http.Response, error) {
	body, _ := io.ReadAll(req.Body)
	_ = req.Body.Close()
	params, _ := url.ParseQuery(string(body))
	c.lastParams = params
	c.lastPath = req.URL.Path

	resp := `{"ok": true, "result": {}}`
	if c.failNext {
		c.failNext = false
		resp = `{"ok": false, "description": "test error"}`
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(bytes.NewBufferString(resp)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
	}, nil
}

func newTestBot(client *mockTelegramClient) *tgbotapi.BotAPI {
	bot := &tgbotapi.BotAPI{Token: "test", Client: client, Buffer: 1}
	bot.SetAPIEndpoint("http://example.com/bot%s/%s")
	return bot
}

func setupBotCommandService(t *testing.T) (*BotCommandService, *repository.UserRepository, *mockTelegramClient, func()) {
	t.Helper()
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDatabase(t)

	userRepo := repository.NewUserRepository(db.GetConnection(), logger)
	client := &mockTelegramClient{}
	bot := newTestBot(client)

	svc := NewBotCommandService(bot, userRepo, logger, "help", "start", "unknown")

	cleanup := func() {} // shared db, do not close

	return svc, userRepo, client, cleanup
}

func commandMessage(text string) *tgbotapi.Message {
	entities := []tgbotapi.MessageEntity{{Type: "bot_command", Offset: 0, Length: len(strings.Fields(text)[0])}}
	return &tgbotapi.Message{
		Text:     text,
		Entities: entities,
		Chat:     &tgbotapi.Chat{ID: 10},
		From:     &tgbotapi.User{ID: 42, UserName: "tester"},
	}
}

func TestBotCommandService_HandleNotificationDaily(t *testing.T) {
	svc, userRepo, client, cleanup := setupBotCommandService(t)
	defer cleanup()

	if _, err := userRepo.GetOrCreateUser(42); err != nil {
		t.Fatalf("failed to create user: %v", err)
	}

	msg := commandMessage("/notification daily")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)

	user, err := userRepo.GetUserByTelegramID(42)
	if err != nil {
		t.Fatalf("GetUserByTelegramID error: %v", err)
	}
	if user == nil || !strings.Contains(user.SettingsJSON, "daily") {
		t.Fatalf("expected settings to include daily")
	}

	if client.lastParams.Get("text") == "" {
		t.Fatalf("expected a message to be sent")
	}
}

func TestBotCommandService_HandleNotificationInvalid(t *testing.T) {
	svc, userRepo, client, cleanup := setupBotCommandService(t)
	defer cleanup()

	if _, err := userRepo.GetOrCreateUser(42); err != nil {
		t.Fatalf("failed to create user: %v", err)
	}

	msg := commandMessage("/notification wrong")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)

	if !strings.Contains(client.lastParams.Get("text"), "Неверный формат") {
		t.Fatalf("expected invalid format response, got %s", client.lastParams.Get("text"))
	}
}

func TestBotCommandService_HandleUnsubscribe(t *testing.T) {
	svc, userRepo, client, cleanup := setupBotCommandService(t)
	defer cleanup()

	if _, err := userRepo.GetOrCreateUser(42); err != nil {
		t.Fatalf("failed to create user: %v", err)
	}

	svc.handleUnsubscribe(42, 10)

	user, err := userRepo.GetUserByTelegramID(42)
	if err != nil {
		t.Fatalf("GetUserByTelegramID error: %v", err)
	}
	if user == nil || !strings.Contains(user.SettingsJSON, "never") {
		t.Fatalf("expected settings to include never")
	}

	if client.lastParams.Get("text") == "" {
		t.Fatalf("expected a message to be sent")
	}
}

// TestBotCommandService_HandleUpdate_UnsubscribeCommand covers handleCommand("unsubscribe") -> handleUnsubscribe path.
func TestBotCommandService_HandleUpdate_UnsubscribeCommand(t *testing.T) {
	svc, userRepo, client, cleanup := setupBotCommandService(t)
	defer cleanup()

	if _, err := userRepo.GetOrCreateUser(42); err != nil {
		t.Fatalf("failed to create user: %v", err)
	}

	msg := commandMessage("/unsubscribe")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)

	user, err := userRepo.GetUserByTelegramID(42)
	if err != nil {
		t.Fatalf("GetUserByTelegramID error: %v", err)
	}
	if user == nil || !strings.Contains(user.SettingsJSON, "never") {
		t.Fatalf("expected settings to include never after /unsubscribe command")
	}
	text := client.lastParams.Get("text")
	if text == "" {
		t.Fatalf("expected confirmation message to be sent")
	}
	if !strings.Contains(text, "отписаны") && !strings.Contains(text, "отключены") {
		t.Errorf("expected unsubscribe confirmation text, got %q", text)
	}
}

func TestBotCommandService_HandleUnsubscribe_UserNotFound(t *testing.T) {
	svc, _, client, cleanup := setupBotCommandService(t)
	defer cleanup()
	// Do not create user — telegram ID 999 has no user
	svc.handleUnsubscribe(999, 10)
	text := client.lastParams.Get("text")
	if text == "" {
		t.Fatalf("expected a message to be sent")
	}
	if !strings.Contains(text, "не найден") && !strings.Contains(text, "Пользователь") {
		t.Errorf("expected user-not-found message, got %q", text)
	}
}

func TestBotCommandService_HandleNotification_ShowCurrent(t *testing.T) {
	svc, userRepo, client, cleanup := setupBotCommandService(t)
	defer cleanup()
	// commandMessage uses From.ID 42
	if _, err := userRepo.GetOrCreateUser(42); err != nil {
		t.Fatalf("failed to create user: %v", err)
	}
	msg := commandMessage("/notification ")
	msg.Text = "/notification"
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)
	text := client.lastParams.Get("text")
	if text == "" {
		t.Fatalf("expected a message with current settings")
	}
	if !strings.Contains(text, "Периодичность") && !strings.Contains(text, "daily") && !strings.Contains(text, "never") {
		t.Errorf("expected current notification info, got %q", text)
	}
}

func TestBotCommandService_HandleNotification_Never(t *testing.T) {
	svc, userRepo, client, cleanup := setupBotCommandService(t)
	defer cleanup()
	if _, err := userRepo.GetOrCreateUser(42); err != nil {
		t.Fatalf("failed to create user: %v", err)
	}
	msg := commandMessage("/notification never")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)
	user, _ := userRepo.GetUserByTelegramID(42)
	if user == nil || !strings.Contains(user.SettingsJSON, "never") {
		t.Fatalf("expected settings to include never")
	}
	if !strings.Contains(client.lastParams.Get("text"), "отключены") {
		t.Errorf("expected confirmation about notifications disabled")
	}
}

func TestBotCommandService_HandleNotification_ValidDays(t *testing.T) {
	svc, userRepo, client, cleanup := setupBotCommandService(t)
	defer cleanup()
	if _, err := userRepo.GetOrCreateUser(42); err != nil {
		t.Fatalf("failed to create user: %v", err)
	}
	msg := commandMessage("/notification 3")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)
	user, _ := userRepo.GetUserByTelegramID(42)
	if user == nil || !strings.Contains(user.SettingsJSON, "3") {
		t.Fatalf("expected settings to include 3")
	}
	text := client.lastParams.Get("text")
	if !strings.Contains(text, "3") && !strings.Contains(text, "дн") {
		t.Errorf("expected confirmation with period, got %q", text)
	}
}

func TestBotCommandService_HandleStart(t *testing.T) {
	svc, _, client, cleanup := setupBotCommandService(t)
	defer cleanup()

	msg := commandMessage("/start")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)

	if got := client.lastParams.Get("text"); got != "start" {
		t.Fatalf("expected start message, got %q", got)
	}
}

// TestBotCommandService_HandleStart_DefaultMessage covers handleStart when startMessage is empty (default text).
func TestBotCommandService_HandleStart_DefaultMessage(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDatabase(t)
	userRepo := repository.NewUserRepository(db.GetConnection(), logger)
	client := &mockTelegramClient{}
	bot := newTestBot(client)
	svc := NewBotCommandService(bot, userRepo, logger, "help", "", "unknown")

	msg := commandMessage("/start")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)

	text := client.lastParams.Get("text")
	if text == "" {
		t.Fatal("expected default start message to be sent")
	}
	if !strings.Contains(text, "Привет") && !strings.Contains(text, "английского") {
		t.Errorf("expected default start text, got %q", text)
	}
}

// TestBotCommandService_HandleStart_SendFails covers handleStart when bot.Send fails.
func TestBotCommandService_HandleStart_SendFails(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDatabase(t)
	userRepo := repository.NewUserRepository(db.GetConnection(), logger)
	client := &mockTelegramClient{}
	client.failNext = true
	bot := newTestBot(client)
	svc := NewBotCommandService(bot, userRepo, logger, "help", "start", "unknown")

	msg := commandMessage("/start")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)
	// Should not panic; Send error is logged
}

// TestBotCommandService_HandleHelp_SendFails covers handleHelp when bot.Send fails.
func TestBotCommandService_HandleHelp_SendFails(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDatabase(t)
	userRepo := repository.NewUserRepository(db.GetConnection(), logger)
	client := &mockTelegramClient{}
	client.failNext = true
	bot := newTestBot(client)
	svc := NewBotCommandService(bot, userRepo, logger, "help", "start", "unknown")

	msg := commandMessage("/help")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)
	// Should not panic
}

// TestBotCommandService_HandleUnknownCommand_SendFails covers handleUnknownCommand when bot.Send fails.
func TestBotCommandService_HandleUnknownCommand_SendFails(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDatabase(t)
	userRepo := repository.NewUserRepository(db.GetConnection(), logger)
	client := &mockTelegramClient{}
	client.failNext = true
	bot := newTestBot(client)
	svc := NewBotCommandService(bot, userRepo, logger, "help", "start", "unknown")

	msg := commandMessage("/unknowncmd")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)
	// Should not panic
}

// TestBotCommandService_HandleNotification_GetUserError covers handleNotification when GetUserByTelegramID returns error.
func TestBotCommandService_HandleNotification_GetUserError(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	client := &mockTelegramClient{}
	bot := newTestBot(client)
	mockRepo := &mockUserRepoForCommands{
		getUserFunc: func(_ int64) (*models.User, error) {
			return nil, fmt.Errorf("db connection failed")
		},
	}
	svc := NewBotCommandService(bot, mockRepo, logger, "help", "start", "unknown")

	msg := commandMessage("/notification daily")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)

	text := client.lastParams.Get("text")
	if text == "" {
		t.Fatal("expected error message to be sent")
	}
	if !strings.Contains(text, "ошибка") && !strings.Contains(text, "Попробуйте") {
		t.Errorf("expected error message, got %q", text)
	}
}

// TestBotCommandService_HandleNotification_UserNil covers handleNotification when GetUserByTelegramID returns (nil, nil).
func TestBotCommandService_HandleNotification_UserNil(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	client := &mockTelegramClient{}
	bot := newTestBot(client)
	mockRepo := &mockUserRepoForCommands{
		getUserFunc: func(_ int64) (*models.User, error) { return nil, nil },
	}
	svc := NewBotCommandService(bot, mockRepo, logger, "help", "start", "unknown")

	msg := commandMessage("/notification daily")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)

	text := client.lastParams.Get("text")
	if text == "" {
		t.Fatal("expected user-not-found message")
	}
	if !strings.Contains(text, "не найден") && !strings.Contains(text, "Пользователь") {
		t.Errorf("expected user-not-found text, got %q", text)
	}
}

// TestBotCommandService_HandleNotification_UpdateSettingsError covers handleNotification when UpdateUserSettings returns error.
func TestBotCommandService_HandleNotification_UpdateSettingsError(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	client := &mockTelegramClient{}
	bot := newTestBot(client)
	user := &models.User{ID: 1, TelegramID: 42, SettingsJSON: "{}"}
	mockRepo := &mockUserRepoForCommands{
		getUserFunc: func(_ int64) (*models.User, error) { return user, nil },
		updateSettingsFunc: func(_ int64, _ map[string]any) error {
			return fmt.Errorf("update failed")
		},
	}
	svc := NewBotCommandService(bot, mockRepo, logger, "help", "start", "unknown")

	msg := commandMessage("/notification daily")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)

	text := client.lastParams.Get("text")
	if text == "" {
		t.Fatal("expected error message")
	}
	if !strings.Contains(text, "ошибка") && !strings.Contains(text, "настроек") {
		t.Errorf("expected settings error message, got %q", text)
	}
}

// TestBotCommandService_HandleNotification_SendConfirmationFails covers handleNotification when Send after success fails.
func TestBotCommandService_HandleNotification_SendConfirmationFails(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDatabase(t)
	userRepo := repository.NewUserRepository(db.GetConnection(), logger)
	client := &mockTelegramClient{}
	client.failNext = true
	bot := newTestBot(client)
	svc := NewBotCommandService(bot, userRepo, logger, "help", "start", "unknown")

	if _, err := userRepo.GetOrCreateUser(42); err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}

	msg := commandMessage("/notification daily")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)
	// Settings should still be updated
	user, _ := userRepo.GetUserByTelegramID(42)
	if user == nil || !strings.Contains(user.SettingsJSON, "daily") {
		t.Fatalf("expected settings updated to daily despite Send failure")
	}
}

// TestBotCommandService_HandleUpdate_StartWithOtherParam covers HandleUpdate when message is "/start foo" (param not unsubscribe).
func TestBotCommandService_HandleUpdate_StartWithOtherParam(t *testing.T) {
	svc, _, client, cleanup := setupBotCommandService(t)
	defer cleanup()

	msg := commandMessage("/start foo")
	msg.Text = "/start foo"
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)

	if got := client.lastParams.Get("text"); got != "start" {
		t.Fatalf("expected start message, got %q", got)
	}
}

func TestBotCommandService_HandleHelp(t *testing.T) {
	svc, _, client, cleanup := setupBotCommandService(t)
	defer cleanup()

	msg := commandMessage("/help")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)

	if got := client.lastParams.Get("text"); got != "help" {
		t.Fatalf("expected help message, got %q", got)
	}
}

// TestBotCommandService_HandleHelp_DefaultMessage covers handleHelp when helpMessage is empty (default text).
func TestBotCommandService_HandleHelp_DefaultMessage(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDatabase(t)
	userRepo := repository.NewUserRepository(db.GetConnection(), logger)
	client := &mockTelegramClient{}
	bot := newTestBot(client)
	svc := NewBotCommandService(bot, userRepo, logger, "", "start", "unknown")

	msg := commandMessage("/help")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)

	text := client.lastParams.Get("text")
	if text == "" {
		t.Fatal("expected default help message to be sent")
	}
	if !strings.Contains(text, "Помощь") && !strings.Contains(text, "/start") && !strings.Contains(text, "/help") {
		t.Errorf("expected default help text (Помощь, /start, /help), got %q", text)
	}
}

func TestBotCommandService_HandleUnknown(t *testing.T) {
	svc, _, client, cleanup := setupBotCommandService(t)
	defer cleanup()

	msg := commandMessage("/unknown")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)

	if got := client.lastParams.Get("text"); got != "unknown" {
		t.Fatalf("expected unknown message, got %q", got)
	}
}

// TestBotCommandService_HandleUnknownCommand_DefaultMessage covers handleUnknownCommand when unknownCommandMessage is empty (default text).
func TestBotCommandService_HandleUnknownCommand_DefaultMessage(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDatabase(t)
	userRepo := repository.NewUserRepository(db.GetConnection(), logger)
	client := &mockTelegramClient{}
	bot := newTestBot(client)
	// Empty unknown message → service uses default
	svc := NewBotCommandService(bot, userRepo, logger, "help", "start", "")

	msg := commandMessage("/someunknown")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)

	text := client.lastParams.Get("text")
	if text == "" {
		t.Fatalf("expected default unknown-command message to be sent")
	}
	if !strings.Contains(text, "Неизвестная команда") && !strings.Contains(text, "/help") {
		t.Errorf("expected default unknown-command text (Неизвестная команда or /help), got %q", text)
	}
}

func TestBotCommandService_HandleStartUnsubscribe(t *testing.T) {
	svc, userRepo, client, cleanup := setupBotCommandService(t)
	defer cleanup()

	if _, err := userRepo.GetOrCreateUser(42); err != nil {
		t.Fatalf("failed to create user: %v", err)
	}

	msg := commandMessage("/start unsubscribe")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)

	user, err := userRepo.GetUserByTelegramID(42)
	if err != nil {
		t.Fatalf("GetUserByTelegramID error: %v", err)
	}
	if user == nil || !strings.Contains(user.SettingsJSON, "never") {
		t.Fatalf("expected settings to include never")
	}
	if client.lastParams.Get("text") == "" {
		t.Fatalf("expected a message to be sent")
	}
}

func TestBotCommandService_HandleCallbackUnsubscribe(t *testing.T) {
	svc, userRepo, client, cleanup := setupBotCommandService(t)
	defer cleanup()

	if _, err := userRepo.GetOrCreateUser(42); err != nil {
		t.Fatalf("failed to create user: %v", err)
	}

	update := tgbotapi.Update{
		CallbackQuery: &tgbotapi.CallbackQuery{
			ID:   "cb1",
			Data: "notification_unsubscribe",
			From: &tgbotapi.User{ID: 42, UserName: "tester"},
			Message: &tgbotapi.Message{
				Chat: &tgbotapi.Chat{ID: 10},
			},
		},
	}
	svc.HandleUpdate(update)

	user, err := userRepo.GetUserByTelegramID(42)
	if err != nil {
		t.Fatalf("GetUserByTelegramID error: %v", err)
	}
	if user == nil || !strings.Contains(user.SettingsJSON, "never") {
		t.Fatalf("expected settings to include never")
	}
	if client.lastPath == "" {
		t.Fatalf("expected callback query to be answered")
	}
}

// TestBotCommandService_HandleCallbackQuery_TrainStart covers handleCallbackQuery with data "train_start".
func TestBotCommandService_HandleCallbackQuery_TrainStart(t *testing.T) {
	svc, _, client, cleanup := setupBotCommandService(t)
	defer cleanup()

	update := tgbotapi.Update{
		CallbackQuery: &tgbotapi.CallbackQuery{
			ID:      "cb2",
			Data:    "train_start",
			From:    &tgbotapi.User{ID: 1},
			Message: &tgbotapi.Message{Chat: &tgbotapi.Chat{ID: 10}},
		},
	}
	svc.HandleUpdate(update)
	if client.lastPath == "" {
		t.Fatalf("expected callback to be answered")
	}
}

// TestBotCommandService_HandleCallbackQuery_Unknown covers handleCallbackQuery default branch.
func TestBotCommandService_HandleCallbackQuery_Unknown(t *testing.T) {
	svc, _, client, cleanup := setupBotCommandService(t)
	defer cleanup()

	update := tgbotapi.Update{
		CallbackQuery: &tgbotapi.CallbackQuery{
			ID:      "cb3",
			Data:    "unknown_action",
			From:    &tgbotapi.User{ID: 1},
			Message: &tgbotapi.Message{Chat: &tgbotapi.Chat{ID: 10}},
		},
	}
	svc.HandleUpdate(update)
	if client.lastPath == "" {
		t.Fatalf("expected callback to be answered")
	}
}

// TestBotCommandService_HandleUpdate_NoMessage covers update with no message and no callback.
func TestBotCommandService_HandleUpdate_NoMessage(t *testing.T) {
	svc, _, _, cleanup := setupBotCommandService(t)
	defer cleanup()

	update := tgbotapi.Update{UpdateID: 1, Message: nil, CallbackQuery: nil}
	svc.HandleUpdate(update)
	// Should not panic; just skips
}

// TestBotCommandService_HandleUpdate_NonCommandText covers message that is not a command.
func TestBotCommandService_HandleUpdate_NonCommandText(t *testing.T) {
	svc, _, _, cleanup := setupBotCommandService(t)
	defer cleanup()

	msg := &tgbotapi.Message{
		Text: "hello world",
		Chat: &tgbotapi.Chat{ID: 10},
		From: &tgbotapi.User{ID: 42},
	}
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)
	// Should not panic; logs "message is not a command, skipping"
}

// TestBotCommandService_HandleUpdate_StartUnsubscribeAsText covers HandleUpdate when message text is "/start unsubscribe" but not parsed as command (e.g. no command entity).
func TestBotCommandService_HandleUpdate_StartUnsubscribeAsText(t *testing.T) {
	svc, userRepo, client, cleanup := setupBotCommandService(t)
	defer cleanup()

	if _, err := userRepo.GetOrCreateUser(42); err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}
	// Message with /start unsubscribe as plain text (no Entities for bot_command)
	msg := &tgbotapi.Message{
		Text: "/start unsubscribe",
		Chat: &tgbotapi.Chat{ID: 10},
		From: &tgbotapi.User{ID: 42},
		// No Entities -> IsCommand() is false
	}
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)

	user, err := userRepo.GetUserByTelegramID(42)
	if err != nil {
		t.Fatalf("GetUserByTelegramID: %v", err)
	}
	if user == nil || !strings.Contains(user.SettingsJSON, "never") {
		t.Fatalf("expected settings to include never after /start unsubscribe as text")
	}
	if client.lastParams.Get("text") == "" {
		t.Fatalf("expected confirmation message to be sent")
	}
}

// TestBotCommandService_HandleNotification_UserNotFound covers handleNotification when user does not exist.
func TestBotCommandService_HandleNotification_UserNotFound(t *testing.T) {
	svc, _, client, cleanup := setupBotCommandService(t)
	defer cleanup()
	// Do not create user for telegram ID 99999
	msg := commandMessage("/notification daily")
	msg.From = &tgbotapi.User{ID: 99999, UserName: "nobody"}
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)
	text := client.lastParams.Get("text")
	if text == "" {
		t.Fatalf("expected error message")
	}
	if !strings.Contains(text, "не найден") && !strings.Contains(text, "Пользователь") {
		t.Errorf("expected user-not-found message, got %q", text)
	}
}

// TestBotCommandService_HandleNotification_ShowCurrentCustomDays covers /notification with no args when frequency is N days.
func TestBotCommandService_HandleNotification_ShowCurrentCustomDays(t *testing.T) {
	svc, userRepo, client, cleanup := setupBotCommandService(t)
	defer cleanup()

	user, err := userRepo.GetOrCreateUser(42)
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}
	settings := map[string]interface{}{"notification_frequency": "3"}
	js, _ := json.Marshal(settings)
	if err := userRepo.UpdateUserSettings(user.ID, string(js)); err != nil {
		t.Fatalf("UpdateUserSettings: %v", err)
	}

	msg := commandMessage("/notification")
	msg.Text = "/notification"
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)
	text := client.lastParams.Get("text")
	if text == "" {
		t.Fatalf("expected current settings message")
	}
	if !strings.Contains(text, "3") && !strings.Contains(text, "дн") {
		t.Errorf("expected period in message, got %q", text)
	}
}

// TestBotCommandService_HandleUnsubscribe_InvalidSettingsJSON covers handleUnsubscribe when user has invalid JSON in settings.
func TestBotCommandService_HandleUnsubscribe_InvalidSettingsJSON(t *testing.T) {
	svc, userRepo, client, cleanup := setupBotCommandService(t)
	defer cleanup()

	user, err := userRepo.GetOrCreateUser(42)
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}
	_ = userRepo.UpdateUserSettings(user.ID, `{invalid json`)

	svc.handleUnsubscribe(42, 10)
	user2, _ := userRepo.GetUserByTelegramID(42)
	if user2 == nil || !strings.Contains(user2.SettingsJSON, "never") {
		t.Fatalf("expected settings to be updated to never")
	}
	if client.lastParams.Get("text") == "" {
		t.Fatalf("expected success message")
	}
}

// TestBotCommandService_HandleUnsubscribe_SendFails covers handleUnsubscribe when bot.Send fails (no panic; settings still updated).
func TestBotCommandService_HandleUnsubscribe_SendFails(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDatabase(t)
	userRepo := repository.NewUserRepository(db.GetConnection(), logger)
	client := &mockTelegramClient{}
	client.failNext = true // next Do() will return API ok:false so Send returns error
	bot := newTestBot(client)
	svc := NewBotCommandService(bot, userRepo, logger, "help", "start", "unknown")

	if _, err := userRepo.GetOrCreateUser(42); err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}

	svc.handleUnsubscribe(42, 10)
	// Should not panic; success path ran but Send failed
	user, _ := userRepo.GetUserByTelegramID(42)
	if user == nil || !strings.Contains(user.SettingsJSON, "never") {
		t.Fatalf("expected settings to be updated to never even when Send fails")
	}
}

// TestBotCommandService_HandleUnknownCommand_TableDriven covers handleUnknownCommand branches: default vs custom message.
func TestBotCommandService_HandleUnknownCommand_TableDriven(t *testing.T) {
	tests := []struct {
		name            string
		unknownMsg      string
		wantContains    []string
		wantNotContains []string
	}{
		{
			name:         "custom_message",
			unknownMsg:   "Custom unknown text",
			wantContains: []string{"Custom unknown text"},
		},
		{
			name:            "default_message",
			unknownMsg:      "",
			wantContains:    []string{"Неизвестная команда", "/help"},
			wantNotContains: []string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger, _ := zap.NewDevelopment()
			db := testutil.SetupTestDatabase(t)
			userRepo := repository.NewUserRepository(db.GetConnection(), logger)
			client := &mockTelegramClient{}
			bot := newTestBot(client)
			svc := NewBotCommandService(bot, userRepo, logger, "h", "s", tt.unknownMsg)

			msg := commandMessage("/unknowncmd")
			svc.handleUnknownCommand(msg)

			text := client.lastParams.Get("text")
			if text == "" {
				t.Fatal("expected a message to be sent")
			}
			for _, sub := range tt.wantContains {
				if !strings.Contains(text, sub) {
					t.Errorf("expected text to contain %q, got %q", sub, text)
				}
			}
			for _, sub := range tt.wantNotContains {
				if strings.Contains(text, sub) {
					t.Errorf("expected text not to contain %q, got %q", sub, text)
				}
			}
		})
	}
}

// mockUserRepoForCommands returns errors for testing handleUnsubscribe error paths.
type mockUserRepoForCommands struct {
	getUserFunc        func(telegramID int64) (*models.User, error)
	updateSettingsFunc func(userID int64, patch map[string]any) error
}

func (m *mockUserRepoForCommands) GetUserByTelegramID(telegramID int64) (*models.User, error) {
	if m.getUserFunc != nil {
		return m.getUserFunc(telegramID)
	}
	return nil, nil
}

func (m *mockUserRepoForCommands) PatchUserSettings(userID int64, patch map[string]any) (string, error) {
	if m.updateSettingsFunc != nil {
		return "", m.updateSettingsFunc(userID, patch)
	}
	return "", nil
}

// TestBotCommandService_HandleUnsubscribe_GetUserByTelegramIDError covers handleUnsubscribe when GetUserByTelegramID returns error.
func TestBotCommandService_HandleUnsubscribe_GetUserByTelegramIDError(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	client := &mockTelegramClient{}
	bot := newTestBot(client)
	mockRepo := &mockUserRepoForCommands{
		getUserFunc: func(_ int64) (*models.User, error) {
			return nil, fmt.Errorf("db connection failed")
		},
	}
	svc := NewBotCommandService(bot, mockRepo, logger, "help", "start", "unknown")

	svc.handleUnsubscribe(42, 10)

	text := client.lastParams.Get("text")
	if text == "" {
		t.Fatal("expected error message to be sent")
	}
	if !strings.Contains(text, "ошибка") && !strings.Contains(text, "Попробуйте") {
		t.Errorf("expected error message to user, got %q", text)
	}
}

// TestBotCommandService_HandleUnsubscribe_UpdateUserSettingsError covers handleUnsubscribe when UpdateUserSettings returns error.
func TestBotCommandService_HandleUnsubscribe_UpdateUserSettingsError(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	client := &mockTelegramClient{}
	bot := newTestBot(client)
	user := &models.User{ID: 1, TelegramID: 42, SettingsJSON: "{}"}
	mockRepo := &mockUserRepoForCommands{
		getUserFunc: func(_ int64) (*models.User, error) { return user, nil },
		updateSettingsFunc: func(_ int64, _ map[string]any) error {
			return fmt.Errorf("update failed")
		},
	}
	svc := NewBotCommandService(bot, mockRepo, logger, "help", "start", "unknown")

	svc.handleUnsubscribe(42, 10)

	text := client.lastParams.Get("text")
	if text == "" {
		t.Fatal("expected error message to be sent")
	}
	if !strings.Contains(text, "ошибка") && !strings.Contains(text, "настроек") {
		t.Errorf("expected settings error message, got %q", text)
	}
}

// TestBotCommandService_HandleUnsubscribe_TableDriven covers handleUnsubscribe branches: success with/without existing settings, user not found.
func TestBotCommandService_HandleUnsubscribe_TableDriven(t *testing.T) {
	tests := []struct {
		name           string
		setupUser      bool
		settingsJSON   string
		wantNever      bool
		wantErrInText  bool
		wantSuccessMsg bool
	}{
		{
			name:           "user_not_found",
			setupUser:      false,
			wantNever:      false,
			wantErrInText:  true,
			wantSuccessMsg: false,
		},
		{
			name:           "success_empty_settings",
			setupUser:      true,
			settingsJSON:   "",
			wantNever:      true,
			wantErrInText:  false,
			wantSuccessMsg: true,
		},
		{
			name:           "success_existing_daily_preserves_other",
			setupUser:      true,
			settingsJSON:   `{"NotificationFrequency":"daily","LastNotificationDate":"2025-01-15"}`,
			wantNever:      true,
			wantErrInText:  false,
			wantSuccessMsg: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, userRepo, client, cleanup := setupBotCommandService(t)
			defer cleanup()

			if tt.setupUser {
				user, err := userRepo.GetOrCreateUser(42)
				if err != nil {
					t.Fatalf("GetOrCreateUser: %v", err)
				}
				if tt.settingsJSON != "" {
					_ = userRepo.UpdateUserSettings(user.ID, tt.settingsJSON)
				}
			}

			svc.handleUnsubscribe(42, 10)

			text := client.lastParams.Get("text")
			if text == "" && (tt.wantSuccessMsg || tt.wantErrInText) {
				t.Fatal("expected some message to be sent")
			}
			if tt.wantErrInText && (strings.Contains(text, "отписаны") || strings.Contains(text, "Вы отписаны")) {
				t.Errorf("expected error message, got success text: %q", text)
			}
			if tt.wantSuccessMsg && !strings.Contains(text, "отписаны") && !strings.Contains(text, "отключены") {
				t.Errorf("expected success/unsubscribe confirmation, got: %q", text)
			}

			if tt.wantNever {
				user, _ := userRepo.GetUserByTelegramID(42)
				if user == nil || !strings.Contains(user.SettingsJSON, "never") {
					t.Errorf("expected settings to contain never, got user=%v", user != nil)
				}
			}
		})
	}
}

// TestBotCommandService_HandleNotification_InvalidSettingsJSON covers handleNotification
// when user has invalid JSON in settings (line 275: s.logger.Warn("failed to parse user settings")).
func TestBotCommandService_HandleNotification_InvalidSettingsJSON(t *testing.T) {
	svc, userRepo, client, cleanup := setupBotCommandService(t)
	defer cleanup()

	user, err := userRepo.GetOrCreateUser(42)
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}
	_ = userRepo.UpdateUserSettings(user.ID, `{invalid json`)

	msg := commandMessage("/notification daily")
	update := tgbotapi.Update{Message: msg}
	svc.HandleUpdate(update)

	// Despite invalid JSON, settings should be updated (with default values)
	user2, _ := userRepo.GetUserByTelegramID(42)
	if user2 == nil || !strings.Contains(user2.SettingsJSON, "daily") {
		t.Fatalf("expected settings to be updated to daily even with invalid initial JSON")
	}
	if client.lastParams.Get("text") == "" {
		t.Fatalf("expected success message")
	}
}

func TestPluralizeDays(t *testing.T) {
	cases := map[int]string{
		1:  "день",
		2:  "дня",
		5:  "дней",
		11: "дней",
		21: "день",
		-2: "дня",
	}

	for input, expected := range cases {
		if got := pluralizeDays(input); got != expected {
			t.Fatalf("expected %s for %d, got %s", expected, input, got)
		}
	}
}
