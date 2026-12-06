package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"tgbot-skeleton/internal/ai"
	"tgbot-skeleton/internal/config"
	"tgbot-skeleton/internal/models"
	"tgbot-skeleton/internal/repository"
	"tgbot-skeleton/internal/utils"
	"tgbot-skeleton/internal/wordlookup"

	"go.uber.org/zap"
)

// WordService handles word-related business logic
type WordService struct {
	wordRepo              *repository.WordRepository
	trainingCardRepo      *repository.TrainingCardRepository
	userCardRepo          *repository.UserCardRepository
	userWordMasteringRepo *repository.UserWordMasteringRepository
	pronunciationService  *PronunciationService
	aiService             *ai.Service
	learning              config.LearningConfig
	courseCode            string
	spanishGenderLexicon  map[string]models.SpanishGenderLexiconEntry
	logger                *zap.Logger
	// verbTrainingCfg + verbFormSync: optional; wired in cmd/bot so Spanish verb-form DB rows
	// are created right after user_cards (dashboard chat, bot lookup), same as vocab/set routes.
	verbTrainingCfg config.TrainingConfig
	verbFormSync    func(userID int64) error
}

// NewWordService creates a new word service
func NewWordService(
	wordRepo *repository.WordRepository,
	trainingCardRepo *repository.TrainingCardRepository,
	userCardRepo *repository.UserCardRepository,
	aiService *ai.Service,
	learning config.LearningConfig,
	logger *zap.Logger,
) *WordService {
	return NewWordServiceWithMastering(wordRepo, trainingCardRepo, userCardRepo, nil, aiService, learning, logger)
}

// NewWordServiceWithMastering creates a word service with optional UserWordMasteringRepository for storing mastering score on card creation.
func NewWordServiceWithMastering(
	wordRepo *repository.WordRepository,
	trainingCardRepo *repository.TrainingCardRepository,
	userCardRepo *repository.UserCardRepository,
	userWordMasteringRepo *repository.UserWordMasteringRepository,
	aiService *ai.Service,
	learning config.LearningConfig,
	logger *zap.Logger,
) *WordService {
	var spanishLex map[string]models.SpanishGenderLexiconEntry
	if strings.EqualFold(learning.TargetLang, "es") {
		lex, lexPath, err := models.LoadSpanishGenderLexiconDefault()
		if err != nil {
			if logger != nil {
				logger.Warn("spanish gender lexicon unavailable; fallback to LLM only", zap.Error(err))
			}
		} else {
			spanishLex = lex
			if logger != nil {
				logger.Info("spanish gender lexicon loaded", zap.String("path", lexPath), zap.Int("entries", len(lex)))
			}
		}
	}
	return &WordService{
		wordRepo:              wordRepo,
		trainingCardRepo:      trainingCardRepo,
		userCardRepo:          userCardRepo,
		userWordMasteringRepo: userWordMasteringRepo,
		aiService:             aiService,
		learning:              learning,
		courseCode:            repository.CourseCodeForLearning(learning),
		spanishGenderLexicon:  spanishLex,
		logger:                logger,
	}
}

// SetPronunciationService connects background pronunciation prefetch to word creation/lookups.
func (s *WordService) SetPronunciationService(pronunciationService *PronunciationService) {
	s.pronunciationService = pronunciationService
}

// SetVerbFormCardsSync wires Spanish verb-form materialization after user_cards are ensured.
// training must be the app TrainingConfig (for SPANISH_VERB_FORMS_ENABLED); hook typically calls VerbTrainingService.EnsureVerbFormUserCards.
func (s *WordService) SetVerbFormCardsSync(training config.TrainingConfig, hook func(userID int64) error) {
	s.verbTrainingCfg = training
	s.verbFormSync = hook
}

func (s *WordService) tryVerbFormCardsSync(userID int64) {
	if s.verbFormSync == nil {
		return
	}
	if !strings.EqualFold(s.learning.TargetLang, "es") || !s.verbTrainingCfg.SpanishVerbFormsEnabled {
		return
	}
	if err := s.verbFormSync(userID); err != nil {
		s.logger.Warn("verb form user cards sync after word user_cards",
			zap.Int64("user_id", userID),
			zap.Error(err),
		)
	}
}

func (s *WordService) typoOrInvalidWordMessage() string {
	if s.learning.TargetLang == "en" {
		return "💡 Это слово, скорее всего, опечатка или несуществующее английское слово."
	}
	return "💡 Это слово, скорее всего, опечатка или несуществующее слово."
}

