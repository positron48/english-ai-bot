package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"tgbot-skeleton/internal/models"
	"tgbot-skeleton/internal/repository"
	"tgbot-skeleton/internal/testutil"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"go.uber.org/zap"
)

type mockTelegramClientNS struct {
	lastParams url.Values
	// if set, Do returns this error (e.g. "forbidden: bot was blocked by the user")
	returnErr error
}

func (c *mockTelegramClientNS) Do(req *http.Request) (*http.Response, error) {
	if c.returnErr != nil {
		return nil, c.returnErr
	}
	body, _ := io.ReadAll(req.Body)
	_ = req.Body.Close()
	params, _ := url.ParseQuery(string(body))
	c.lastParams = params

	resp := `{"ok": true, "result": {"message_id": 1}}`
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(bytes.NewBufferString(resp)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
	}, nil
}

func newTestBotNS(client *mockTelegramClientNS) *tgbotapi.BotAPI {
	bot := &tgbotapi.BotAPI{Token: "test", Client: client, Buffer: 1}
	bot.SetAPIEndpoint("http://example.com/bot%s/%s")
	return bot
}

func TestNotificationService_SendNotification(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDatabase(t)

	userRepo := repository.NewUserRepository(db.GetConnection(), logger)
	userCardRepo := repository.NewUserCardRepository(db.GetConnection(), logger)
	trainingCardRepo := repository.NewTrainingCardRepository(db.GetConnection(), logger)
	wordRepo := repository.NewWordRepository(db.GetConnection(), logger)
	nudgeRepo := repository.NewNudgeRepository(db.GetConnection(), logger)
	sessionRepo := repository.NewSessionRepository(db.GetConnection(), logger)

	user, err := userRepo.GetOrCreateUser(12345)
	if err != nil {
		t.Fatalf("GetOrCreateUser error: %v", err)
	}

	wordID, err := wordRepo.UpsertWordCardLemma(&models.WordCard{Word: "apple"})
	if err != nil {
		t.Fatalf("UpsertWordCardLemma error: %v", err)
	}
	for index := 0; index < 10; index++ {
		cardID, createErr := trainingCardRepo.CreateTrainingCard(&models.TrainingCard{
			WordCardID: wordID,
			WordEN:     "apple",
			WordRU:     "яблоко",
			MeaningEN:  "apple",
			SenseIndex: index,
		})
		if createErr != nil {
			t.Fatalf("CreateTrainingCard error: %v", createErr)
		}

		dueAt := time.Now().Add(-time.Hour)
		_, createErr = userCardRepo.CreateUserCard(&models.UserCard{
			UserID:         user.ID,
			TrainingCardID: cardID,
			Direction:      models.DirectionRUtoEN,
			State:          models.StateReview,
			EF:             models.InitialEF,
			NextDueAt:      &dueAt,
		})
		if createErr != nil {
			t.Fatalf("CreateUserCard error: %v", createErr)
		}
	}

	client := &mockTelegramClientNS{}
	bot := newTestBotNS(client)
	service := NewNotificationService(bot, userRepo, userCardRepo, nudgeRepo, sessionRepo, logger)

	service.SetSiteURL("https://study.example")
	err = service.sendNotificationIfNeeded(user, time.Now())
	if err != nil {
		t.Fatalf("sendNotificationIfNeeded error: %v", err)
	}

	if got := client.lastParams.Get("text"); !strings.Contains(got, "10 карточек") {
		t.Fatalf("expected notification message, got %q", got)
	}

	var keyboard tgbotapi.InlineKeyboardMarkup
	if err := json.Unmarshal([]byte(client.lastParams.Get("reply_markup")), &keyboard); err != nil {
		t.Fatal(err)
	}
	if len(keyboard.InlineKeyboard) != 1 {
		t.Fatalf("unexpected keyboard: %+v", keyboard)
	}
	row := keyboard.InlineKeyboard[0]
	if len(row) != 2 || row[0].URL == nil || *row[0].URL != "https://study.example" ||
		row[1].CallbackData == nil || *row[1].CallbackData != "notification_unsubscribe" {
		t.Fatalf("unexpected reminder actions: %+v", row)
	}

	hasNudge, err := nudgeRepo.HasNudgeToday(user.ID, time.Now().Format("2006-01-02"))
	if err != nil {
		t.Fatalf("HasNudgeToday error: %v", err)
	}
	if !hasNudge {
		t.Fatalf("expected nudge to be recorded")
	}

	updated, err := userRepo.GetUserByID(user.ID)
	if err != nil {
		t.Fatalf("GetUserByID error: %v", err)
	}
	if updated == nil || !strings.Contains(updated.SettingsJSON, time.Now().Format("2006-01-02")) {
		t.Fatalf("expected last_notification_date in settings")
	}
}

