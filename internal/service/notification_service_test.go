package service

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"tgbot-skeleton/internal/models"
	"tgbot-skeleton/internal/repository"
	"tgbot-skeleton/internal/testutil"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"go.uber.org/zap"
)

func TestNewNotificationService(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	bot := (*tgbotapi.BotAPI)(nil)
	userRepo := (*repository.UserRepository)(nil)
	userCardRepo := (*repository.UserCardRepository)(nil)
	nudgeRepo := (*repository.NudgeRepository)(nil)
	sessionRepo := (*repository.SessionRepository)(nil)

	service := NewNotificationService(bot, userRepo, userCardRepo, nudgeRepo, sessionRepo, logger)
	_ = service // Verify service is created
}

func TestNotificationService_CheckAndSendNotifications_NoUsers(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDB(t)
	userRepo := repository.NewUserRepository(db, logger)
	userCardRepo := repository.NewUserCardRepository(db, logger)
	nudgeRepo := repository.NewNudgeRepository(db, logger)
	sessionRepo := repository.NewSessionRepository(db, logger)
	service := NewNotificationService(nil, userRepo, userCardRepo, nudgeRepo, sessionRepo, logger)
	// No users in DB — checkAndSendNotifications should not panic and should return without sending
	service.checkAndSendNotifications()
}

// TestNotificationService_CheckAndSendNotifications_InvalidTimezone covers user with invalid timezone (uses UTC).
func TestNotificationService_CheckAndSendNotifications_InvalidTimezone(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDB(t)
	userRepo := repository.NewUserRepository(db, logger)
	userCardRepo := repository.NewUserCardRepository(db, logger)
	nudgeRepo := repository.NewNudgeRepository(db, logger)
	sessionRepo := repository.NewSessionRepository(db, logger)
	service := NewNotificationService(nil, userRepo, userCardRepo, nudgeRepo, sessionRepo, logger)

	user, err := userRepo.GetOrCreateUser(7777)
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}
	_, err = db.Exec("UPDATE users SET timezone = ? WHERE id = ?", "Invalid/Zone", user.ID)
	if err != nil {
		t.Fatalf("UPDATE timezone: %v", err)
	}
	_ = userRepo.UpdateUserPreferredTime(user.ID, "19:00")
	service.checkAndSendNotifications()
	// Should not panic; invalid timezone path uses UTC
}

// TestNotificationService_CheckAndSendNotifications_InvalidPreferredTime covers user with unparseable preferred time (uses 19:00).
func TestNotificationService_CheckAndSendNotifications_InvalidPreferredTime(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDB(t)
	userRepo := repository.NewUserRepository(db, logger)
	userCardRepo := repository.NewUserCardRepository(db, logger)
	nudgeRepo := repository.NewNudgeRepository(db, logger)
	sessionRepo := repository.NewSessionRepository(db, logger)
	service := NewNotificationService(nil, userRepo, userCardRepo, nudgeRepo, sessionRepo, logger)

	user, err := userRepo.GetOrCreateUser(7778)
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}
	_, _ = db.Exec("UPDATE users SET timezone = ? WHERE id = ?", "UTC", user.ID)
	_ = userRepo.UpdateUserPreferredTime(user.ID, "25:99")
	service.checkAndSendNotifications()
	// Should not panic; invalid preferred time path uses 19:00
}

// TestNotificationService_SendNotificationIfNeeded_CustomFrequencyNotEnoughDays covers N-day frequency when not enough days passed.
func TestNotificationService_SendNotificationIfNeeded_CustomFrequencyNotEnoughDays(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDB(t)
	userRepo := repository.NewUserRepository(db, logger)
	userCardRepo := repository.NewUserCardRepository(db, logger)
	nudgeRepo := repository.NewNudgeRepository(db, logger)
	sessionRepo := repository.NewSessionRepository(db, logger)
	svc := NewNotificationService(nil, userRepo, userCardRepo, nudgeRepo, sessionRepo, logger)

	user, err := userRepo.GetOrCreateUser(7779)
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}
	settings := models.UserSettings{
		NotificationFrequency: "5",
		LastNotificationDate:  time.Now().UTC().AddDate(0, 0, -2).Format("2006-01-02"),
	}
	js, _ := json.Marshal(settings)
	_ = userRepo.UpdateUserSettings(user.ID, string(js))
	user, _ = userRepo.GetUserByTelegramID(7779)
	userNow := time.Now().UTC()

	err = svc.sendNotificationIfNeeded(user, userNow)
	if err != nil {
		t.Errorf("sendNotificationIfNeeded with custom frequency (not enough days) should return nil, got %v", err)
	}
}