// IsSingleWord checks if the input is a single word
func (s *WordService) IsSingleWord(text string) bool {
	trimmed := strings.TrimSpace(text)
	// Remove common punctuation
	trimmed = strings.Trim(trimmed, ".,!?;:()[]{}'\"")
	trimmed = strings.TrimSpace(trimmed)

	// Check if it's a single word (no spaces)
	parts := strings.Fields(trimmed)
	if len(parts) != 1 || len(trimmed) == 0 {
		return false
	}

	// Single-word dictionary lookup is only for target-language tokens in Latin script.
	// Cyrillic words should go through normal translation/correction routing.
	hasLatin := false
	for _, r := range trimmed {
		if unicode.IsDigit(r) {
			return false
		}
		if unicode.Is(unicode.Cyrillic, r) {
			return false
		}
		if unicode.Is(unicode.Latin, r) {
			hasLatin = true
		}
	}
	return hasLatin
}

func buildForcedSingleWordLookupPrompt(word string) string {
	return fmt.Sprintf(`SINGLE-WORD LOOKUP ONLY.
Return ONLY valid JSON object (no markdown, no explanations, no prose).
Use this exact schema and fill all required fields for a valid existing word:
{
  "error": false,
  "hint": "",
  "input_word": "%s",
  "lemma": "",
  "pos": "",
  "noun_gender": "",
  "opposite_gender_word": "",
  "transcription": "",
  "definition_native": "",
  "examples": [
    { "example_target": "", "gloss_native": "" },
    { "example_target": "", "gloss_native": "" }
  ]
}
If the token is clearly nonsense, return:
{"error": true, "hint": "..." , "input_word":"%s", "lemma":"", "pos":"", "noun_gender":"", "opposite_gender_word":"", "transcription":"", "definition_native":"", "examples":[]}
Word: %s`, word, word, word)
}

func buildForcedNativeLanguagePrompt(word, nativeLang, targetLang, pair string) string {
	return fmt.Sprintf(`SINGLE-WORD LOOKUP ONLY for pair %s (%s -> %s).
Return ONLY valid JSON object (no markdown, no prose).
Critical language constraint:
- definition_native MUST be in %s.
- every gloss_native in examples MUST be in %s.
- example_target MUST stay in %s.
Word: %s`, pair, nativeLang, targetLang, nativeLang, nativeLang, targetLang, word)
}

func (s *WordService) nativeLanguageRequiresCyrillic() bool {
	// Keep strict native-language guard for Spanish deployment where drift was observed.
	// Do not enforce globally for all pairs to preserve legacy EN tests/data behavior.
	return strings.EqualFold(s.learning.NativeLang, "ru") && strings.EqualFold(s.learning.TargetLang, "es")
}

func hasCyrillicText(text string) bool {
	return ContainsCyrillic(strings.TrimSpace(text))
}

func normalizeNounGender(pos, nounGenderRaw string) *string {
	if !models.IsNounPOS(pos) {
		return nil
	}
	if g := models.NormalizeNounGenderValue(nounGenderRaw); g != "" {
		return &g
	}
	if inferred := models.InferNounGenderFromPOSText(pos); inferred != "" {
		return &inferred
	}
	return nil
}

func canonicalPOSValue(raw string) string {
	c := models.CanonicalWordPOS(raw)
	if c != "" {
		return c
	}
	return strings.ToLower(strings.TrimSpace(raw))
}

func (s *WordService) applySpanishGenderLexicon(lemma string, wi *models.WordInfoResponse) {
	if wi == nil || len(s.spanishGenderLexicon) == 0 {
		return
	}
	key := strings.ToLower(strings.TrimSpace(lemma))
	if key == "" {
		return
	}
	entry, ok := s.spanishGenderLexicon[key]
	if !ok {
		return
	}
	if wi.POS == "" || models.IsNounPOS(wi.POS) {
		wi.POS = "noun"
		wi.NounGender = entry.Gender
		wi.OppositeGenderWord = entry.OppositeGenderWord
	}
}

func (s *WordService) normalizeOppositeGenderWord(pos, raw, lemma, targetLang string) *string {
	if strings.ToLower(strings.TrimSpace(targetLang)) != "es" {
		return nil
	}
	if !models.IsNounPOS(pos) {
		return nil
	}
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return nil
	}
	lemmaNorm := strings.ToLower(strings.TrimSpace(lemma))
	if lemmaNorm != "" && v == lemmaNorm {
		return nil
	}
	if !models.IsLikelySimpleSpanishGenderPair(lemmaNorm, v) {
		if entry, ok := s.spanishGenderLexicon[lemmaNorm]; !ok || entry.OppositeGenderWord != v {
			return nil
		}
	}
	return &v
}