func TestNotificationService_SkipsWhenDueCardsLessThanTen(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDatabase(t)

	userRepo := repository.NewUserRepository(db.GetConnection(), logger)
	userCardRepo := repository.NewUserCardRepository(db.GetConnection(), logger)
	trainingCardRepo := repository.NewTrainingCardRepository(db.GetConnection(), logger)
	wordRepo := repository.NewWordRepository(db.GetConnection(), logger)
	nudgeRepo := repository.NewNudgeRepository(db.GetConnection(), logger)
	sessionRepo := repository.NewSessionRepository(db.GetConnection(), logger)

	user, err := userRepo.GetOrCreateUser(45678)
	if err != nil {
		t.Fatalf("GetOrCreateUser error: %v", err)
	}

	wordID, err := wordRepo.UpsertWordCardLemma(&models.WordCard{Word: "banana"})
	if err != nil {
		t.Fatalf("UpsertWordCardLemma error: %v", err)
	}
	for index := 0; index < 9; index++ {
		cardID, createErr := trainingCardRepo.CreateTrainingCard(&models.TrainingCard{
			WordCardID: wordID,
			WordEN:     "banana",
			WordRU:     "банан",
			MeaningEN:  "banana",
			SenseIndex: index,
		})
		if createErr != nil {
			t.Fatalf("CreateTrainingCard error: %v", createErr)
		}

		dueAt := time.Now().Add(-time.Hour)
		_, createErr = userCardRepo.CreateUserCard(&models.UserCard{
			UserID:         user.ID,
			TrainingCardID: cardID,
			Direction:      models.DirectionRUtoEN,
			State:          models.StateReview,
			EF:             models.InitialEF,
			NextDueAt:      &dueAt,
		})
		if createErr != nil {
			t.Fatalf("CreateUserCard error: %v", createErr)
		}
	}

	client := &mockTelegramClientNS{}
	bot := newTestBotNS(client)
	service := NewNotificationService(bot, userRepo, userCardRepo, nudgeRepo, sessionRepo, logger)

	err = service.sendNotificationIfNeeded(user, time.Now())
	if err != nil {
		t.Fatalf("sendNotificationIfNeeded error: %v", err)
	}
	if client.lastParams != nil && client.lastParams.Get("text") != "" {
		t.Fatalf("expected no notification when due cards < 10")
	}
}

