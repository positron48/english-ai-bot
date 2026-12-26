package bot

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"tgbot-skeleton/internal/ai"
	"tgbot-skeleton/internal/cache"
	"tgbot-skeleton/internal/config"
	"tgbot-skeleton/internal/database"
	"tgbot-skeleton/internal/grammarbundle"
	"tgbot-skeleton/internal/models"
	"tgbot-skeleton/internal/repository"
	"tgbot-skeleton/internal/service"
	"tgbot-skeleton/internal/web"
	"tgbot-skeleton/internal/wordsetimport"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// Bot represents the Telegram bot
type Bot struct {
	api            *tgbotapi.BotAPI
	config         *config.Config
	logger         *zap.Logger
	handler        *Handler
	db             *database.DB
	trainingWorker *service.TrainingWorker
	// trainingWorkers holds per-course workers when training.multi_course is enabled
	// (one worker per active course on the unified DB). Empty in single-course mode.
	trainingWorkers      []*service.TrainingWorker
	pronunciationService *service.PronunciationService
	notificationService  *service.NotificationService
	sentenceWorker       *service.SentenceCompositionWorker
	webRouter            *web.Router
	// shutdownCtxFn returns the context used for http.Server.Shutdown; defaults to context.Background.
	// Overridable in tests to exercise the shutdown-error path.
	shutdownCtxFn func() context.Context
	// dbCloseFn closes the database; defaults to b.db.Close.
	// Overridable in tests to exercise the db-close-error path.
	dbCloseFn func() error
}