func TestSelectReminder(t *testing.T) {
	for _, tc := range []struct {
		group string
		stats repository.ReminderStats
	}{
		{"accuracy_up", repository.ReminderStats{Answers: 20, Correct: 18, PreviousAnswers: 20, PreviousCorrect: 12}},
		{"accuracy_down", repository.ReminderStats{Answers: 20, Correct: 12, PreviousAnswers: 20, PreviousCorrect: 18}},
		{"accurate", repository.ReminderStats{Answers: 20, Correct: 18}},
		{"perfect", repository.ReminderStats{Answers: 20, Correct: 20}},
		{"practice", repository.ReminderStats{Answers: 20, Correct: 8}},
		{"pace_up", repository.ReminderStats{Answers: 40, Correct: 28, PreviousAnswers: 20, PreviousCorrect: 14}},
		{"pace_down", repository.ReminderStats{Answers: 10, Correct: 7, PreviousAnswers: 20, PreviousCorrect: 14}},
		{"pause", repository.ReminderStats{PreviousAnswers: 20}},
		{"reading", repository.ReminderStats{TextsRead: 1}},
		{"breadth", repository.ReminderStats{Words: 3, Answers: 4}},
		{"week", repository.ReminderStats{Answers: 2, Correct: 2}},
		{"due", repository.ReminderStats{}},
	} {
		t.Run(tc.group, func(t *testing.T) {
			m := selectReminder(1, "2026-11-28", 21, tc.stats, nil)
			if m.group != tc.group || strings.ContainsAny(m.text, "{}?") {
				t.Fatalf("unexpected reminder %+v", m)
			}
		})
	}
	// Cold starts have only the queue. Exhaust every wording before repeating the first.
	var history []string
	for i := 0; i < len(reminderCopy["due"]); i++ {
		m := selectReminder(1, "2026-11-28", 21, repository.ReminderStats{}, history)
		if slices.Contains(history, m.id) || !strings.Contains(m.text, "21 карточка") {
			t.Fatalf("unexpected fallback %+v after %v", m, history)
		}
		history = append([]string{m.id}, history...)
	}
	next := selectReminder(1, "2026-11-28", 21, repository.ReminderStats{}, history)
	if next.id != history[len(history)-1] {
		t.Fatalf("expected least recent wording, got %s", next.id)
	}
}

func TestNotificationService_ShouldDisableNotificationsOnError(t *testing.T) {
	logger := zap.NewNop()
	svc := NewNotificationService(nil, nil, nil, nil, nil, logger)

	if svc.shouldDisableNotificationsOnError(nil) {
		t.Error("nil error should not disable")
	}
	if !svc.shouldDisableNotificationsOnError(assertAnError("forbidden: bot was blocked by the user")) {
		t.Error("blocked by user should disable")
	}
	if !svc.shouldDisableNotificationsOnError(assertAnError("bad request: chat not found")) {
		t.Error("chat not found should disable")
	}
	if svc.shouldDisableNotificationsOnError(assertAnError("some other error")) {
		t.Error("other error should not disable")
	}
}

func assertAnError(s string) error { return &errString{s} }

type errString struct{ s string }

func (e *errString) Error() string { return e.s }

func TestNotificationService_SendNotificationIfNeeded_Never(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDB(t)
	userRepo := repository.NewUserRepository(db, logger)
	userCardRepo := repository.NewUserCardRepository(db, logger)
	nudgeRepo := repository.NewNudgeRepository(db, logger)
	sessionRepo := repository.NewSessionRepository(db, logger)
	svc := NewNotificationService(nil, userRepo, userCardRepo, nudgeRepo, sessionRepo, logger)

	user, err := userRepo.GetOrCreateUser(1001)
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}
	settings := models.UserSettings{NotificationFrequency: "never"}
	js, _ := json.Marshal(settings)
	if err := userRepo.UpdateUserSettings(user.ID, string(js)); err != nil {
		t.Fatalf("UpdateUserSettings: %v", err)
	}
	user, _ = userRepo.GetUserByTelegramID(1001)
	userNow := time.Now().UTC().Truncate(time.Hour).Add(20 * time.Hour) // 20:00 UTC

	err = svc.sendNotificationIfNeeded(user, userNow)
	if err != nil {
		t.Errorf("sendNotificationIfNeeded with never should return nil, got %v", err)
	}
}