func TestNotificationService_EmptySessionsDoNotInventProgress(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDatabase(t)
	conn := db.GetConnection()

	userRepo := repository.NewUserRepository(conn, logger)
	userCardRepo := repository.NewUserCardRepository(conn, logger)
	trainingCardRepo := repository.NewTrainingCardRepository(conn, logger)
	wordRepo := repository.NewWordRepository(conn, logger)
	nudgeRepo := repository.NewNudgeRepository(conn, logger)
	sessionRepo := repository.NewSessionRepository(conn, logger)

	user, err := userRepo.GetOrCreateUser(77777)
	if err != nil {
		t.Fatalf("GetOrCreateUser error: %v", err)
	}
	_, _ = conn.Exec("UPDATE users SET timezone = $1, preferred_training_time = $2 WHERE id = $3", "UTC", "00:00", user.ID)
	user, _ = userRepo.GetUserByID(user.ID)
	if user == nil {
		t.Fatal("user not found")
	}

	wordID, _ := wordRepo.UpsertWordCardLemma(&models.WordCard{Word: "streak"})
	for i := 0; i < 10; i++ {
		cardID, _ := trainingCardRepo.CreateTrainingCard(&models.TrainingCard{
			WordCardID: wordID, WordEN: "streak", WordRU: "серия", MeaningEN: "streak", SenseIndex: i,
		})
		dueAt := time.Now().UTC().Add(-time.Hour)
		_, _ = userCardRepo.CreateUserCard(&models.UserCard{
			UserID: user.ID, TrainingCardID: cardID, Direction: models.DirectionRUtoEN,
			State: models.StateReview, EF: models.InitialEF, NextDueAt: &dueAt,
		})
	}

	now := time.Now().UTC()
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02") + " 12:00:00+00"
	dayBefore := now.AddDate(0, 0, -2).Format("2006-01-02") + " 12:00:00+00"
	_, _ = conn.Exec(`INSERT INTO training_sessions (user_id, source, planned_count, done_count, session_json, started_at)
		VALUES ($1, $2, $3, $4, $5, $6::timestamptz), ($1, $2, $3, $4, $5, $7::timestamptz)`,
		user.ID, "manual", 5, 0, "{}", yesterday, dayBefore)

	client := &mockTelegramClientNS{}
	bot := newTestBotNS(client)
	svc := NewNotificationService(bot, userRepo, userCardRepo, nudgeRepo, sessionRepo, logger)
	err = svc.sendNotificationIfNeeded(user, now)
	if err != nil {
		t.Fatalf("sendNotificationIfNeeded: %v", err)
	}
	text := client.lastParams.Get("text")
	if text == "" {
		t.Fatal("expected notification to be sent")
	}
	if !strings.Contains(text, "10 карточек") || strings.Contains(text, "подряд") {
		t.Fatalf("empty sessions should only trigger a queue reminder, got %q", text)
	}
	updated, err := userRepo.GetUserByID(user.ID)
	if err != nil {
		t.Fatal(err)
	}
	var settings models.UserSettings
	if err := json.Unmarshal([]byte(updated.SettingsJSON), &settings); err != nil {
		t.Fatal(err)
	}
	if len(settings.RecentNotificationTemplates) != 1 {
		t.Fatal("missing delivered variant")
	}
	if err := svc.sendNotificationIfNeeded(updated, now.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	if client.lastParams.Get("text") == text {
		t.Fatal("repeated yesterday's reminder")
	}
}

func TestNotificationService_SkipsWhenDisabled(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDatabase(t)

	userRepo := repository.NewUserRepository(db.GetConnection(), logger)
	userCardRepo := repository.NewUserCardRepository(db.GetConnection(), logger)
	nudgeRepo := repository.NewNudgeRepository(db.GetConnection(), logger)
	sessionRepo := repository.NewSessionRepository(db.GetConnection(), logger)

	user, err := userRepo.GetOrCreateUser(999)
	if err != nil {
		t.Fatalf("GetOrCreateUser error: %v", err)
	}

	settings := models.UserSettings{NotificationFrequency: "never"}
	settingsJSON, _ := json.Marshal(settings)
	user.SettingsJSON = string(settingsJSON)

	client := &mockTelegramClientNS{}
	bot := newTestBotNS(client)
	service := NewNotificationService(bot, userRepo, userCardRepo, nudgeRepo, sessionRepo, logger)

	err = service.sendNotificationIfNeeded(user, time.Now())
	if err != nil {
		t.Fatalf("sendNotificationIfNeeded error: %v", err)
	}
	if client.lastParams != nil && client.lastParams.Get("text") != "" {
		t.Fatalf("expected no notification when disabled")
	}
}

func TestNotificationService_CheckAndSendNotifications(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDatabase(t)

	userRepo := repository.NewUserRepository(db.GetConnection(), logger)
	userCardRepo := repository.NewUserCardRepository(db.GetConnection(), logger)
	nudgeRepo := repository.NewNudgeRepository(db.GetConnection(), logger)
	sessionRepo := repository.NewSessionRepository(db.GetConnection(), logger)

	user, err := userRepo.GetOrCreateUser(777)
	if err != nil {
		t.Fatalf("GetOrCreateUser error: %v", err)
	}
	_, err = db.GetConnection().Exec(`UPDATE users SET timezone = ?, preferred_training_time = ? WHERE id = ?`, "UTC", "23:59", user.ID)
	if err != nil {
		t.Fatalf("update user error: %v", err)
	}

	client := &mockTelegramClientNS{}
	bot := newTestBotNS(client)
	service := NewNotificationService(bot, userRepo, userCardRepo, nudgeRepo, sessionRepo, logger)

	service.checkAndSendNotifications()

	if client.lastParams != nil && client.lastParams.Get("text") != "" {
		t.Fatalf("expected no notification before preferred time")
	}
}

func TestNotificationService_DisablesNotificationsOnBlockedOrMissingChat(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDatabase(t)

	userRepo := repository.NewUserRepository(db.GetConnection(), logger)
	userCardRepo := repository.NewUserCardRepository(db.GetConnection(), logger)
	trainingCardRepo := repository.NewTrainingCardRepository(db.GetConnection(), logger)
	wordRepo := repository.NewWordRepository(db.GetConnection(), logger)
	nudgeRepo := repository.NewNudgeRepository(db.GetConnection(), logger)
	sessionRepo := repository.NewSessionRepository(db.GetConnection(), logger)

	user, err := userRepo.GetOrCreateUser(888)
	if err != nil {
		t.Fatalf("GetOrCreateUser error: %v", err)
	}
	_, err = db.GetConnection().Exec(`UPDATE users SET timezone = ?, preferred_training_time = ? WHERE id = ?`, "UTC", "00:00", user.ID)
	if err != nil {
		t.Fatalf("update user error: %v", err)
	}
	settingsJSON, marshalErr := json.Marshal(models.UserSettings{NotificationFrequency: "daily"})
	if marshalErr != nil {
		t.Fatalf("marshal error: %v", marshalErr)
	}
	if err := userRepo.UpdateUserSettings(user.ID, string(settingsJSON)); err != nil {
		t.Fatalf("UpdateUserSettings error: %v", err)
	}

	wordID, err := wordRepo.UpsertWordCardLemma(&models.WordCard{Word: "cherry"})
	if err != nil {
		t.Fatalf("UpsertWordCardLemma error: %v", err)
	}
	for index := 0; index < 10; index++ {
		cardID, createErr := trainingCardRepo.CreateTrainingCard(&models.TrainingCard{
			WordCardID: wordID,
			WordEN:     "cherry",
			WordRU:     "вишня",
			MeaningEN:  "cherry",
			SenseIndex: index,
		})
		if createErr != nil {
			t.Fatalf("CreateTrainingCard error: %v", createErr)
		}

		dueAt := time.Now().Add(-time.Hour)
		_, createErr = userCardRepo.CreateUserCard(&models.UserCard{
			UserID:         user.ID,
			TrainingCardID: cardID,
			Direction:      models.DirectionRUtoEN,
			State:          models.StateReview,
			EF:             models.InitialEF,
			NextDueAt:      &dueAt,
		})
		if createErr != nil {
			t.Fatalf("CreateUserCard error: %v", createErr)
		}
	}

	testCases := []string{
		"failed to send message: Forbidden: bot was blocked by the user",
		"failed to send message: Bad Request: chat not found",
	}

	service := NewNotificationService(nil, userRepo, userCardRepo, nudgeRepo, sessionRepo, logger)
	for _, errText := range testCases {
		t.Run(errText, func(t *testing.T) {
			_, err := db.GetConnection().Exec(`UPDATE users SET settings_json = ? WHERE id = ?`, string(settingsJSON), user.ID)
			if err != nil {
				t.Fatalf("failed to reset settings: %v", err)
			}
			user.SettingsJSON = string(settingsJSON)

			if !service.shouldDisableNotificationsOnError(errors.New(errText)) {
				t.Fatalf("expected error to trigger notification disable")
			}
			if disableErr := service.disableUserNotifications(user); disableErr != nil {
				t.Fatalf("disableUserNotifications error: %v", disableErr)
			}

			updated, getErr := userRepo.GetUserByID(user.ID)
			if getErr != nil {
				t.Fatalf("GetUserByID error: %v", getErr)
			}

			var settings models.UserSettings
			if unmarshalErr := json.Unmarshal([]byte(updated.SettingsJSON), &settings); unmarshalErr != nil {
				t.Fatalf("failed to parse user settings: %v", unmarshalErr)
			}
			if settings.NotificationFrequency != "never" {
				t.Fatalf("expected notification_frequency=never, got %q", settings.NotificationFrequency)
			}
		})
	}
}

func TestNotificationService_DoesNotDisableNotificationsOnOtherErrors(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	service := NewNotificationService(nil, nil, nil, nil, nil, logger)

	if service.shouldDisableNotificationsOnError(errors.New("failed to send message: Too Many Requests")) {
		t.Fatalf("expected unrelated error to not trigger notification disable")
	}
}

// TestNotificationService_CheckAndSendNotifications_DisablesOnBlockedUser verifies that when
// sendNotificationIfNeeded fails with "bot was blocked by the user", checkAndSendNotifications
// calls disableUserNotifications and the user's settings are updated to "never".
func TestNotificationService_CheckAndSendNotifications_DisablesOnBlockedUser(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDatabase(t)

	userRepo := repository.NewUserRepository(db.GetConnection(), logger)
	userCardRepo := repository.NewUserCardRepository(db.GetConnection(), logger)
	nudgeRepo := repository.NewNudgeRepository(db.GetConnection(), logger)
	sessionRepo := repository.NewSessionRepository(db.GetConnection(), logger)

	user, err := userRepo.GetOrCreateUser(9999)
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}
	_, _ = db.GetConnection().Exec(`UPDATE users SET timezone = ?, preferred_training_time = ? WHERE id = ?`, "UTC", "00:00", user.ID)
	_ = userRepo.UpdateUserSettings(user.ID, `{"NotificationFrequency":"daily"}`)

	wordRepo := repository.NewWordRepository(db.GetConnection(), logger)
	trainingCardRepo := repository.NewTrainingCardRepository(db.GetConnection(), logger)
	wordID, _ := wordRepo.UpsertWordCardLemma(&models.WordCard{Word: "blocked"})
	for i := 0; i < 10; i++ {
		cardID, _ := trainingCardRepo.CreateTrainingCard(&models.TrainingCard{
			WordCardID: wordID, WordEN: "blocked", WordRU: "блок", MeaningEN: "blocked", SenseIndex: i,
		})
		dueAt := time.Now().Add(-time.Hour)
		_, _ = userCardRepo.CreateUserCard(&models.UserCard{
			UserID: user.ID, TrainingCardID: cardID, Direction: models.DirectionRUtoEN,
			State: models.StateReview, EF: models.InitialEF, NextDueAt: &dueAt,
		})
	}

	client := &mockTelegramClientNS{returnErr: errors.New("forbidden: bot was blocked by the user")}
	bot := newTestBotNS(client)
	svc := NewNotificationService(bot, userRepo, userCardRepo, nudgeRepo, sessionRepo, logger)

	svc.checkAndSendNotifications()

	updated, err := userRepo.GetUserByID(user.ID)
	if err != nil {
		t.Fatalf("GetUserByID: %v", err)
	}
	if !strings.Contains(updated.SettingsJSON, "never") {
		t.Errorf("expected settings to contain never after blocked-by-user error, got %q", updated.SettingsJSON)
	}
}