func nativeFieldsLookValidForConfig(definitionNative string, examples []models.WordInfoExample, requireCyrillic bool) bool {
	if !requireCyrillic {
		return true
	}
	if !hasCyrillicText(definitionNative) {
		return false
	}
	for _, ex := range examples {
		gloss := strings.TrimSpace(ex.GlossNative)
		if gloss == "" {
			gloss = strings.TrimSpace(ex.GlossRU)
		}
		if gloss != "" && !hasCyrillicText(gloss) {
			return false
		}
	}
	return true
}

func (s *WordService) wordCardNativeFieldsLookValid(card *models.WordCard) bool {
	if card == nil {
		return false
	}
	definition := ""
	if card.DefinitionNative != nil {
		definition = strings.TrimSpace(*card.DefinitionNative)
	}
	if definition == "" && card.DefinitionRU != nil {
		definition = strings.TrimSpace(*card.DefinitionRU)
	}
	var examples []models.WordInfoExample
	if card.ExamplesJSON != nil && strings.TrimSpace(*card.ExamplesJSON) != "" {
		_ = json.Unmarshal([]byte(*card.ExamplesJSON), &examples)
	}
	return nativeFieldsLookValidForConfig(definition, examples, s.nativeLanguageRequiresCyrillic())
}

// NormalizeWord normalizes a word for storage/lookup
func (s *WordService) NormalizeWord(word string) string {
	return strings.TrimSpace(strings.ToLower(word))
}

// courseTargetLang extracts the target language from a course code ("es_ru" -> "es").
func courseTargetLang(courseCode string) string {
	parts := strings.SplitN(strings.TrimSpace(strings.ToLower(courseCode)), "_", 2)
	if len(parts) > 0 {
		return parts[0]
	}
	return ""
}

// GetWordDefinition gets word definition from DB or AI for the instance's default course.
func (s *WordService) GetWordDefinition(ctx context.Context, userID int64, word string) (string, error) {
	return s.getWordDefinitionForCourse(ctx, userID, word, s.courseCode, s.learning.TargetLang)
}

// GetWordDefinitionForCourse is the multi-course entry point: it resolves and stores the
// word card under the given course (e.g. es_ru) instead of the instance default, so reading
// look-ups on a unified DB return/create cards in the learner's selected course.
func (s *WordService) GetWordDefinitionForCourse(ctx context.Context, userID int64, word, courseCode string) (string, error) {
	if strings.TrimSpace(courseCode) == "" {
		return s.GetWordDefinition(ctx, userID, word)
	}
	targetLang := courseTargetLang(courseCode)
	if targetLang == "" {
		targetLang = s.learning.TargetLang
	}
	return s.getWordDefinitionForCourse(ctx, userID, word, courseCode, targetLang)
}

// ResolveNativeWordToTargetLemma maps a native-language lookup token to the target-language
// dictionary lemma (e.g. RU "любить" -> ES "amar") via the course LLM prompt.
func (s *WordService) ResolveNativeWordToTargetLemma(ctx context.Context, nativeWord, courseCode string) (string, error) {
	nativeWord = strings.TrimSpace(nativeWord)
	if nativeWord == "" {
		return "", fmt.Errorf("native word is empty")
	}
	if !ContainsCyrillic(nativeWord) {
		return nativeWord, nil
	}
	if s.aiService == nil {
		return "", fmt.Errorf("AI service not available")
	}
	targetLang := courseTargetLang(courseCode)
	if targetLang == "" {
		targetLang = s.learning.TargetLang
	}
	prompt := buildNativeToTargetLookupPrompt(nativeWord, s.learning.NativeLang, targetLang)
	response, err := s.aiService.GenerateResponseForCourse(ctx, prompt, courseCode)
	if err != nil {
		return "", fmt.Errorf("failed to resolve native word: %w", err)
	}
	var wordInfo models.WordInfoResponse
	if err := json.Unmarshal([]byte(strings.TrimSpace(response)), &wordInfo); err != nil {
		return "", fmt.Errorf("failed to parse native word resolve response: %w", err)
	}
	models.SyncWordInfoResponseNeutralAliases(&wordInfo)
	lemma := strings.TrimSpace(strings.ToLower(wordInfo.Lemma))
	if lemma == "" || ContainsCyrillic(lemma) {
		return "", fmt.Errorf("native word resolve returned no target lemma")
	}
	return lemma, nil
}