// New creates a new bot instance
func New(cfg *config.Config, log *zap.Logger) (*Bot, error) {
	// Initialize Telegram bot (optional - app can work without it)
	var bot *tgbotapi.BotAPI
	var err error

	if cfg.Telegram.Token != "" {
		endpoint := tgbotapi.APIEndpoint
		if cfg.Telegram.APIBaseURL != "" {
			endpoint = normalizeAPIEndpoint(cfg.Telegram.APIBaseURL)
		}

		var httpClient tgbotapi.HTTPClient = &http.Client{}
		if cfg.Telegram.Socks5ProxyAddr != "" {
			telegramClient, clientErr := newTelegramHTTPClientWithSocks5Proxy(cfg.Telegram.Socks5ProxyAddr, cfg.Telegram.UpdatesTimeout, log)
			if clientErr != nil {
				err = clientErr
			} else {
				httpClient = telegramClient
			}
		}

		if err == nil {
			bot, err = tgbotapi.NewBotAPIWithClient(cfg.Telegram.Token, endpoint, httpClient)
		}
		if err != nil {
			log.Warn("failed to initialize Telegram bot, continuing without it",
				zap.Error(err),
				zap.String("note", "Web application will continue to work, but Telegram features will be disabled"))
			bot = nil
		} else {
			// Disable debug mode to avoid verbose Telegram API logs
			bot.Debug = false
			log.Info("authorized on account", zap.String("username", bot.Self.UserName))
		}
	} else {
		log.Info("Telegram token not provided, running without Telegram bot")
	}

	// Initialize database
	db, err := database.NewWithConfig(cfg.Database.Driver, cfg.Database.Path, cfg.Database.URL, log)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize database: %w", err)
	}

	// Redis is optional and provisioned separately in the cluster; an unreachable or unconfigured
	// Redis must never block startup — course-map caching just stays disabled (see internal/cache).
	var redisClient *redis.Client
	if addr := strings.TrimSpace(cfg.Redis.Addr); addr != "" {
		redisClient = redis.NewClient(&redis.Options{
			Addr:     addr,
			Password: cfg.Redis.Password,
			DB:       cfg.Redis.DB,
		})
		pingCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		pingErr := redisClient.Ping(pingCtx).Err()
		cancel()
		if pingErr != nil {
			log.Warn("redis unreachable at startup, course-map caching disabled", zap.String("addr", addr), zap.Error(pingErr))
			redisClient = nil
		} else {
			log.Info("redis connected", zap.String("addr", addr))
		}
	}
	courseMapCache := cache.NewRedisCache(redisClient, log)

	// Create AI service
	aiHTTPTimeout := ai.ParseHTTPTimeout(cfg.AI.RequestTimeout)
	aiService := ai.NewServiceWithTimeoutAndSocks5Proxy(
		cfg.AI.URL,
		cfg.AI.Model,
		cfg.AI.APIKey,
		cfg.AI.Prompt,
		aiHTTPTimeout,
		cfg.AI.Socks5Proxy,
		log,
	)
	log.Info("text LLM provider configured",
		zap.String("provider", cfg.AI.Provider),
		zap.String("model", cfg.AI.Model),
		zap.String("url", cfg.AI.URL),
	)
	if cfg.AI.Socks5Proxy != "" {
		log.Info("SOCKS5 proxy enabled for text LLM requests", zap.String("addr", cfg.AI.Socks5Proxy))
	}
	// NPC role-play conversations use a stronger instruction-following model than dictionary/
	// training generation when AI_CONVERSATION_MODEL is set (empty falls back to AI_MODEL).
	if cfg.AI.ConversationModel != "" {
		aiService.SetConversationModel(cfg.AI.ConversationModel)
		log.Info("conversation model override active", zap.String("model", cfg.AI.ConversationModel))
	}

	aiService.SetSentenceModel(cfg.AI.SentenceModel)
	aiService.SetSentenceReasoningEffort(cfg.AI.SentenceReasoningEffort)
	if cfg.AI.SentenceModel != "" {
		log.Info("sentence model override active", zap.String("model", cfg.AI.SentenceModel), zap.String("reasoning_effort", cfg.AI.SentenceReasoningEffort))
	}

	// Load Spanish dictionary-lookup prompt for the es_ru course so word-card generation
	// doesn't validate Spanish words against the default English-only prompt.
	if esPrompt, err := ai.LoadRenderedPromptFile("prompts/teacher-ru-es.txt", "ru", "es", "ru-es"); err != nil {
		log.Warn("failed to load es_ru dictionary prompt file, Spanish word-card generation will use the default prompt",
			zap.Error(err),
		)
	} else {
		aiService.SetDictionaryPromptForCourse("es_ru", esPrompt)
	}

	// Load training prompt (same template engine as AI_PROMPT_FILE: {{native_lang}}, {{target_lang}}, {{pair}})
	if cfg.Training.PromptFile != "" {
		trainingPrompt, err := ai.LoadRenderedPromptFile(cfg.Training.PromptFile, cfg.Learning.NativeLang, cfg.Learning.TargetLang, cfg.Learning.Pair)
		if err != nil {
			log.Warn("failed to load training prompt file, training worker will not work",
				zap.String("file", cfg.Training.PromptFile),
				zap.Error(err),
			)
		} else {
			aiService.SetTrainingPrompt(trainingPrompt)
		}
	}

	// Load Spanish training-card prompt for the es_ru course so training-card generation
	// (examples, distractors, etc.) doesn't use the default English-only training prompt.
	if esTrainingPrompt, err := ai.LoadRenderedPromptFile("prompts/training-card-ru-es.txt", "ru", "es", "ru-es"); err != nil {
		log.Warn("failed to load es_ru training prompt file, Spanish training-card generation will use the default prompt",
			zap.Error(err),
		)
	} else {
		aiService.SetTrainingPromptForCourse("es_ru", esTrainingPrompt)
	}

	// Create repositories
	conn := db.GetConnection()

	// Zero-touch bootstrap for English frequency word sets.
	if err := wordsetimport.AutoSyncEnglishWordSets(context.Background(), cfg, conn, log); err != nil {
		log.Warn("english word sets bootstrap skipped due to error", zap.Error(err))
	}
	if err := wordsetimport.AutoSyncEnglishMustHaveWordSets(context.Background(), cfg, conn, log); err != nil {
		log.Warn("english must-have word sets bootstrap skipped due to error", zap.Error(err))
	}
	courseRepo := repository.NewCourseRepository(conn, log)
	if summary, err := courseRepo.BackfillUserCoursesForLearning(context.Background(), cfg.Learning); err != nil {
		log.Warn("linglow user_courses bootstrap skipped due to error", zap.Error(err))
	} else {
		log.Info("linglow user_courses bootstrap completed",
			zap.String("course_code", summary.CourseCode),
			zap.Int64("course_id", summary.CourseID),
			zap.Int64("users_scanned", summary.UsersScanned),
			zap.Int64("existing", summary.Existing),
			zap.Int64("created", summary.Created),
		)
	}
	if courseCodes, err := courseRepo.ListActiveCourseCodes(context.Background()); err != nil {
		log.Warn("linglow content mapping bootstrap skipped: failed to list active courses", zap.Error(err))
	} else {
		for _, courseCode := range courseCodes {
			bundleID := repository.GrammarBundleIDForCourse(courseCode)
			summary, err := courseRepo.MapLegacyContent(context.Background(), courseCode, bundleID)
			if err != nil {
				log.Warn("linglow content mapping bootstrap skipped due to error",
					zap.String("course_code", courseCode),
					zap.Error(err),
				)
				continue
			}
			log.Info("linglow content mapping bootstrap completed",
				zap.String("course_code", summary.CourseCode),
				zap.Int64("course_id", summary.CourseID),
				zap.Int64("modules_created", summary.ModulesCreated),
				zap.Int64("items_created", summary.ItemsCreated),
				zap.Int64("modules_total", summary.ModulesTotal),
				zap.Int64("items_total", summary.ItemsTotal),
			)
		}
	}
	if summary, err := courseRepo.TagLegacyWordTablesForLearning(context.Background(), cfg.Learning); err != nil {
		log.Warn("linglow legacy course tagging skipped due to error", zap.Error(err))
	} else {
		log.Info("linglow legacy course tagging completed",
			zap.String("course_code", summary.CourseCode),
			zap.Any("tagged", summary.Tagged),
		)
	}

	wordRepo := repository.NewWordRepository(conn, log)
	userRepo := repository.NewUserRepository(conn, log)
	trainingCardRepo := repository.NewTrainingCardRepository(conn, log)
	userCardRepo := repository.NewUserCardRepository(conn, log)
	sessionRepo := repository.NewSessionRepository(conn, log)
	cbRepo := repository.NewCircuitBreakerRepository(conn, log)
	nudgeRepo := repository.NewNudgeRepository(conn, log)

	// Create services
	userWordMasteringRepo := repository.NewUserWordMasteringRepository(conn, log)
	wordService := service.NewWordServiceWithMastering(wordRepo, trainingCardRepo, userCardRepo, userWordMasteringRepo, aiService, cfg.Learning, log)
	pronunciationService := service.NewPronunciationService(cfg.TTS, cfg.Learning, wordRepo, log)
	ttsCbRepo := repository.NewTTSCircuitBreakerRepository(conn, log)
	ttsCbService := service.NewCircuitBreakerService(ttsCbRepo, cfg.TTS.CircuitBreakerThreshold, log)
	pronunciationService.SetCircuitBreaker(ttsCbService)
	wordService.SetPronunciationService(pronunciationService)
	verbFormsRepoForSync := repository.NewVerbFormsRepository(conn, log)
	verbTrainingForWordSync := service.NewVerbTrainingService(verbFormsRepoForSync, cfg.Learning, cfg.Training, log)
	wordService.SetVerbFormCardsSync(cfg.Training, func(userID int64) error {
		u, err := userRepo.GetUserByID(userID)
		var scopes []string
		switch {
		case err != nil || u == nil || strings.TrimSpace(u.SettingsJSON) == "":
			scopes = models.DefaultSpanishVerbScopes()
		default:
			var settings models.UserSettings
			if err := json.Unmarshal([]byte(u.SettingsJSON), &settings); err != nil {
				scopes = models.DefaultSpanishVerbScopes()
			} else {
				scopes = service.ResolveVerbScopes(&settings, cfg.Learning)
			}
		}
		if len(scopes) == 0 {
			scopes = models.DefaultSpanishVerbScopes()
		}
		return verbTrainingForWordSync.EnsureVerbFormUserCards(userID, scopes)
	})
	srsService := service.NewSRSService(userCardRepo, cfg.Learning, log)
	trainingService := service.NewTrainingService(userCardRepo, trainingCardRepo, sessionRepo, userWordMasteringRepo, cfg.Learning, log)
	targetLang := strings.ToLower(strings.TrimSpace(cfg.Learning.TargetLang))
	optionsService := service.NewOptionsService(trainingCardRepo, log, targetLang)
	cbService := service.NewCircuitBreakerService(cbRepo, cfg.Training.CircuitBreakerThreshold, log)

	// Build a WordService per active course so a user can switch language inside the bot.
	// WordService is bound to a single learning config (Spanish gender lexicon, verb-form
	// sync, course_code scoping), so we instantiate one per course instead of making it
	// multi-lingual. The repos and AI service are course-agnostic; only the learning config
	// differs, so the extra instances are cheap.
	buildWordService := func(learning config.LearningConfig) *service.WordService {
		ws := service.NewWordServiceWithMastering(wordRepo, trainingCardRepo, userCardRepo, userWordMasteringRepo, aiService, learning, log)
		pron := service.NewPronunciationService(cfg.TTS, learning, wordRepo, log)
		pron.SetCircuitBreaker(ttsCbService)
		ws.SetPronunciationService(pron)
		verbTraining := service.NewVerbTrainingService(verbFormsRepoForSync, learning, cfg.Training, log)
		ws.SetVerbFormCardsSync(cfg.Training, func(userID int64) error {
			u, err := userRepo.GetUserByID(userID)
			var scopes []string
			switch {
			case err != nil || u == nil || strings.TrimSpace(u.SettingsJSON) == "":
				scopes = models.DefaultSpanishVerbScopes()
			default:
				var settings models.UserSettings
				if err := json.Unmarshal([]byte(u.SettingsJSON), &settings); err != nil {
					scopes = models.DefaultSpanishVerbScopes()
				} else {
					scopes = service.ResolveVerbScopes(&settings, learning)
				}
			}
			if len(scopes) == 0 {
				scopes = models.DefaultSpanishVerbScopes()
			}
			return verbTraining.EnsureVerbFormUserCards(userID, scopes)
		})
		return ws
	}

	defaultCourseCode := repository.CourseCodeForLearning(cfg.Learning)
	// Register split NPC conversation prompts for the default course.
	loadSplitConversationPrompts(aiService, defaultCourseCode, cfg.Learning, log)
	loadPictureQuestPrompts(aiService, defaultCourseCode, cfg.Learning, log)
	loadSentenceCompositionPrompts(aiService, defaultCourseCode, cfg.Learning, log)
	wordServices := map[string]*service.WordService{defaultCourseCode: wordService}
	if courseCodes, cErr := courseRepo.ListActiveCourseCodes(context.Background()); cErr != nil {
		log.Warn("failed to list active courses for per-course word services, only the default course will be available", zap.Error(cErr))
	} else {
		for _, code := range courseCodes {
			if _, ok := wordServices[code]; ok {
				continue
			}
			lc := learningForCourse(cfg.Learning, code)
			if err := registerCoursePrompts(aiService, code, lc, log); err != nil {
				return nil, err
			}
			wordServices[code] = buildWordService(lc)
			log.Info("per-course word service configured",
				zap.String("course_code", code),
				zap.String("target_lang", lc.TargetLang),
			)
		}
	}

	// Create handler
	handler := NewHandler(bot, log, aiService, wordServices, defaultCourseCode, courseRepo, userRepo, trainingCardRepo, userCardRepo, cbService, cfg, conn)

	// Create training worker(s)
	var trainingWorker *service.TrainingWorker
	var trainingWorkers []*service.TrainingWorker
	if cfg.Training.WorkerEnabled {
		workerInterval, err := parseDuration(cfg.Training.WorkerInterval)
		if err != nil {
			log.Warn("invalid worker interval, using default 30s", zap.Error(err))
			workerInterval = 30 * time.Second
		}

		newWorker := func(learning config.LearningConfig) *service.TrainingWorker {
			return service.NewTrainingWorker(
				aiService,
				wordRepo,
				trainingCardRepo,
				userCardRepo,
				userRepo,
				pronunciationService,
				cbService,
				bot,
				cfg.Admin.TelegramID,
				cfg.Training.WorkerBatchSize,
				cfg.Training.LLMWorkers,
				workerInterval,
				cfg.AI.ModelHigh,
				learning,
				log,
			)
		}

		if cfg.Training.MultiCourse {
			// One worker per active course on the unified DB, each scoped to its own
			// course_code and learning config (so en_ru and es_ru cards are both processed
			// with the correct per-course prompt and validation).
			courseCodes, cErr := courseRepo.ListActiveCourseCodes(context.Background())
			if cErr != nil {
				log.Warn("multi-course worker: failed to list active courses, falling back to single worker", zap.Error(cErr))
			}
			for _, code := range courseCodes {
				learning := learningForCourse(cfg.Learning, code)
				if err := registerCoursePrompts(aiService, code, learning, log); err != nil {
					return nil, err
				}
				w := newWorker(learning)
				w.SetCourseCode(code)
				trainingWorkers = append(trainingWorkers, w)
				log.Info("multi-course training worker configured",
					zap.String("course_code", code),
					zap.String("target_lang", learning.TargetLang),
				)
			}
		}

		if len(trainingWorkers) == 0 {
			// Single-course (legacy) mode.
			trainingWorker = newWorker(cfg.Learning)
		}
	}

	// Create notification service
	notificationService := service.NewNotificationService(
		bot,
		userRepo,
		userCardRepo,
		nudgeRepo,
		sessionRepo,
		log,
	)
	notificationService.SetSiteURL(cfg.WebApp.PublicURL)
	if cfg.Training.MultiCourse || courseRepo.HasMultipleWordCourses(context.Background()) {
		notificationService.SetCourses(courseRepo, defaultCourseCode)
	} else {
		notificationService.SetCourses(nil, defaultCourseCode)
	}

	// Create daily sentence-composition worker after grammar repositories are wired below:
	// English sentence generation derives allowed tenses from grammar progress.
	var sentenceWorker *service.SentenceCompositionWorker

	// Create web repositories
	otpRepo := repository.NewWebOTPRepository(conn, log)

	// Create grammar repositories and service
	var grammarContentRepo *repository.GrammarContentRepository
	if cfg.Learning.ContentSource == "db" {
		grammarContentRepo = repository.NewGrammarContentRepositoryFromDB(conn, cfg.Learning.GrammarBundleID, log)
	} else {
		grammarContentRepo, err = repository.NewGrammarContentRepositoryForLearning(cfg.Learning, log)
		if err != nil {
			return nil, fmt.Errorf("grammar content repository: %w", err)
		}
	}
	grammarPublishRepo := repository.NewGrammarPublishRepository(conn, log)
	grammarAttemptRepo := repository.NewGrammarAttemptRepository(conn, log)
	var grammarTrainingPackRepo *repository.GrammarTrainingPackRepository
	if cfg.Learning.ContentSource == "db" {
		grammarTrainingPackRepo = repository.NewGrammarTrainingPackRepositoryFromDB(conn, cfg.Learning.GrammarBundleID, log)
	} else {
		grammarTrainingPackRepo, err = repository.NewGrammarTrainingPackRepositoryForLearning(cfg.Learning, log)
		if err != nil {
			return nil, fmt.Errorf("grammar training pack repository: %w", err)
		}
	}
	grammarSRSRepo := repository.NewGrammarSRSRepository(conn, log)
	grammarService := service.NewGrammarService(
		grammarContentRepo,
		grammarPublishRepo,
		grammarAttemptRepo,
		cfg.Learning,
		log,
	)
	grammarService.SetTrainingPackRepository(grammarTrainingPackRepo)
	grammarService.SetSRSRepository(grammarSRSRepo)

	// Build per-bundle grammar services so multi-course instances can serve
	// different grammar content based on the user's selected course.
	// Bundle list is discovered dynamically: from DB in "db" mode, from
	// the embedded FS in "bundle" mode — no hardcoded language list.
	grammarServicesByBundle := map[string]*service.GrammarService{
		cfg.Learning.GrammarBundleID: grammarService, // primary bundle from config
	}
	grammarContentByBundle := map[string]*repository.GrammarContentRepository{
		strings.ToLower(cfg.Learning.GrammarBundleID): grammarContentRepo,
	}
	allBundleIDs := availableGrammarBundleIDs(cfg.Learning.ContentSource, conn)
	for _, bundleID := range allBundleIDs {
		if bundleID == cfg.Learning.GrammarBundleID {
			continue // already added above
		}
		altLC := cfg.Learning
		altLC.GrammarBundleID = bundleID
		var altContentRepo *repository.GrammarContentRepository
		var altPackRepo *repository.GrammarTrainingPackRepository
		if cfg.Learning.ContentSource == "db" {
			altContentRepo = repository.NewGrammarContentRepositoryFromDB(conn, bundleID, log)
			altPackRepo = repository.NewGrammarTrainingPackRepositoryFromDB(conn, bundleID, log)
		} else {
			altContentRepo, err = repository.NewGrammarContentRepositoryForLearning(altLC, log)
			if err != nil {
				log.Warn("skipping grammar bundle (content repo init failed)", zap.String("bundle", bundleID), zap.Error(err))
				continue
			}
			altPackRepo, err = repository.NewGrammarTrainingPackRepositoryForLearning(altLC, log)
			if err != nil {
				log.Warn("skipping grammar bundle (training pack repo init failed)", zap.String("bundle", bundleID), zap.Error(err))
				continue
			}
		}
		altSvc := service.NewGrammarService(altContentRepo, grammarPublishRepo, grammarAttemptRepo, altLC, log)
		altSvc.SetTrainingPackRepository(altPackRepo)
		altSvc.SetSRSRepository(grammarSRSRepo)
		grammarServicesByBundle[bundleID] = altSvc
		grammarContentByBundle[strings.ToLower(bundleID)] = altContentRepo
	}

	// Create daily sentence-composition worker (Pro feature; off unless explicitly enabled).
	if cfg.SentenceComposition.Enabled {
		sentenceRepo := repository.NewSentenceCompositionRepository(conn, log)
		sentenceWorker = service.NewSentenceCompositionWorker(
			aiService,
			sentenceRepo,
			userRepo,
			courseRepo,
			cbService,
			cfg.SentenceComposition,
			cfg.Learning,
			grammarContentByBundle,
			grammarAttemptRepo,
			defaultCourseCode,
			log,
		)
	}

	// Create web router
	webRouter := web.NewRouter(
		log,
		cfg,
		conn,
		trainingService,
		srsService,
		optionsService,
		cbService,
	)
	webRouter.SetDependencies(userRepo, wordService, aiService, bot, cfg.Telegram.Token)
	// Only getUpdates comes from the authenticated Telegram API. Never trust
	// unsigned webhook requests to grant a browser session.
	if bot != nil && !cfg.Telegram.WebhookEnable && !cfg.Migration.Enabled {
		handler.browserLogins = service.NewBrowserLogins()
		webRouter.SetBrowserLogins(handler.browserLogins)
	}
	webRouter.SetCourseMapCache(courseMapCache)
	webRouter.SetOTPRepo(otpRepo)
	webRouter.SetGrammarService(grammarService)
	webRouter.SetGrammarServices(grammarServicesByBundle)
	webRouter.SetPronunciationService(pronunciationService)
	pronunciationServicesByBundle := buildPronunciationServicesByBundle(cfg, allBundleIDs, pronunciationService, wordRepo, ttsCbService, log)
	webRouter.SetPronunciationServices(pronunciationServicesByBundle)
	webRouter.SetTTSCircuitBreaker(ttsCbService)
	speakingEvaluator := service.NewSpeakingEvaluatorService(cfg, log)
	webRouter.SetSpeakingEvaluator(speakingEvaluator)
	webRouter.SetSentenceComposition(sentenceWorker)

	b := &Bot{
		api:                  bot,
		config:               cfg,
		logger:               log,
		handler:              handler,
		db:                   db,
		trainingWorker:       trainingWorker,
		trainingWorkers:      trainingWorkers,
		pronunciationService: pronunciationService,
		notificationService:  notificationService,
		sentenceWorker:       sentenceWorker,
		webRouter:            webRouter,
		shutdownCtxFn:        context.Background,
	}
	b.dbCloseFn = b.db.Close
	return b, nil
}