// TestNotificationService_CheckAndSendNotifications_DoesNotDisableOnGenericError verifies that
// when sendNotificationIfNeeded fails with an error that does NOT trigger shouldDisableNotificationsOnError,
// user settings remain unchanged (e.g. still "daily").
func TestNotificationService_CheckAndSendNotifications_DoesNotDisableOnGenericError(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDatabase(t)

	userRepo := repository.NewUserRepository(db.GetConnection(), logger)
	userCardRepo := repository.NewUserCardRepository(db.GetConnection(), logger)
	nudgeRepo := repository.NewNudgeRepository(db.GetConnection(), logger)
	sessionRepo := repository.NewSessionRepository(db.GetConnection(), logger)

	user, err := userRepo.GetOrCreateUser(9998)
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}
	_, _ = db.GetConnection().Exec(`UPDATE users SET timezone = ?, preferred_training_time = ? WHERE id = ?`, "UTC", "00:00", user.ID)
	_ = userRepo.UpdateUserSettings(user.ID, `{"NotificationFrequency":"daily"}`)

	wordRepo := repository.NewWordRepository(db.GetConnection(), logger)
	trainingCardRepo := repository.NewTrainingCardRepository(db.GetConnection(), logger)
	wordID, _ := wordRepo.UpsertWordCardLemma(&models.WordCard{Word: "generic"})
	for i := 0; i < 10; i++ {
		cardID, _ := trainingCardRepo.CreateTrainingCard(&models.TrainingCard{
			WordCardID: wordID, WordEN: "generic", WordRU: "общий", MeaningEN: "generic", SenseIndex: i,
		})
		dueAt := time.Now().Add(-time.Hour)
		_, _ = userCardRepo.CreateUserCard(&models.UserCard{
			UserID: user.ID, TrainingCardID: cardID, Direction: models.DirectionRUtoEN,
			State: models.StateReview, EF: models.InitialEF, NextDueAt: &dueAt,
		})
	}

	client := &mockTelegramClientNS{returnErr: errors.New("failed to send message: Too Many Requests")}
	bot := newTestBotNS(client)
	svc := NewNotificationService(bot, userRepo, userCardRepo, nudgeRepo, sessionRepo, logger)

	svc.checkAndSendNotifications()

	updated, err := userRepo.GetUserByID(user.ID)
	if err != nil {
		t.Fatalf("GetUserByID: %v", err)
	}
	if !strings.Contains(updated.SettingsJSON, "daily") {
		t.Errorf("expected settings to still contain daily (no disable on generic error), got %q", updated.SettingsJSON)
	}
}