func buildNativeToTargetLookupPrompt(word, nativeLang, targetLang string) string {
	return fmt.Sprintf(`NATIVE-WORD LOOKUP ONLY.
The learner entered a %s word and needs the canonical %s dictionary lemma.
Return ONLY valid JSON (no markdown, no prose) using this schema:
{
  "error": false,
  "hint": "",
  "input_word": "%s",
  "lemma": "",
  "pos": "",
  "noun_gender": "",
  "opposite_gender_word": "",
  "transcription": "",
  "definition_native": "",
  "examples": []
}
Rules:
- lemma MUST be the canonical dictionary form in %s (verb infinitive, singular noun, etc.).
- definition_native may briefly gloss the %s input in %s.
Word: %s`, nativeLang, targetLang, word, targetLang, nativeLang, nativeLang, word)
}

func (s *WordService) lookupWordCardByVerbSurface(normalizedForm, courseCode string) *models.WordCard {
	if s == nil || s.wordRepo == nil || s.wordRepo.DB() == nil {
		return nil
	}
	normalizedForm = strings.TrimSpace(strings.ToLower(normalizedForm))
	if normalizedForm == "" {
		return nil
	}
	courseCode = strings.TrimSpace(strings.ToLower(courseCode))
	var wordCardID int64
	var err error
	if courseCode != "" {
		err = s.wordRepo.DB().QueryRow(`
SELECT wc.id
FROM verb_forms_dict d
JOIN verb_lemmas vl ON vl.id = d.verb_lemma_id
JOIN word_verb_lemmas wvl ON wvl.verb_lemma_id = vl.id
JOIN word_cards wc ON wc.id = wvl.word_card_id
WHERE LOWER(d.surface_form) = LOWER(?) AND LOWER(wc.course_code) = ?
LIMIT 1`, normalizedForm, courseCode).Scan(&wordCardID)
	} else {
		err = s.wordRepo.DB().QueryRow(`
SELECT wc.id
FROM verb_forms_dict d
JOIN verb_lemmas vl ON vl.id = d.verb_lemma_id
JOIN word_verb_lemmas wvl ON wvl.verb_lemma_id = vl.id
JOIN word_cards wc ON wc.id = wvl.word_card_id
WHERE LOWER(d.surface_form) = LOWER(?)
LIMIT 1`, normalizedForm).Scan(&wordCardID)
	}
	if err != nil {
		return nil
	}
	card, cardErr := s.wordRepo.GetWordCardByID(wordCardID)
	if cardErr != nil {
		s.logger.Warn("failed to get word card by verb surface", zap.Error(cardErr))
		return nil
	}
	return card
}