// Start starts the bot
func (b *Bot) Start(ctx context.Context) error {
	// Graceful shutdown
	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer cancel()

	// Start training worker(s)
	if len(b.trainingWorkers) > 0 {
		for _, w := range b.trainingWorkers {
			go w.Start(ctx)
		}
		b.logger.Info("training workers started", zap.Int("count", len(b.trainingWorkers)))
	} else if b.trainingWorker != nil {
		go b.trainingWorker.Start(ctx)
		b.logger.Info("training worker started")
	}

	// Start pronunciation prefetch/backfill worker.
	if b.pronunciationService != nil {
		go b.pronunciationService.Start(ctx)
		b.logger.Info("pronunciation service started")
	}

	// Start notification service
	if b.notificationService != nil && !b.config.Migration.Enabled {
		go b.notificationService.Start(ctx)
		b.logger.Info("notification service started")
	}

	// Start daily sentence-composition worker
	if b.sentenceWorker != nil {
		go b.sentenceWorker.Start(ctx)
		b.logger.Info("sentence composition worker started")
	}

	// Reading/speaking catalog: in bundle mode sync bundle → DB on startup; in DB-first mode
	// content must already be imported by cmd/import_learning_content.
	if b.webRouter != nil {
		if b.config.Learning.ContentSource != "db" {
			if err := b.webRouter.SyncReadingCatalogFromBundle(ctx); err != nil {
				b.logger.Warn("reading catalog sync failed", zap.Error(err))
			}
			if err := b.webRouter.SyncSpeakingCatalogFromBundle(ctx); err != nil {
				b.logger.Warn("speaking catalog sync failed", zap.Error(err))
			}
		}
		go b.webRouter.BootstrapReadingWordCards(ctx)
	}

	// Register bot commands (will be updated by webRouter.SetDependencies)
	b.registerCommands()

	// Webhook mode vs long polling
	if b.config.Telegram.WebhookEnable {
		return b.startWebhook(ctx)
	}

	return b.startLongPolling(ctx)
}