func TestNotificationService_UsesSavedCourseAndPreservesSelection(t *testing.T) {
	db := testutil.SetupTestDB(t)
	log := zap.NewNop()
	users := repository.NewUserRepository(db, log)
	courses := repository.NewCourseRepository(db, log)
	user, err := users.GetOrCreateUser(7101)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, code := range []string{"en_ru", "es_ru"} {
		if _, err := courses.SelectCurrentCourse(ctx, user.ID, code); err != nil {
			t.Fatal(err)
		}
	}
	addCards := func(code string, count int) {
		t.Helper()
		_, err := db.Exec(`
			WITH words AS (
				INSERT INTO word_cards (word, definition, course_code)
				SELECT ?::text || n, 'definition', ? FROM generate_series(1, ?) n RETURNING id, word, course_code
			), cards AS (
				INSERT INTO training_cards (word_card_id, word_en, word_ru, meaning_en, course_code)
				SELECT id, word, 'перевод', word, course_code FROM words RETURNING id
			)
			INSERT INTO user_cards (user_id, training_card_id, direction)
			SELECT ?, id, 'en_to_ru' FROM cards`, code, code, count, user.ID)
		if err != nil {
			t.Fatal(err)
		}
	}
	client := &mockTelegramClientNS{}
	svc := NewNotificationService(newTestBotNS(client), users, repository.NewUserCardRepository(db, log),
		repository.NewNudgeRepository(db, log), repository.NewSessionRepository(db, log), log)
	svc.SetCourses(courses, "en_ru")
	now := time.Now().UTC()
	addCards("en_ru", 12)
	if err := svc.sendNotificationIfNeeded(user, now); err != nil || client.lastParams != nil {
		t.Fatalf("English cards triggered Spanish reminder: %v, %v", client.lastParams, err)
	}

	addCards("es_ru", 10)
	// Spanish reaches 90% from 60%. Mixing the English misses would reverse the trend.
	for _, bucket := range []struct {
		course        string
		days, correct int
	}{{"es_ru", 9, 6}, {"es_ru", 3, 9}, {"en_ru", 3, 0}} {
		_, err := db.Exec(`
			INSERT INTO review_events (user_id,user_card_id,direction,answered_at,is_correct)
			SELECT ?, card.id, 'en_to_ru', ?, CASE WHEN n <= ? THEN 1 ELSE 0 END
			FROM generate_series(1,10) n CROSS JOIN (
				SELECT uc.id FROM user_cards uc JOIN training_cards tc ON tc.id=uc.training_card_id
				WHERE uc.user_id=? AND tc.course_code=? LIMIT 1
			) card`, user.ID, now.AddDate(0, 0, -bucket.days), bucket.correct, user.ID, bucket.course)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.sendNotificationIfNeeded(user, now); err != nil {
		t.Fatal(err)
	}
	msg := client.lastParams.Get("text")
	for _, want := range []string{"испанский", "60%", "90%"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("reminder missing %q: %s", want, msg)
		}
	}
	code, err := courses.ResolveCurrentCourseCode(ctx, user.ID, "en_ru")
	if err != nil || code != "es_ru" {
		t.Fatalf("course after sending = %q, %v", code, err)
	}
}

