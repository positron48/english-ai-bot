package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"tgbot-skeleton/internal/learning"
	"tgbot-skeleton/internal/models"
	"tgbot-skeleton/internal/repository"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"go.uber.org/zap"
)

// NotificationService handles daily training notifications
type NotificationService struct {
	bot           *tgbotapi.BotAPI
	userRepo      *repository.UserRepository
	userCardRepo  *repository.UserCardRepository
	courseRepo    *repository.CourseRepository
	defaultCourse string
	nudgeRepo     *repository.NudgeRepository
	sessionRepo   *repository.SessionRepository
	logger        *zap.Logger
	stopChan      chan struct{}
	checkInterval time.Duration // configurable for testing; defaults to 1 hour
	siteURL       string        // public website URL; training/lessons now happen there
}

// SetSiteURL sets the public website URL used by notification call-to-action buttons.
func (s *NotificationService) SetSiteURL(url string) {
	s.siteURL = strings.TrimSpace(url)
}

// SetCourses enables per-learner course selection for a multi-course database.
func (s *NotificationService) SetCourses(repo *repository.CourseRepository, defaultCode string) {
	s.courseRepo = repo
	s.defaultCourse = defaultCode
}

// NewNotificationService creates a new notification service
func NewNotificationService(
	bot *tgbotapi.BotAPI,
	userRepo *repository.UserRepository,
	userCardRepo *repository.UserCardRepository,
	nudgeRepo *repository.NudgeRepository,
	sessionRepo *repository.SessionRepository,
	logger *zap.Logger,
) *NotificationService {
	return &NotificationService{
		bot:          bot,
		userRepo:     userRepo,
		userCardRepo: userCardRepo,
		nudgeRepo:    nudgeRepo,
		sessionRepo:  sessionRepo,
		logger:       logger,
		stopChan:     make(chan struct{}),
	}
}

// Start starts the notification scheduler
func (s *NotificationService) Start(ctx context.Context) {
	s.logger.Info("starting notification service")

	// Check immediately on start
	go s.checkAndSendNotifications()

	// Then check periodically (default: every hour)
	interval := s.checkInterval
	if interval <= 0 {
		interval = 1 * time.Hour
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			s.logger.Info("notification service stopped")
			return
		case <-s.stopChan:
			s.logger.Info("notification service stopped")
			return
		case <-ticker.C:
			s.checkAndSendNotifications()
		}
	}
}

// Stop stops the notification service
func (s *NotificationService) Stop() {
	close(s.stopChan)
}

// checkAndSendNotifications checks and sends notifications to users
func (s *NotificationService) checkAndSendNotifications() {
	users, err := s.userRepo.GetAllUsers()
	if err != nil {
		s.logger.Error("failed to get users", zap.Error(err))
		return
	}

	now := time.Now()

	for _, user := range users {
		// Parse user's timezone
		loc, err := time.LoadLocation(user.Timezone)
		if err != nil {
			s.logger.Warn("invalid timezone, using UTC",
				zap.Int64("user_id", user.ID),
				zap.String("timezone", user.Timezone),
			)
			loc = time.UTC
		}

		// Get current time in user's timezone
		userNow := now.In(loc)

		// Parse preferred training time
		preferredTime, err := time.Parse("15:04", user.PreferredTrainingTime)
		if err != nil {
			s.logger.Warn("invalid preferred time, using 19:00",
				zap.Int64("user_id", user.ID),
				zap.String("preferred_time", user.PreferredTrainingTime),
			)
			preferredTime, _ = time.Parse("15:04", "19:00")
		}

		// Check if we're in the notification window
		// Window: from preferred_time to end of day (23:59:59)
		currentHour := userNow.Hour()
		currentMinute := userNow.Minute()
		preferredHour := preferredTime.Hour()
		preferredMinute := preferredTime.Minute()

		// Check if we're before the preferred time
		if currentHour < preferredHour || (currentHour == preferredHour && currentMinute < preferredMinute) {
			continue // Too early, skip
		}

		// Check if we should send notification
		if err := s.sendNotificationIfNeeded(user, userNow); err != nil {
			if s.shouldDisableNotificationsOnError(err) {
				s.logger.Warn("failed to send notification, disabling notifications for user",
					zap.Int64("user_id", user.ID),
					zap.Error(err),
				)
				if disableErr := s.disableUserNotifications(user); disableErr != nil {
					s.logger.Info("notification unsubscribe result",
						zap.Int64("user_id", user.ID),
						zap.String("status", "failed"),
						zap.Error(disableErr),
					)
				} else {
					s.logger.Info("notification unsubscribe result",
						zap.Int64("user_id", user.ID),
						zap.String("status", "success"),
					)
				}
				continue
			}
			s.logger.Error("failed to send notification",
				zap.Int64("user_id", user.ID),
				zap.Error(err),
			)
		}
	}
}