// registerCommands registers bot commands
func (b *Bot) registerCommands() {
	if b.api == nil {
		b.logger.Info("skipping bot commands registration (Telegram bot not initialized)")
		return
	}

	commands := []tgbotapi.BotCommand{
		{Command: "start", Description: "Начать работу с ботом"},
		{Command: "help", Description: "Помощь"},
		{Command: "language", Description: "Сменить язык курса"},
		{Command: "unsubscribe", Description: "Отписаться от уведомлений"},
		{Command: "notification", Description: "Настроить периодичность уведомлений"},
	}

	if _, err := b.api.Request(tgbotapi.NewSetMyCommands(commands...)); err != nil {
		b.logger.Warn("failed to set bot commands", zap.Error(err))
	} else {
		b.logger.Info("bot commands registered")
	}
}

// healthHandler handles the /health HTTP endpoint.
func (b *Bot) healthHandler(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte("OK")); err != nil {
		b.logger.Error("failed to write health response", zap.Error(err))
	}
}

// startWebhook starts the bot in webhook mode
func (b *Bot) startWebhook(ctx context.Context) error {
	if b.api == nil {
		b.logger.Warn("webhook mode requested but Telegram bot not initialized, starting web server only")
		return b.startWebServerOnly(ctx)
	}

	// Determine webhook URL
	var webhookURL string
	if b.config.Telegram.WebhookURL != "" {
		webhookURL = b.config.Telegram.WebhookURL
	} else if b.config.Telegram.WebhookDomain != "" {
		webhookURL = strings.TrimSuffix(b.config.Telegram.WebhookDomain, "/") + b.config.Telegram.WebhookPath
	} else {
		return fmt.Errorf("webhook enabled but neither webhook_url nor webhook_domain is configured")
	}

	b.logger.Info("setting webhook", zap.String("url", webhookURL))

	// Set webhook
	whCfg, _ := tgbotapi.NewWebhook(webhookURL)
	if _, err := b.api.Request(whCfg); err != nil {
		return fmt.Errorf("failed to set webhook: %w", err)
	}

	b.logger.Info("webhook set successfully")

	// Create main mux
	mux := http.NewServeMux()

	// Serve webhook
	mux.HandleFunc(b.config.Telegram.WebhookPath, func(w http.ResponseWriter, r *http.Request) {
		update, err := b.api.HandleUpdate(r)
		if err != nil {
			b.logger.Warn("webhook handle error", zap.Error(err))
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if update != nil {
			go b.handler.HandleUpdate(context.Background(), *update)
		}
		w.WriteHeader(http.StatusOK)
	})

	// Health endpoint
	mux.HandleFunc("/health", b.healthHandler)

	// Web app routes
	mux.Handle("/", b.webRouter)

	b.logger.Info("starting HTTP server for webhook", zap.String("address", b.config.Server.Address))
	go func() {
		if err := http.ListenAndServe(b.config.Server.Address, mux); err != nil {
			b.logger.Error("HTTP server error", zap.Error(err))
		}
	}()

	// Wait for shutdown signal
	<-ctx.Done()

	// Clean up webhook
	if b.api != nil {
		b.logger.Info("cleaning up webhook")
		if _, err := b.api.Request(tgbotapi.DeleteWebhookConfig{}); err != nil {
			b.logger.Warn("failed to delete webhook", zap.Error(err))
		} else {
			b.logger.Info("webhook deleted successfully")
		}
	}

	// Close database connection
	if b.db != nil {
		if err := b.dbCloseFn(); err != nil {
			b.logger.Warn("failed to close database", zap.Error(err))
		}
	}

	b.logger.Info("shutting down")
	return nil
}

// startLongPolling starts the bot in long polling mode
func (b *Bot) startLongPolling(ctx context.Context) error {
	if b.api == nil {
		b.logger.Warn("long polling mode requested but Telegram bot not initialized, starting web server only")
		return b.startWebServerOnly(ctx)
	}

	// Create main mux
	mux := http.NewServeMux()

	// Health endpoint
	mux.HandleFunc("/health", b.healthHandler)

	// Web app routes
	mux.Handle("/", b.webRouter)

	// Start HTTP server
	go func() {
		if err := http.ListenAndServe(b.config.Server.Address, mux); err != nil {
			b.logger.Error("HTTP server error", zap.Error(err))
		}
	}()

	// Long polling loop
	u := tgbotapi.NewUpdate(0)
	u.Timeout = b.config.Telegram.UpdatesTimeout
	updates := b.api.GetUpdatesChan(u)

	for {
		select {
		case <-ctx.Done():
			b.logger.Info("shutting down")
			// Close database connection
			if b.db != nil {
				if err := b.dbCloseFn(); err != nil {
					b.logger.Warn("failed to close database", zap.Error(err))
				}
			}
			return nil
		case update := <-updates:
			b.handler.HandleUpdate(ctx, update)
		}
	}
}

// startWebServerOnly starts only the web server without Telegram bot functionality
func (b *Bot) startWebServerOnly(ctx context.Context) error {
	// Create main mux
	mux := http.NewServeMux()

	// Health endpoint
	mux.HandleFunc("/health", b.healthHandler)

	// Web app routes
	mux.Handle("/", b.webRouter)

	b.logger.Info("starting HTTP server (without Telegram bot)", zap.String("address", b.config.Server.Address))

	// Start HTTP server
	server := &http.Server{
		Addr:    b.config.Server.Address,
		Handler: mux,
	}

	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			b.logger.Error("HTTP server error", zap.Error(err))
		}
	}()

	// Wait for shutdown signal
	<-ctx.Done()

	b.logger.Info("shutting down HTTP server")
	if err := server.Shutdown(b.shutdownCtxFn()); err != nil {
		b.logger.Warn("error shutting down HTTP server", zap.Error(err))
	}

	// Close database connection
	if b.db != nil {
		if err := b.dbCloseFn(); err != nil {
			b.logger.Warn("failed to close database", zap.Error(err))
		}
	}

	b.logger.Info("shutdown complete")
	return nil
}