func TestNotificationService_TimeWithoutCardsAndNoReminderAfterPractice(t *testing.T) {
	db := testutil.SetupTestDB(t)
	log := zap.NewNop()
	users := repository.NewUserRepository(db, log)
	user, err := users.GetOrCreateUser(7102)
	if err != nil {
		t.Fatal(err)
	}
	courses := repository.NewCourseRepository(db, log)
	course, err := courses.SelectCurrentCourse(context.Background(), user.ID, "es_ru")
	if err != nil {
		t.Fatal(err)
	}
	madrid, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 28, 19, 0, 0, 0, madrid)
	_, err = db.Exec(`INSERT INTO daily_course_stats(user_course_id,local_date,active_seconds) VALUES (?,?,4500)`,
		course.UserCourse.ID, now.AddDate(0, 0, -1).Format(time.DateOnly))
	if err != nil {
		t.Fatal(err)
	}
	client := &mockTelegramClientNS{}
	svc := NewNotificationService(newTestBotNS(client), users, repository.NewUserCardRepository(db, log),
		repository.NewNudgeRepository(db, log), repository.NewSessionRepository(db, log), log)
	svc.SetCourses(courses, "en_ru")
	if err := svc.sendNotificationIfNeeded(user, now); err != nil || !strings.Contains(client.lastParams.Get("text"), "1 ч 15 мин") {
		t.Fatalf("time-only reminder: %v, %v", client.lastParams, err)
	}
	user, err = users.GetUserByTelegramID(user.TelegramID)
	if err != nil {
		t.Fatal(err)
	}
	client.lastParams = nil
	if err := svc.sendNotificationIfNeeded(user, now.AddDate(0, 0, 1)); err != nil || client.lastParams != nil {
		t.Fatalf("same sole fact the next day: %v, %v", client.lastParams, err)
	}
	later := now.AddDate(0, 0, 3)
	// An English grammar answer at 00:05 local is still on yesterday's UTC date.
	_, err = db.Exec(`INSERT INTO grammar_attempts(user_id,language,course_id,chapter_id,theory_block_id,question_id,is_correct,answered_at)
		VALUES (?,'en','en','1','1','1',true,?)`, user.ID, time.Date(later.Year(), later.Month(), later.Day(), 0, 5, 0, 0, madrid))
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.sendNotificationIfNeeded(user, later); err != nil || client.lastParams != nil {
		t.Fatalf("reminder after studying grammar today: %v, %v", client.lastParams, err)
	}
	if err := svc.sendNotificationIfNeeded(user, later.AddDate(0, 0, 1)); err != nil || client.lastParams == nil {
		t.Fatalf("time-only reminder should resume: %v, %v", client.lastParams, err)
	}
}