func TestNotificationService_SendNotificationIfNeeded_DueCountLow(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDB(t)
	userRepo := repository.NewUserRepository(db, logger)
	userCardRepo := repository.NewUserCardRepository(db, logger)
	nudgeRepo := repository.NewNudgeRepository(db, logger)
	sessionRepo := repository.NewSessionRepository(db, logger)
	svc := NewNotificationService(nil, userRepo, userCardRepo, nudgeRepo, sessionRepo, logger)

	user, err := userRepo.GetOrCreateUser(1002)
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}
	_ = userRepo.UpdateUserPreferredTime(user.ID, "00:00")
	_, _ = db.Exec("UPDATE users SET timezone = ? WHERE id = ?", "UTC", user.ID)
	user, _ = userRepo.GetUserByTelegramID(1002)
	userNow := time.Now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour) // noon today

	// No user_cards => GetDueCount returns 0 => sendNotificationIfNeeded returns nil (not enough cards)
	err = svc.sendNotificationIfNeeded(user, userNow)
	if err != nil {
		t.Errorf("sendNotificationIfNeeded with dueCount < 10 should return nil, got %v", err)
	}
}

func TestNotificationService_SendNotificationIfNeeded_HasNudgeToday(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDB(t)
	userRepo := repository.NewUserRepository(db, logger)
	userCardRepo := repository.NewUserCardRepository(db, logger)
	nudgeRepo := repository.NewNudgeRepository(db, logger)
	sessionRepo := repository.NewSessionRepository(db, logger)
	svc := NewNotificationService(nil, userRepo, userCardRepo, nudgeRepo, sessionRepo, logger)

	user, err := userRepo.GetOrCreateUser(1003)
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}
	settings := models.UserSettings{NotificationFrequency: "daily"}
	js, _ := json.Marshal(settings)
	_ = userRepo.UpdateUserSettings(user.ID, string(js))
	_ = userRepo.UpdateUserPreferredTime(user.ID, "00:00")
	_, _ = db.Exec("UPDATE users SET timezone = ? WHERE id = ?", "UTC", user.ID)
	localDate := time.Now().UTC().Format("2006-01-02")
	nudge := &models.TrainingNudge{UserID: user.ID, LocalDate: localDate, DueCountAtSend: 15}
	if _, err := nudgeRepo.CreateNudge(nudge); err != nil {
		t.Fatalf("CreateNudge: %v", err)
	}
	user, _ = userRepo.GetUserByTelegramID(1003)
	userNow := time.Now().UTC().Truncate(24 * time.Hour).Add(14 * time.Hour)

	err = svc.sendNotificationIfNeeded(user, userNow)
	if err != nil {
		t.Errorf("sendNotificationIfNeeded when already nudged today should return nil, got %v", err)
	}
}

func TestNotificationService_CheckAndSendNotifications_WithUserInWindow(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDB(t)
	userRepo := repository.NewUserRepository(db, logger)
	userCardRepo := repository.NewUserCardRepository(db, logger)
	nudgeRepo := repository.NewNudgeRepository(db, logger)
	sessionRepo := repository.NewSessionRepository(db, logger)
	svc := NewNotificationService(nil, userRepo, userCardRepo, nudgeRepo, sessionRepo, logger)

	user, err := userRepo.GetOrCreateUser(1004)
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}
	// Preferred 00:00 UTC so any hour is in window; dueCount will be 0 so we never actually send
	_ = userRepo.UpdateUserPreferredTime(user.ID, "00:00")
	_, _ = db.Exec("UPDATE users SET timezone = ? WHERE id = ?", "UTC", user.ID)
	settings := models.UserSettings{NotificationFrequency: "daily"}
	js, _ := json.Marshal(settings)
	_ = userRepo.UpdateUserSettings(user.ID, string(js))

	svc.checkAndSendNotifications()
	// No panic; with nil bot we skip send and return nil; with 0 due cards we might not reach send
}