// normalizeAPIEndpoint ensures endpoint string is a valid format expected by tgbotapi
func normalizeAPIEndpoint(base string) string {
	s := strings.TrimSpace(base)
	// Fix encoded placeholders
	s = strings.ReplaceAll(s, "%25s", "%s")
	// If it already has exactly two placeholders, keep as-is
	if strings.Count(s, "%s") == 2 {
		return s
	}
	// If the placeholder count is wrong or missing, rebuild using parsed URL
	if u, err := url.Parse(s); err == nil && u.Scheme != "" && u.Host != "" {
		path := strings.TrimSuffix(u.Path, "/")
		return u.Scheme + "://" + u.Host + path + "/bot%s/%s"
	}
	// Fallback: just append the correct suffix
	if strings.HasSuffix(s, "/") {
		return s + "bot%s/%s"
	}
	return s + "/bot%s/%s"
}

// parseDuration parses a duration string (e.g., "30s", "5m")
func parseDuration(s string) (time.Duration, error) {
	return time.ParseDuration(s)
}

// learningForCourse derives a per-course LearningConfig from a course code (e.g. "es_ru" ->
// target "es", native "ru", pair "ru-es"), preserving the deployment's base config for
// everything else. Used by multi-course training workers so each validates against its own
// target language.
func learningForCourse(base config.LearningConfig, courseCode string) config.LearningConfig {
	parts := strings.SplitN(courseCode, "_", 2)
	target := repository.GrammarBundleIDForCourse(courseCode) // "es_ru" -> "es"
	native := "ru"
	if len(parts) == 2 && parts[1] != "" {
		native = parts[1]
	}
	lc := base
	lc.TargetLang = target
	lc.NativeLang = native
	lc.Pair = native + "-" + target
	lc.AppCode = courseCode
	return lc
}