// getWordDefinitionForCourse resolves a word form -> lemma -> markdown, scoped to courseCode
// and targetLang (the language-specific bits like verb display and gender lexicon).
func (s *WordService) getWordDefinitionForCourse(ctx context.Context, userID int64, word, courseCode, targetLang string) (string, error) {
	normalizedWord := s.NormalizeWord(word)
	inputWord := word // Keep original for history

	local := wordlookup.Resolve(targetLang, word, "", "", "")
	if local.Lemma != "" {
		word = local.Lemma
		normalizedWord = word
	}
	var wordCard *models.WordCard

	// Step 0: Cyrillic input — exact native translation on an existing training card wins over
	// inflected/verb-form resolution (e.g. RU "между" → ES "entre", not entrar conjugation).
	if nativeToken := NativeLookupHintWord(word); nativeToken != "" && s.trainingCardRepo != nil {
		if _, cardID, found, lookupErr := s.trainingCardRepo.LookupWordCardByExactNativeTranslation(nativeToken, courseCode); lookupErr != nil {
			s.logger.Warn("failed to lookup word card by native translation", zap.Error(lookupErr))
		} else if found {
			var lookupErr error
			wordCard, lookupErr = s.wordRepo.GetWordCardByID(cardID)
			if lookupErr != nil {
				s.logger.Warn("failed to get word card by native translation", zap.Error(lookupErr))
				wordCard = nil
			} else if wordCard != nil {
				s.logger.Info("word found by native translation",
					zap.String("input", inputWord),
					zap.String("lemma", wordCard.Word),
					zap.Int64("word_card_id", cardID),
				)
			}
		}
	}

	// Step 1: Resolve inflected forms through course-scoped word_forms before a direct lemma hit.
	if wordCard == nil && local.Lemma == "" {
		wordForm, err := s.wordRepo.GetWordFormMappingForCourse(normalizedWord, courseCode)
		if err != nil {
			s.logger.Warn("failed to get word form mapping", zap.Error(err))
		}
		if wordForm != nil {
			wordCard, err = s.wordRepo.GetWordCardByID(wordForm.WordCardID)
			if err != nil {
				s.logger.Warn("failed to get word card by ID", zap.Error(err))
			}
		}
	}

	// Step 2: Direct lemma in the selected course (before verb conjugation surfaces so homographs
	// like ES "entre" preposition are not swallowed by entrar's present subjunctive form).
	if wordCard == nil {
		var err error
		wordCard, err = s.wordRepo.GetWordCardByLemmaForCourse(normalizedWord, courseCode)
		if err != nil {
			s.logger.Warn("failed to get word card by lemma", zap.Error(err))
		}
	}

	// Step 3: Spanish verb dictionary surface forms linked to an existing word card.
	if wordCard == nil && local.Lemma == "" {
		wordCard = s.lookupWordCardByVerbSurface(normalizedWord, courseCode)
	}

	// Step 3: If found in DB, render markdown and return
	if wordCard != nil {
		s.tryLinkVerbLemmaForLang(wordCard, targetLang)
		if !s.wordCardNativeFieldsLookValid(wordCard) {
			s.logger.Warn("word card from database has invalid native-language fields, forcing refresh from AI",
				zap.String("word", wordCard.Word),
				zap.Int64("word_card_id", wordCard.ID),
				zap.String("native_lang", s.learning.NativeLang),
			)
			wordCard = nil
		}
	}
	if wordCard != nil {
		s.logger.Info("word found in database",
			zap.String("input", inputWord),
			zap.String("lemma", wordCard.Word),
		)

		// Record request history
		wordCardID := wordCard.ID
		if err := s.wordRepo.AddWordRequestHistoryWithCard(userID, inputWord, &wordCardID, nil); err != nil {
			s.logger.Warn("failed to add word request history", zap.Error(err))
		}

		// Create user_cards for existing training_cards if they exist
		// This ensures that when a user requests a word that already has training cards,
		// they get linked to the user for training
		if s.trainingCardRepo != nil && s.userCardRepo != nil {
			if err := s.ensureUserCardsForWord(userID, wordCardID); err != nil {
				s.logger.Warn("failed to ensure user cards for word",
					zap.Int64("user_id", userID),
					zap.Int64("word_card_id", wordCardID),
					zap.Error(err),
				)
				// Don't fail the request if user cards creation fails
			}
		}
		s.tryVerbFormCardsSync(userID)

		// Render markdown from structured data
		if s.pronunciationService != nil {
			// Pronunciation is canonical per word (lemma), not per training-card display form.
			s.pronunciationService.ScheduleWord(wordCard.Word)
		}
		return s.renderLookupCard(local, inputWord, wordCard, targetLang), nil
	}

	if local.Form != nil {
		return strings.TrimSpace(local.Form.Markdown(local.Lemma)), nil
	}

	// Step 4: Word not found, request from AI (expecting JSON)
	s.logger.Info("word not found in database, requesting from AI",
		zap.String("word", normalizedWord),
	)

	if s.aiService == nil {
		return "", fmt.Errorf("AI service not available")
	}

	response, err := s.aiService.GenerateResponseForCourse(ctx, word, courseCode)
	if err != nil {
		return "", fmt.Errorf("failed to get AI response: %w", err)
	}

	// Cyrillic input: don't save to DB, just return LLM response to chat
	if ContainsCyrillic(normalizedWord) {
		s.logger.Info("word contains Cyrillic, returning AI response without saving",
			zap.String("word", normalizedWord),
			zap.Int64("user_id", userID),
		)
		return response, nil
	}

	// Parse JSON response
	var wordInfo models.WordInfoResponse
	if err := json.Unmarshal([]byte(response), &wordInfo); err != nil {
		// LLM can occasionally return correction text for single-word lookup.
		// Retry once with a strict JSON-only lookup instruction.
		forcedPrompt := buildForcedSingleWordLookupPrompt(word)
		forcedResponse, forcedErr := s.aiService.GenerateResponseForCourse(ctx, forcedPrompt, courseCode)
		if forcedErr == nil {
			if retryErr := json.Unmarshal([]byte(forcedResponse), &wordInfo); retryErr == nil {
				response = forcedResponse
			} else {
				// Not JSON after retry, keep legacy fallback below.
				s.logger.Warn("forced single-word lookup response is not JSON",
					zap.Error(retryErr),
				)
			}
		} else {
			s.logger.Warn("forced single-word lookup retry failed",
				zap.Error(forcedErr),
			)
		}
	}
	if err := json.Unmarshal([]byte(response), &wordInfo); err != nil {
		// Not JSON, might be old format - try to save as-is for backward compatibility
		s.logger.Warn("failed to parse AI response as JSON, saving as legacy format",
			zap.Error(err),
			zap.String("response", response[:min(100, len(response))]),
		)
		if err := s.wordRepo.SaveWordCard(normalizedWord, response, courseCode); err != nil {
			s.logger.Warn("failed to save word card", zap.Error(err))
		} else {
			if err := s.wordRepo.AddWordRequestHistory(userID, normalizedWord); err != nil {
				s.logger.Warn("failed to add word request history", zap.Error(err))
			}
		}
		return response, nil
	}

	models.SyncWordInfoResponseNeutralAliases(&wordInfo)

	requireNativeCyrillic := s.nativeLanguageRequiresCyrillic()
	if !nativeFieldsLookValidForConfig(wordInfo.DefinitionNative, wordInfo.Examples, requireNativeCyrillic) {
		forcedPrompt := buildForcedNativeLanguagePrompt(word, s.learning.NativeLang, targetLang, s.learning.Pair)
		forcedResponse, forcedErr := s.aiService.GenerateResponseForCourse(ctx, forcedPrompt, courseCode)
		if forcedErr == nil {
			var forcedInfo models.WordInfoResponse
			if err := json.Unmarshal([]byte(forcedResponse), &forcedInfo); err == nil {
				models.SyncWordInfoResponseNeutralAliases(&forcedInfo)
				if nativeFieldsLookValidForConfig(forcedInfo.DefinitionNative, forcedInfo.Examples, requireNativeCyrillic) {
					wordInfo = forcedInfo
				}
			}
		}
	}
	if !nativeFieldsLookValidForConfig(wordInfo.DefinitionNative, wordInfo.Examples, requireNativeCyrillic) {
		s.logger.Warn("LLM response rejected: native fields are not in expected language",
			zap.String("word", normalizedWord),
			zap.String("native_lang", s.learning.NativeLang),
			zap.String("target_lang", s.learning.TargetLang),
		)
		return "⚠️ Не удалось получить карточку со значением на русском. Попробуйте ещё раз.", nil
	}

	// Check for error from LLM
	// If definition_ru is present, ignore error field - we have valid data
	hasDefinitionRU := strings.TrimSpace(wordInfo.DefinitionRU) != ""

	// Priority 1: If error is true (bool or string "true"), check hint first
	// BUT skip if we have definition_ru (valid data)
	if !hasDefinitionRU && wordInfo.Error.IsTrue() {
		hint := strings.TrimSpace(wordInfo.Hint)
		if hint != "" {
			// If hint is present, return only hint
			message := fmt.Sprintf("💡 %s", hint)
			return message, nil
		} else {
			// If hint is empty, return default error message
			return s.typoOrInvalidWordMessage(), nil
		}
	}

	// Priority 3: Legacy handling for string error messages
	// LLM sometimes puts non-error strings in error field (like "load", "master", "none", "valid English word")
	// Skip this check if we have definition_ru (valid data)
	if !hasDefinitionRU {
		errorMsg := strings.TrimSpace(wordInfo.Error.Message)
		hasValidData := wordInfo.Lemma != "" && wordInfo.POS != ""

		// List of known non-error strings that LLM sometimes puts in error field
		nonErrorStrings := []string{
			"null", "none", "false", "no",
			"load", "master", "slave", "tor", "corm",
			"valid english word", "valid English word",
		}

		isNonErrorString := false
		errorMsgLower := strings.ToLower(errorMsg)
		for _, nonError := range nonErrorStrings {
			if errorMsgLower == strings.ToLower(nonError) {
				isNonErrorString = true
				break
			}
		}

		// Treat as error if: error field is not empty AND it's not a known non-error string AND we don't have valid data
		if errorMsg != "" && !isNonErrorString && !hasValidData {
			// Check hint first
			hint := strings.TrimSpace(wordInfo.Hint)
			if hint != "" {
				// If hint is present, return only hint
				message := fmt.Sprintf("💡 %s", hint)
				return message, nil
			} else {
				// If hint is empty, return default error message
				return s.typoOrInvalidWordMessage(), nil
			}
		}
	}

	// Step 5: Check if we have valid data (definition_ru is required for valid word card)
	// If no valid data, don't save to database
	// hasDefinitionRU already declared above, just check it again
	if !hasDefinitionRU {
		s.logger.Info("LLM did not return valid word card (no definition_ru), not saving to database",
			zap.String("word", normalizedWord),
			zap.Int64("user_id", userID),
		)
		// Return hint if available, otherwise default message
		hint := strings.TrimSpace(wordInfo.Hint)
		if hint != "" {
			return fmt.Sprintf("💡 %s", hint), nil
		}
		return s.typoOrInvalidWordMessage(), nil
	}

	// Step 6: Save structured data to word_cards (lemma)
	lemma := strings.ToLower(wordInfo.Lemma)
	if lemma == "" {
		lemma = normalizedWord
	}
	if strings.Contains(lemma, ",") {
		s.logger.Warn("lemma contains comma-separated values, using normalized input word",
			zap.String("lemma", lemma),
			zap.String("input", normalizedWord),
		)
		lemma = normalizedWord
	}

	displayEN := lemma
	wordInfo.POS = canonicalPOSValue(wordInfo.POS)
	s.applySpanishGenderLexicon(lemma, &wordInfo)
	if models.IsVerbPOS(wordInfo.POS) && wordInfo.VerbForms != nil && wordInfo.VerbForms.V1 != "" {
		if strings.EqualFold(targetLang, "en") {
			displayEN = "to " + wordInfo.VerbForms.V1
		} else {
			// Spanish and other targets: infinitive without English "to " prefix
			displayEN = wordInfo.VerbForms.V1
		}
	}

	wordCard = &models.WordCard{
		Word:               lemma,
		Definition:         "", // Legacy field, keep empty
		POS:                &wordInfo.POS,
		NounGender:         normalizeNounGender(wordInfo.POS, wordInfo.NounGender),
		OppositeGenderWord: s.normalizeOppositeGenderWord(wordInfo.POS, wordInfo.OppositeGenderWord, lemma, targetLang),
		Transcription:      &wordInfo.Transcription,
		DefinitionRU:       &wordInfo.DefinitionRU,
		DisplayEN:          &displayEN,
		CourseCode:         courseCode,
	}

	// Serialize examples
	if len(wordInfo.Examples) > 0 {
		examplesJSON, _ := json.Marshal(wordInfo.Examples)
		examplesStr := string(examplesJSON)
		wordCard.ExamplesJSON = &examplesStr
	}

	// Serialize verb forms
	if wordInfo.VerbForms != nil {
		verbFormsJSON, _ := json.Marshal(wordInfo.VerbForms)
		verbFormsStr := string(verbFormsJSON)
		wordCard.VerbFormsJSON = &verbFormsStr
	}

	wordCardID, err := s.wordRepo.UpsertWordCardLemma(wordCard)
	if err != nil {
		s.logger.Warn("failed to save word card lemma", zap.Error(err))
		return "", fmt.Errorf("failed to save word card: %w", err)
	}

	// Step 7: Create word form mappings
	// Map input word to lemma
	if normalizedWord != lemma && wordlookup.AllowAlias(targetLang, normalizedWord, lemma) {
		if err := s.wordRepo.UpsertWordFormMapping(normalizedWord, wordCardID); err != nil {
			s.logger.Warn("failed to create word form mapping", zap.Error(err))
		}
	}

	// Map lemma to itself
	if err := s.wordRepo.UpsertWordFormMapping(lemma, wordCardID); err != nil {
		s.logger.Warn("failed to create lemma mapping", zap.Error(err))
	}

	// Map verb forms if present
	if wordInfo.VerbForms != nil {
		forms := []string{wordInfo.VerbForms.V1, wordInfo.VerbForms.V2, wordInfo.VerbForms.V3}
		if wordInfo.VerbForms.Gerund != "" {
			forms = append(forms, wordInfo.VerbForms.Gerund)
		}
		if wordInfo.VerbForms.ThirdPerson != "" {
			forms = append(forms, wordInfo.VerbForms.ThirdPerson)
		}
		for _, form := range forms {
			if form != "" && strings.ToLower(form) != lemma && wordlookup.AllowAlias(targetLang, form, lemma) {
				if err := s.wordRepo.UpsertWordFormMapping(strings.ToLower(form), wordCardID); err != nil {
					s.logger.Warn("failed to create verb form mapping", zap.String("form", form), zap.Error(err))
				}
			}
		}
	}

	// Step 8: Record request history
	s.tryLinkVerbLemmaForLang(wordCard, targetLang)
	if err := s.wordRepo.AddWordRequestHistoryWithCard(userID, inputWord, &wordCardID, nil); err != nil {
		s.logger.Warn("failed to add word request history", zap.Error(err))
	}

	// Step 9: Render and return markdown
	if s.pronunciationService != nil {
		// Pronunciation is canonical per word (lemma), not per training-card display form.
		s.pronunciationService.ScheduleWord(lemma)
	}
	return s.renderLookupCard(local, inputWord, wordCard, targetLang), nil
}