func TestNotificationService_DisableUserNotifications(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDB(t)
	userRepo := repository.NewUserRepository(db, logger)
	nudgeRepo := repository.NewNudgeRepository(db, logger)
	svc := NewNotificationService(nil, userRepo, nil, nudgeRepo, nil, logger)

	user, err := userRepo.GetOrCreateUser(1005)
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}
	settings := models.UserSettings{NotificationFrequency: "daily"}
	js, _ := json.Marshal(settings)
	_ = userRepo.UpdateUserSettings(user.ID, string(js))
	user, _ = userRepo.GetUserByTelegramID(1005)

	err = svc.disableUserNotifications(user)
	if err != nil {
		t.Fatalf("disableUserNotifications: %v", err)
	}
	user, _ = userRepo.GetUserByTelegramID(1005)
	if !strings.Contains(user.SettingsJSON, "never") {
		t.Errorf("expected settings to contain never, got %q", user.SettingsJSON)
	}
}

// TestNotificationService_SendNotificationIfNeeded_InvalidSettingsJSON covers the branch where
// user.SettingsJSON fails to unmarshal (warn path, then continues with defaults).
func TestNotificationService_SendNotificationIfNeeded_InvalidSettingsJSON(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDB(t)
	userRepo := repository.NewUserRepository(db, logger)
	userCardRepo := repository.NewUserCardRepository(db, logger)
	nudgeRepo := repository.NewNudgeRepository(db, logger)
	sessionRepo := repository.NewSessionRepository(db, logger)
	svc := NewNotificationService(nil, userRepo, userCardRepo, nudgeRepo, sessionRepo, logger)

	user, err := userRepo.GetOrCreateUser(1006)
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}
	_ = userRepo.UpdateUserPreferredTime(user.ID, "00:00")
	_, _ = db.Exec("UPDATE users SET timezone = ? WHERE id = ?", "UTC", user.ID)
	user, _ = userRepo.GetUserByTelegramID(1006)
	// Override in memory to trigger Unmarshal error in sendNotificationIfNeeded
	user.SettingsJSON = `{ invalid json }`
	userNow := time.Now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)

	err = svc.sendNotificationIfNeeded(user, userNow)
	if err != nil {
		t.Errorf("sendNotificationIfNeeded with invalid SettingsJSON should not return error (uses defaults), got %v", err)
	}
}

// TestNotificationService_DisableUserNotifications_InvalidSettingsJSON covers disableUserNotifications
// when user has invalid JSON in settings (warn path, then sets never and saves).
func TestNotificationService_DisableUserNotifications_InvalidSettingsJSON(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	db := testutil.SetupTestDB(t)
	userRepo := repository.NewUserRepository(db, logger)
	nudgeRepo := repository.NewNudgeRepository(db, logger)
	svc := NewNotificationService(nil, userRepo, nil, nudgeRepo, nil, logger)

	user, err := userRepo.GetOrCreateUser(1007)
	if err != nil {
		t.Fatalf("GetOrCreateUser: %v", err)
	}
	_, _ = db.Exec("UPDATE users SET settings_json = ? WHERE id = ?", `{ broken }`, user.ID)
	user, _ = userRepo.GetUserByTelegramID(1007)

	err = svc.disableUserNotifications(user)
	if err != nil {
		t.Fatalf("disableUserNotifications with invalid JSON should still succeed: %v", err)
	}
	user, _ = userRepo.GetUserByTelegramID(1007)
	if !strings.Contains(user.SettingsJSON, "never") {
		t.Errorf("expected settings to contain never after disable, got %q", user.SettingsJSON)
	}
}

func TestSelectReminderRotatesAcrossActivitiesBeforeReusingOne(t *testing.T) {
	stats := repository.ReminderStats{
		Answers: 20, Correct: 20, Words: 15,
		GrammarAnswers: 10, GrammarCorrect: 9, GrammarFixed: 3,
		TextsRead: 3, ReadingCategories: 2, ChatMessages: 8, LongestDialogue: 6,
		TimedDays: 4, Minutes: 36, PeakMinutes: 12, PeakWeekday: 3, Journeys: 1,
		VoiceTasks: 1, Sentences: 1, VerbForms: 4, DifferentVerbs: 2,
	}
	families := map[string]bool{}
	var history []string
	for range 9 {
		m := selectReminder(1, "2026-11-28", 70, stats, history)
		family := reminderFamily(m.group)
		if m.text == "" || strings.ContainsAny(m.text, "{}") || families[family] {
			t.Fatalf("rotation picked %+v after %v", m, history)
		}
		families[family] = true
		history = append([]string{m.id}, history...)
	}
	if got := selectReminder(1, "2026-11-28", 0, repository.ReminderStats{Answers: 20}, nil); got.id != "" {
		t.Fatalf("unexpected vocabulary-only reminder with no due cards: %+v", got)
	}
}