// registerCoursePrompts loads and registers the dictionary and training-card prompts for a
// course by convention (prompts/teacher-<pair>.txt and prompts/training-card-<pair>.txt),
// so the per-course worker generates against the correct language prompt instead of the
// default. The dictionary prompt is REQUIRED: without it word-card generation would silently
// fall back to the default (English) prompt and produce wrong-language cards (e.g. an English
// card under es_ru), so a missing dictionary prompt is a fatal misconfiguration. Other prompts
// are logged and skipped.
func registerCoursePrompts(aiService *ai.Service, courseCode string, lc config.LearningConfig, log *zap.Logger) error {
	dictFile := fmt.Sprintf("prompts/teacher-%s.txt", lc.Pair)
	p, err := ai.LoadRenderedPromptFile(dictFile, lc.NativeLang, lc.TargetLang, lc.Pair)
	if err != nil {
		return fmt.Errorf("load required dictionary prompt for course %q (%s): %w", courseCode, dictFile, err)
	}
	aiService.SetDictionaryPromptForCourse(courseCode, p)

	trainFile := fmt.Sprintf("prompts/training-card-%s.txt", lc.Pair)
	if p, err := ai.LoadRenderedPromptFile(trainFile, lc.NativeLang, lc.TargetLang, lc.Pair); err != nil {
		log.Warn("failed to load course training prompt, using default",
			zap.String("course_code", courseCode), zap.String("file", trainFile), zap.Error(err))
	} else {
		aiService.SetTrainingPromptForCourse(courseCode, p)
	}

	convFile := fmt.Sprintf("prompts/conversation-%s.txt", lc.Pair)
	if p, err := ai.LoadRenderedPromptFile(convFile, lc.NativeLang, lc.TargetLang, lc.Pair); err != nil {
		log.Warn("failed to load course legacy conversation prompt",
			zap.String("course_code", courseCode), zap.String("file", convFile), zap.Error(err))
	} else {
		aiService.SetConversationPromptForCourse(courseCode, p)
	}
	loadSplitConversationPrompts(aiService, courseCode, lc, log)
	loadPictureQuestPrompts(aiService, courseCode, lc, log)
	loadSentenceCompositionPrompts(aiService, courseCode, lc, log)
	return nil
}