// sendNotificationIfNeeded sends a notification to a user if conditions are met
func (s *NotificationService) sendNotificationIfNeeded(user *models.User, userNow time.Time) error {
	if user.TelegramID <= 0 {
		return nil
	}
	localDate := userNow.Format("2006-01-02")

	// Parse user settings to check notification frequency
	var settings models.UserSettings
	if user.SettingsJSON != "" {
		if err := json.Unmarshal([]byte(user.SettingsJSON), &settings); err != nil {
			s.logger.Warn("failed to parse user settings, using defaults",
				zap.Int64("user_id", user.ID),
				zap.Error(err),
			)
		}
	}

	// Check notification frequency setting
	if settings.NotificationFrequency == "never" || settings.LastNotificationDate == localDate {
		return nil
	}

	// Check if we should send based on frequency
	if settings.NotificationFrequency != "" && settings.NotificationFrequency != "daily" {
		// Custom frequency: every N days
		days, err := strconv.Atoi(settings.NotificationFrequency)
		if err == nil && days > 0 {
			// Check last notification date
			if settings.LastNotificationDate != "" {
				lastDate, err := time.ParseInLocation("2006-01-02", settings.LastNotificationDate, userNow.Location())
				if err == nil && userNow.Before(lastDate.AddDate(0, 0, days)) {
					return nil
				}
			}
		}
	}

	// Check if already sent nudge today
	hasNudge, err := s.nudgeRepo.HasNudgeToday(user.ID, localDate)
	if err != nil {
		return fmt.Errorf("failed to check nudge: %w", err)
	}
	if hasNudge {
		return nil // Already sent today
	}

	// Check if user already trained today
	activeToday, err := s.sessionRepo.HasReminderActivityToday(user.ID, userNow)
	if err != nil {
		return fmt.Errorf("failed to check activity today: %w", err)
	}
	if activeToday {
		return nil // Already trained today
	}

	courseCode := ""
	if s.courseRepo != nil {
		courseCode, err = s.courseRepo.ResolveCurrentCourseCode(context.Background(), user.ID, s.defaultCourse)
		if err != nil {
			return fmt.Errorf("resolve notification course: %w", err)
		}
	}
	dueCount, err := s.userCardRepo.GetDueCountForCourse(user.ID, courseCode, userNow)
	if err != nil {
		return fmt.Errorf("failed to get due count: %w", err)
	}

	if s.bot == nil {
		return nil
	}
	statsCourse := courseCode
	if statsCourse == "" {
		statsCourse = s.defaultCourse
	}
	stats, err := s.sessionRepo.GetReminderStats(user.ID, statsCourse, courseCode, userNow)
	if err != nil {
		s.logger.Warn("failed to load reminder statistics", zap.Int64("user_id", user.ID), zap.Error(err))
		stats = repository.ReminderStats{}
	}
	variant := selectReminder(user.ID, localDate, dueCount, stats, settings.RecentNotificationTemplates)
	if variant.id == "" {
		return nil
	}
	// A single statistic can remain eligible all week. Give it a break if there is
	// no other topic and no vocabulary queue to fall back on.
	if dueCount < 10 && len(settings.RecentNotificationTemplates) != 0 &&
		strings.HasPrefix(settings.RecentNotificationTemplates[0], variant.group+".") {
		last, err := time.ParseInLocation(time.DateOnly, settings.LastNotificationDate, userNow.Location())
		if err == nil && userNow.Before(last.AddDate(0, 0, 3)) {
			return nil
		}
	}
	message := variant.text
	if lang := TargetLangFromCourseCode(statsCourse); lang != "" {
		message = "Твой " + learning.TargetLangNameRUAccusative(lang) + "\n" + message
	}

	// Training now happens on the website: the call-to-action links to the site instead of
	// starting an in-bot session. If no site URL is configured, fall back to just the
	// unsubscribe button so we never send an invalid URL button.
	unsubscribeBtn := tgbotapi.NewInlineKeyboardButtonData("Отписаться", "notification_unsubscribe")
	var keyboard tgbotapi.InlineKeyboardMarkup
	if s.siteURL != "" {
		keyboard = tgbotapi.NewInlineKeyboardMarkup(
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonURL("Заниматься на сайте", s.siteURL),
				unsubscribeBtn,
			),
		)
	} else {
		keyboard = tgbotapi.NewInlineKeyboardMarkup(
			tgbotapi.NewInlineKeyboardRow(unsubscribeBtn),
		)
	}

	msg := tgbotapi.NewMessage(user.TelegramID, message)
	msg.ReplyMarkup = keyboard

	sentMsg, err := s.bot.Send(msg)
	if err != nil {
		return fmt.Errorf("failed to send message: %w", err)
	}

	// Record nudge
	nudge := &models.TrainingNudge{
		UserID:         user.ID,
		LocalDate:      localDate,
		DueCountAtSend: dueCount,
	}
	msgID := sentMsg.MessageID
	nudge.MessageID = &msgID

	if _, err := s.nudgeRepo.CreateNudge(nudge); err != nil {
		s.logger.Warn("failed to record nudge", zap.Error(err))
	}

	// Record rotation only after Telegram confirms delivery, alongside the existing frequency marker.
	const historyLimit = 28
	recent := append([]string{variant.id}, settings.RecentNotificationTemplates[:min(len(settings.RecentNotificationTemplates), historyLimit-1)]...)
	if _, err := s.userRepo.PatchUserSettings(user.ID, map[string]any{
		"last_notification_date": localDate, "recent_notification_templates": recent,
	}); err != nil {
		s.logger.Warn("failed to update notification history", zap.Error(err))
	}

	s.logger.Info("sent training notification",
		zap.Int64("user_id", user.ID),
		zap.Int64("telegram_id", user.TelegramID),
		zap.Int("due_count", dueCount),
	)

	return nil
}

func (s *NotificationService) shouldDisableNotificationsOnError(err error) bool {
	if err == nil {
		return false
	}

	errText := strings.ToLower(err.Error())
	return strings.Contains(errText, "forbidden: bot was blocked by the user") ||
		strings.Contains(errText, "bad request: chat not found")
}

func (s *NotificationService) disableUserNotifications(user *models.User) error {
	settings, err := s.userRepo.PatchUserSettings(user.ID, map[string]any{"notification_frequency": "never"})
	if err != nil {
		return fmt.Errorf("failed to persist disabled notifications: %w", err)
	}

	user.SettingsJSON = settings
	s.logger.Info("disabled notifications for user after delivery failure",
		zap.Int64("user_id", user.ID),
	)

	return nil
}