func (s *WordService) renderLookupCard(local wordlookup.Match, input string, card *models.WordCard, lang string) string {
	form := local.Form
	if form == nil && !ContainsCyrillic(input) {
		form = wordlookup.DescribeAlias(lang, input, card.Word, card.POS, card.VerbFormsJSON)
	}
	return form.Markdown(card.Word) + s.renderWordCardMarkdown(card, lang)
}

func (s *WordService) tryLinkVerbLemmaForLang(card *models.WordCard, targetLang string) {
	if card == nil || !strings.EqualFold(targetLang, "es") {
		return
	}
	lemma := strings.TrimSpace(strings.ToLower(card.Word))
	if lemma == "" {
		return
	}
	verbRepo := repository.NewVerbFormsRepository(s.wordRepo.DB(), s.logger)
	_, err := verbRepo.LinkWordCardByLemma(card.ID, lemma, targetLang, "word_service")
	if err != nil {
		s.logger.Warn("failed to link verb lemma for word card",
			zap.Int64("word_card_id", card.ID),
			zap.String("lemma", card.Word),
			zap.Error(err))
	}
}

// renderWordCardMarkdown renders markdown from structured WordCard data.
// targetLang is the learner's course target language (e.g. "es"); when empty, falls back to the service default.
func (s *WordService) renderWordCardMarkdown(card *models.WordCard, targetLang string) string {
	if strings.TrimSpace(targetLang) == "" {
		targetLang = s.learning.TargetLang
	}
	var examples []models.WordInfoExample
	var verbForms *models.WordInfoVerbForms

	// Parse examples
	if card.ExamplesJSON != nil && *card.ExamplesJSON != "" {
		if err := json.Unmarshal([]byte(*card.ExamplesJSON), &examples); err != nil {
			s.logger.Warn("failed to parse examples JSON", zap.Error(err))
		}
	}

	// Parse verb forms
	if card.VerbFormsJSON != nil && *card.VerbFormsJSON != "" {
		var vf models.WordInfoVerbForms
		if err := json.Unmarshal([]byte(*card.VerbFormsJSON), &vf); err != nil {
			s.logger.Warn("failed to parse verb forms JSON", zap.Error(err))
		} else {
			verbForms = &vf
		}
	}

	return utils.RenderWordCardMarkdownForTarget(card, examples, verbForms, targetLang)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// GetWordCard retrieves a word card from database
func (s *WordService) GetWordCard(word string) (*models.WordCard, error) {
	return s.wordRepo.GetWordCard(word)
}

// ensureUserCardsForWord creates user_cards for all training_cards of a word if they don't exist
// This is called when a user requests a word that already exists in the database with training cards
func (s *WordService) ensureUserCardsForWord(userID, wordCardID int64) error {
	// Get all training cards for this word
	trainingCards, err := s.trainingCardRepo.GetTrainingCardsByWordCardID(wordCardID)
	if err != nil {
		return fmt.Errorf("failed to get training cards: %w", err)
	}

	if len(trainingCards) == 0 {
		// No training cards yet, nothing to do
		return nil
	}

	// Create user_cards for each training card (both directions)
	createdCount := 0
	for _, trainingCard := range trainingCards {
		// Create ru_en card
		ruEnCard := &models.UserCard{
			UserID:         userID,
			TrainingCardID: trainingCard.ID,
			Direction:      models.DirectionRUtoEN,
			State:          models.StateNew,
			EF:             models.InitialEF,
		}
		if _, err := s.userCardRepo.CreateUserCard(ruEnCard); err != nil {
			s.logger.Warn("failed to create ru_en user card",
				zap.Int64("user_id", userID),
				zap.Int64("training_card_id", trainingCard.ID),
				zap.Error(err),
			)
		} else {
			createdCount++
		}

		// Create en_ru card
		enRuCard := &models.UserCard{
			UserID:         userID,
			TrainingCardID: trainingCard.ID,
			Direction:      models.DirectionENtoRU,
			State:          models.StateNew,
			EF:             models.InitialEF,
		}
		if _, err := s.userCardRepo.CreateUserCard(enRuCard); err != nil {
			s.logger.Warn("failed to create en_ru user card",
				zap.Int64("user_id", userID),
				zap.Int64("training_card_id", trainingCard.ID),
				zap.Error(err),
			)
		} else {
			createdCount++
		}
	}

	if createdCount > 0 {
		s.logger.Info("created user cards for existing word",
			zap.Int64("user_id", userID),
			zap.Int64("word_card_id", wordCardID),
			zap.Int("training_cards", len(trainingCards)),
			zap.Int("user_cards_created", createdCount),
		)
		if s.userWordMasteringRepo != nil {
			if err := s.userWordMasteringRepo.Upsert(userID, wordCardID, 0); err != nil {
				s.logger.Warn("failed to upsert initial mastering score", zap.Error(err))
			}
		}
	}

	return nil
}