// loadPictureQuestPrompts registers the picture-description quest prompts (task eval + Lumi reply)
// for a course. Corrections reuse the conversation correction prompt. Missing files are logged and
// skipped (the feature stays unavailable for that course until both prompts exist).
func loadPictureQuestPrompts(aiService *ai.Service, courseCode string, lc config.LearningConfig, log *zap.Logger) {
	questFile := fmt.Sprintf("prompts/picture-quest-%s.txt", lc.Pair)
	if p, err := ai.LoadRenderedPromptFile(questFile, lc.NativeLang, lc.TargetLang, lc.Pair); err != nil {
		log.Warn("failed to load picture quest prompt",
			zap.String("course_code", courseCode), zap.String("file", questFile), zap.Error(err))
	} else {
		aiService.SetPictureQuestPromptForCourse(courseCode, p)
	}

	lumiFile := fmt.Sprintf("prompts/picture-lumi-%s.txt", lc.Pair)
	if p, err := ai.LoadRenderedPromptFile(lumiFile, lc.NativeLang, lc.TargetLang, lc.Pair); err != nil {
		log.Warn("failed to load picture lumi prompt",
			zap.String("course_code", courseCode), zap.String("file", lumiFile), zap.Error(err))
	} else {
		aiService.SetPictureLumiPromptForCourse(courseCode, p)
	}
}