func TestSelectReminderNonCardTopics(t *testing.T) {
	for _, tc := range []struct {
		group string
		stats repository.ReminderStats
	}{
		{"grammar_fixed", repository.ReminderStats{GrammarFixed: 2}},
		{"grammar_test", repository.ReminderStats{TestsPassed: 1}},
		{"grammar_range", repository.ReminderStats{GrammarChapters: 3}},
		{"grammar_strong", repository.ReminderStats{GrammarAnswers: 10, GrammarCorrect: 9}},
		{"grammar_tricky", repository.ReminderStats{GrammarAnswers: 10, GrammarCorrect: 3}},
		{"grammar_week", repository.ReminderStats{GrammarAnswers: 4}},
		{"reading_range", repository.ReminderStats{TextsRead: 3, ReadingCategories: 2}},
		{"reading_focus", repository.ReminderStats{TextsRead: 3, ReadingCategories: 1}},
		{"reading_title", repository.ReminderStats{TextsRead: 1, LastText: "El parque"}},
		{"reading", repository.ReminderStats{TextsRead: 1}},
		{"chat_depth", repository.ReminderStats{ChatMessages: 8, LongestDialogue: 5}},
		{"chat_scene", repository.ReminderStats{ChatMessages: 8, LongestDialogue: 5, LongestScene: "В кафе"}},
		{"reading_levels", repository.ReminderStats{TextsRead: 2, LowestReadingLevel: "A2", HighestReadingLevel: "B1"}},
		{"course_read_chat", repository.ReminderStats{TextsRead: 2, PreviousChatMessages: 8}},
		{"chat_range", repository.ReminderStats{ChatMessages: 2, Scenarios: 2}},
		{"chat_quiet", repository.ReminderStats{PreviousChatMessages: 7}},
		{"chat_back", repository.ReminderStats{ChatMessages: 4, HadEarlierChat: true}},
		{"chat_week", repository.ReminderStats{ChatMessages: 4}},
		{"time_spread", repository.ReminderStats{Minutes: 37, PeakMinutes: 11, TimedDays: 4}},
		{"time_peak", repository.ReminderStats{Minutes: 50, PeakMinutes: 30, PeakWeekday: 6, TimedDays: 3}},
		{"time_up", repository.ReminderStats{Minutes: 40, PreviousMinutes: 24}},
		{"time_down", repository.ReminderStats{Minutes: 24, PreviousMinutes: 55}},
		{"time_week", repository.ReminderStats{Minutes: 75}},
		{"time_pause", repository.ReminderStats{PreviousMinutes: 60}},
		{"course_route", repository.ReminderStats{Journeys: 2}},
		{"course_mix", repository.ReminderStats{GrammarAnswers: 2, ChatMessages: 4, TextsRead: 1}},
		{"voice_week", repository.ReminderStats{VoiceTasks: 2}},
		{"voice_retry", repository.ReminderStats{VoiceRetriesPassed: 1}},
		{"verbs_week", repository.ReminderStats{VerbForms: 4, DifferentVerbs: 2}},
		{"verbs_one", repository.ReminderStats{VerbForms: 4, DifferentVerbs: 1, SingleVerb: "salir"}},
		{"writing_week", repository.ReminderStats{Sentences: 2}},
		{"writing_clean", repository.ReminderStats{CleanSentences: 2, Sentences: 4}},
	} {
		t.Run(tc.group, func(t *testing.T) {
			m := selectReminder(1, "2026-11-28", 0, tc.stats, nil)
			if m.group != tc.group || m.text == "" {
				t.Fatalf("wrong topic: %+v", m)
			}
			for _, pattern := range reminderCopy[tc.group] {
				text := renderReminderText(pattern, 0, tc.stats)
				if strings.ContainsAny(text, "{}") || strings.Contains(text, "карточ") {
					t.Fatalf("wrong wording: %s", text)
				}
			}
		})
	}
}

func TestGoogleIdentityNoTelegramNotification(t *testing.T) {
	// No reminder metrics, nudges or transport are needed without Telegram.
	s := &NotificationService{}
	user := &models.User{ID: 1, SettingsJSON: `{"notification_frequency":"daily"}`}
	if err := s.sendNotificationIfNeeded(user, time.Now()); err != nil {
		t.Fatal(err)
	}
}