// loadSentenceCompositionPrompts registers the daily sentence-composition generation and
// grading prompts for a course. Missing files are logged and skipped (the feature simply
// stays unavailable for that course until both prompts exist).
func loadSentenceCompositionPrompts(aiService *ai.Service, courseCode string, lc config.LearningConfig, log *zap.Logger) {
	genFile := fmt.Sprintf("prompts/sentence-gen-%s.txt", lc.Pair)
	if p, err := ai.LoadRenderedPromptFile(genFile, lc.NativeLang, lc.TargetLang, lc.Pair); err != nil {
		log.Warn("failed to load sentence generation prompt",
			zap.String("course_code", courseCode), zap.String("file", genFile), zap.Error(err))
	} else {
		aiService.SetSentenceGenPromptForCourse(courseCode, p)
	}

	gradeFile := fmt.Sprintf("prompts/sentence-grade-%s.txt", lc.Pair)
	if p, err := ai.LoadRenderedPromptFile(gradeFile, lc.NativeLang, lc.TargetLang, lc.Pair); err != nil {
		log.Warn("failed to load sentence grading prompt",
			zap.String("course_code", courseCode), zap.String("file", gradeFile), zap.Error(err))
	} else {
		aiService.SetSentenceGradePromptForCourse(courseCode, p)
	}
}

// loadSplitConversationPrompts registers the three dedicated conversation prompts (quest eval,
// error correction, NPC reply) for a course. Missing files are logged and skipped.
func loadSplitConversationPrompts(aiService *ai.Service, courseCode string, lc config.LearningConfig, log *zap.Logger) {
	questFile := fmt.Sprintf("prompts/conversation-quest-%s.txt", lc.Pair)
	if p, err := ai.LoadRenderedPromptFile(questFile, lc.NativeLang, lc.TargetLang, lc.Pair); err != nil {
		log.Warn("failed to load course conversation quest prompt",
			zap.String("course_code", courseCode), zap.String("file", questFile), zap.Error(err))
	} else {
		aiService.SetConversationQuestPromptForCourse(courseCode, p)
	}

	corrFile := fmt.Sprintf("prompts/conversation-correction-%s.txt", lc.Pair)
	if p, err := ai.LoadRenderedPromptFile(corrFile, lc.NativeLang, lc.TargetLang, lc.Pair); err != nil {
		log.Warn("failed to load course conversation correction prompt",
			zap.String("course_code", courseCode), zap.String("file", corrFile), zap.Error(err))
	} else {
		aiService.SetConversationCorrectionPromptForCourse(courseCode, p)
	}

	npcFile := fmt.Sprintf("prompts/conversation-npc-%s.txt", lc.Pair)
	if p, err := ai.LoadRenderedPromptFile(npcFile, lc.NativeLang, lc.TargetLang, lc.Pair); err != nil {
		log.Warn("failed to load course conversation npc prompt",
			zap.String("course_code", courseCode), zap.String("file", npcFile), zap.Error(err))
	} else {
		aiService.SetConversationNPCPromptForCourse(courseCode, p)
	}
}

// availableGrammarBundleIDs returns the list of grammar bundle IDs to load at startup.
// In "db" mode: queries grammar_content_bundle_meta for rows already imported.
// In "bundle" mode: reads directory names from the embedded FS.
func availableGrammarBundleIDs(contentSource string, db *sql.DB) []string {
	if contentSource == "db" && db != nil {
		rows, err := db.Query(`SELECT DISTINCT bundle_id FROM grammar_content_bundle_meta ORDER BY bundle_id`)
		if err != nil {
			return nil
		}
		defer rows.Close()
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err == nil && id != "" {
				ids = append(ids, id)
			}
		}
		return ids
	}
	return grammarbundle.AvailableBundleIDs()
}

// buildPronunciationServicesByBundle builds per-bundle pronunciation services so
// multi-course instances request TTS audio in the language matching the user's
// selected course (e.g. "es" bundle → Spanish TTS) instead of always using the
// primary configured language.
func buildPronunciationServicesByBundle(
	cfg *config.Config,
	bundleIDs []string,
	primary *service.PronunciationService,
	wordRepo *repository.WordRepository,
	cbService *service.CircuitBreakerService,
	log *zap.Logger,
) map[string]*service.PronunciationService {
	services := map[string]*service.PronunciationService{
		cfg.Learning.GrammarBundleID: primary, // primary bundle from config
	}
	for _, bundleID := range bundleIDs {
		if bundleID == cfg.Learning.GrammarBundleID {
			continue // already added above
		}
		altLC := cfg.Learning
		altLC.GrammarBundleID = bundleID
		altLC.TargetLang = bundleID
		altSvc := service.NewPronunciationService(cfg.TTS, altLC, wordRepo, log)
		// Share the same breaker as the primary bundle: it tracks the underlying
		// provider/account, not the bundle's target language.
		altSvc.SetCircuitBreaker(cbService)
		services[bundleID] = altSvc
	}
	return services
}
