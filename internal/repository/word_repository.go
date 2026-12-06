package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"tgbot-skeleton/internal/models"
	"tgbot-skeleton/internal/wordmerge"

	"go.uber.org/zap"
)

// WordRepository handles database operations for word cards
type WordRepository struct {
	db     *sql.DB
	logger *zap.Logger
}

// NewWordRepository creates a new word repository
func NewWordRepository(db *sql.DB, logger *zap.Logger) *WordRepository {
	return &WordRepository{
		db:     db,
		logger: logger,
	}
}

func (r *WordRepository) DB() *sql.DB {
	return r.db
}

// TagWordCardCourse fills the legacy course tag without overwriting an existing tag.
func (r *WordRepository) TagWordCardCourse(wordCardID int64, courseCode string) error {
	courseCode = strings.TrimSpace(strings.ToLower(courseCode))
	if courseCode == "" {
		return nil
	}
	_, err := r.db.Exec(`UPDATE word_cards SET course_code = ? WHERE id = ? AND course_code IS NULL`, courseCode, wordCardID)
	if err != nil {
		return fmt.Errorf("failed to tag word card course: %w", err)
	}
	return nil
}

// GetWordCard retrieves a word card by word (backward compatibility - searches by lemma).
// A word can now have one row per course_code; when several courses share the same
// spelling this returns an arbitrary one and should only be used by course-agnostic
// admin/debug tooling. Course-aware code must use GetWordCardByLemmaForCourse.
func (r *WordRepository) GetWordCard(word string) (*models.WordCard, error) {
	return r.GetWordCardByLemma(word)
}

// GetWordCardsByIDs retrieves multiple word cards in a single query, keyed by ID. IDs not found
// in the database are simply absent from the returned map.
func (r *WordRepository) GetWordCardsByIDs(ids []int64) (map[int64]*models.WordCard, error) {
	result := make(map[int64]*models.WordCard, len(ids))
	if len(ids) == 0 {
		return result, nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	query := `SELECT id, word, definition, pos, noun_gender, opposite_gender_word, transcription, definition_ru,
			  examples_json, verb_forms_json, display_en,
			  COALESCE(CAST(processed_at AS TEXT), '') as processed_at,
			  COALESCE(processing_error, '') as processing_error,
			  COALESCE(course_code, '') as course_code,
			  CAST(created_at AS TEXT) as created_at,
			  CAST(updated_at AS TEXT) as updated_at
			  FROM word_cards
			  WHERE id IN (` + placeholders + `)`

	args := make([]interface{}, len(ids))
	for i, id := range ids {
		args[i] = id
	}

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to get word cards: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var card models.WordCard
		var createdAt, updatedAt, processedAtStr, processingErrorStr string
		var pos, nounGender, oppositeGenderWord, transcription, definitionRU, examplesJSON, verbFormsJSON, displayEN sql.NullString

		if err := rows.Scan(
			&card.ID,
			&card.Word,
			&card.Definition,
			&pos,
			&nounGender,
			&oppositeGenderWord,
			&transcription,
			&definitionRU,
			&examplesJSON,
			&verbFormsJSON,
			&displayEN,
			&processedAtStr,
			&processingErrorStr,
			&card.CourseCode,
			&createdAt,
			&updatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan word card: %w", err)
		}

		card.CreatedAt, _ = time.Parse("2006-01-02 15:04:05", createdAt)
		card.UpdatedAt, _ = time.Parse("2006-01-02 15:04:05", updatedAt)

		if pos.Valid {
			card.POS = &pos.String
		}
		if nounGender.Valid {
			card.NounGender = &nounGender.String
		}
		if oppositeGenderWord.Valid {
			card.OppositeGenderWord = &oppositeGenderWord.String
		}
		if transcription.Valid {
			card.Transcription = &transcription.String
		}
		if definitionRU.Valid {
			card.DefinitionRU = &definitionRU.String
		}
		if examplesJSON.Valid {
			card.ExamplesJSON = &examplesJSON.String
		}
		if verbFormsJSON.Valid {
			card.VerbFormsJSON = &verbFormsJSON.String
		}
		if displayEN.Valid {
			card.DisplayEN = &displayEN.String
		}
		if processedAtStr != "" {
			processedAt, _ := time.Parse("2006-01-02 15:04:05", processedAtStr)
			card.ProcessedAt = &processedAt
		}
		if processingErrorStr != "" {
			card.ProcessingError = &processingErrorStr
		}

		models.SyncWordCardNeutralAliases(&card)
		result[card.ID] = &card
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate word cards: %w", err)
	}

	return result, nil
}

// GetWordCardByID retrieves a word card by ID
func (r *WordRepository) GetWordCardByID(id int64) (*models.WordCard, error) {
	query := `SELECT id, word, definition, pos, noun_gender, opposite_gender_word, transcription, definition_ru,
			  examples_json, verb_forms_json, display_en,
			  COALESCE(CAST(processed_at AS TEXT), '') as processed_at,
			  COALESCE(processing_error, '') as processing_error,
			  COALESCE(course_code, '') as course_code,
			  CAST(created_at AS TEXT) as created_at,
			  CAST(updated_at AS TEXT) as updated_at
			  FROM word_cards
			  WHERE id = ?`

	var card models.WordCard
	var createdAt, updatedAt, processedAtStr, processingErrorStr string
	var pos, nounGender, oppositeGenderWord, transcription, definitionRU, examplesJSON, verbFormsJSON, displayEN sql.NullString

	err := r.db.QueryRow(query, id).Scan(
		&card.ID,
		&card.Word,
		&card.Definition,
		&pos,
		&nounGender,
		&oppositeGenderWord,
		&transcription,
		&definitionRU,
		&examplesJSON,
		&verbFormsJSON,
		&displayEN,
		&processedAtStr,
		&processingErrorStr,
		&card.CourseCode,
		&createdAt,
		&updatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get word card: %w", err)
	}

	card.CreatedAt, _ = time.Parse("2006-01-02 15:04:05", createdAt)
	card.UpdatedAt, _ = time.Parse("2006-01-02 15:04:05", updatedAt)

	if pos.Valid {
		card.POS = &pos.String
	}
	if nounGender.Valid {
		card.NounGender = &nounGender.String
	}
	if oppositeGenderWord.Valid {
		card.OppositeGenderWord = &oppositeGenderWord.String
	}
	if transcription.Valid {
		card.Transcription = &transcription.String
	}
	if definitionRU.Valid {
		card.DefinitionRU = &definitionRU.String
	}
	if examplesJSON.Valid {
		card.ExamplesJSON = &examplesJSON.String
	}
	if verbFormsJSON.Valid {
		card.VerbFormsJSON = &verbFormsJSON.String
	}
	if displayEN.Valid {
		card.DisplayEN = &displayEN.String
	}
	if processedAtStr != "" {
		processedAt, _ := time.Parse("2006-01-02 15:04:05", processedAtStr)
		card.ProcessedAt = &processedAt
	}
	if processingErrorStr != "" {
		card.ProcessingError = &processingErrorStr
	}

	models.SyncWordCardNeutralAliases(&card)

	return &card, nil
}

// GetWordCardByLemma retrieves a word card by lemma (base form)
func (r *WordRepository) GetWordCardByLemma(lemma string) (*models.WordCard, error) {
	query := `SELECT id, word, definition, pos, noun_gender, opposite_gender_word, transcription, definition_ru,
			  examples_json, verb_forms_json, display_en,
			  COALESCE(CAST(processed_at AS TEXT), '') as processed_at,
			  COALESCE(processing_error, '') as processing_error,
			  COALESCE(course_code, '') as course_code,
			  CAST(created_at AS TEXT) as created_at,
			  CAST(updated_at AS TEXT) as updated_at
			  FROM word_cards
			  WHERE LOWER(word) = LOWER(?)`

	var card models.WordCard
	var createdAt, updatedAt, processedAtStr, processingErrorStr string
	var pos, nounGender, oppositeGenderWord, transcription, definitionRU, examplesJSON, verbFormsJSON, displayEN sql.NullString

	err := r.db.QueryRow(query, lemma).Scan(
		&card.ID,
		&card.Word,
		&card.Definition,
		&pos,
		&nounGender,
		&oppositeGenderWord,
		&transcription,
		&definitionRU,
		&examplesJSON,
		&verbFormsJSON,
		&displayEN,
		&processedAtStr,
		&processingErrorStr,
		&card.CourseCode,
		&createdAt,
		&updatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get word card: %w", err)
	}

	card.CreatedAt, _ = time.Parse("2006-01-02 15:04:05", createdAt)
	card.UpdatedAt, _ = time.Parse("2006-01-02 15:04:05", updatedAt)

	if pos.Valid {
		card.POS = &pos.String
	}
	if nounGender.Valid {
		card.NounGender = &nounGender.String
	}
	if oppositeGenderWord.Valid {
		card.OppositeGenderWord = &oppositeGenderWord.String
	}
	if transcription.Valid {
		card.Transcription = &transcription.String
	}
	if definitionRU.Valid {
		card.DefinitionRU = &definitionRU.String
	}
	if examplesJSON.Valid {
		card.ExamplesJSON = &examplesJSON.String
	}
	if verbFormsJSON.Valid {
		card.VerbFormsJSON = &verbFormsJSON.String
	}
	if displayEN.Valid {
		card.DisplayEN = &displayEN.String
	}
	if processedAtStr != "" {
		processedAt, _ := time.Parse("2006-01-02 15:04:05", processedAtStr)
		card.ProcessedAt = &processedAt
	}
	if processingErrorStr != "" {
		card.ProcessingError = &processingErrorStr
	}

	models.SyncWordCardNeutralAliases(&card)

	return &card, nil
}

// GetWordCardByLemmaForCourse retrieves a word card by lemma scoped to courseCode
// ("" matches legacy/untagged rows with course_code IS NULL). Use this instead of
// GetWordCardByLemma/GetWordCard wherever the calling course is known, so words
// spelled the same across courses (e.g. "real" in en_ru and es_ru) resolve to the
// correct per-course row instead of an arbitrary one.
func (r *WordRepository) GetWordCardByLemmaForCourse(lemma, courseCode string) (*models.WordCard, error) {
	courseCode = strings.TrimSpace(strings.ToLower(courseCode))
	query := `SELECT id, word, definition, pos, noun_gender, opposite_gender_word, transcription, definition_ru,
			  examples_json, verb_forms_json, display_en,
			  COALESCE(CAST(processed_at AS TEXT), '') as processed_at,
			  COALESCE(processing_error, '') as processing_error,
			  COALESCE(course_code, '') as course_code,
			  CAST(created_at AS TEXT) as created_at,
			  CAST(updated_at AS TEXT) as updated_at
			  FROM word_cards
			  WHERE LOWER(word) = LOWER(?) AND course_code IS NOT DISTINCT FROM ?`

	var card models.WordCard
	var createdAt, updatedAt, processedAtStr, processingErrorStr string
	var pos, nounGender, oppositeGenderWord, transcription, definitionRU, examplesJSON, verbFormsJSON, displayEN sql.NullString

	err := r.db.QueryRow(query, lemma, nullableCourseCode(courseCode)).Scan(
		&card.ID,
		&card.Word,
		&card.Definition,
		&pos,
		&nounGender,
		&oppositeGenderWord,
		&transcription,
		&definitionRU,
		&examplesJSON,
		&verbFormsJSON,
		&displayEN,
		&processedAtStr,
		&processingErrorStr,
		&card.CourseCode,
		&createdAt,
		&updatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get word card: %w", err)
	}

	card.CreatedAt, _ = time.Parse("2006-01-02 15:04:05", createdAt)
	card.UpdatedAt, _ = time.Parse("2006-01-02 15:04:05", updatedAt)

	if pos.Valid {
		card.POS = &pos.String
	}
	if nounGender.Valid {
		card.NounGender = &nounGender.String
	}
	if oppositeGenderWord.Valid {
		card.OppositeGenderWord = &oppositeGenderWord.String
	}
	if transcription.Valid {
		card.Transcription = &transcription.String
	}
	if definitionRU.Valid {
		card.DefinitionRU = &definitionRU.String
	}
	if examplesJSON.Valid {
		card.ExamplesJSON = &examplesJSON.String
	}
	if verbFormsJSON.Valid {
		card.VerbFormsJSON = &verbFormsJSON.String
	}
	if displayEN.Valid {
		card.DisplayEN = &displayEN.String
	}
	if processedAtStr != "" {
		processedAt, _ := time.Parse("2006-01-02 15:04:05", processedAtStr)
		card.ProcessedAt = &processedAt
	}
	if processingErrorStr != "" {
		card.ProcessingError = &processingErrorStr
	}

	models.SyncWordCardNeutralAliases(&card)

	return &card, nil
}

// SaveWordCard saves a new word card or updates existing one (backward compatibility).
// courseCode scopes the row so the same word in different courses doesn't collide;
// pass "" for legacy/untagged rows.
func (r *WordRepository) SaveWordCard(word, definition, courseCode string) error {
	courseCode = strings.TrimSpace(strings.ToLower(courseCode))
	// course_code IS NULL rows aren't caught by the (word, course_code) UNIQUE
	// constraint (NULL never equals NULL there); they're covered instead by
	// the word_cards_word_legacy_key partial unique index, which needs its
	// own ON CONFLICT target.
	conflictTarget := "(word, course_code)"
	if courseCode == "" {
		conflictTarget = "(word) WHERE course_code IS NULL"
	}
	query := `INSERT INTO word_cards (word, definition, course_code, updated_at)
			  VALUES (?, ?, ?, CURRENT_TIMESTAMP)
			  ON CONFLICT ` + conflictTarget + ` DO UPDATE SET
			  	definition = excluded.definition,
			  	updated_at = CURRENT_TIMESTAMP`

	_, err := r.db.Exec(query, word, definition, nullableCourseCode(courseCode))
	if err != nil {
		return fmt.Errorf("failed to save word card: %w", err)
	}

	r.logger.Debug("word card saved",
		zap.String("word", word),
		zap.String("course_code", courseCode),
	)

	return nil
}

// nullableCourseCode returns nil for an empty course code so it matches the
// NULL course_code stored for legacy/untagged word_cards rows.
func nullableCourseCode(courseCode string) interface{} {
	if courseCode == "" {
		return nil
	}
	return courseCode
}

// UpsertWordCardLemma saves or updates a word card (lemma) with structured data.
// The row is scoped by card.CourseCode (empty means legacy/untagged), so the same
// word in different courses gets its own row instead of being merged together.
func (r *WordRepository) UpsertWordCardLemma(card *models.WordCard) (int64, error) {
	models.NormalizeWordCardLegacyBeforeWrite(card)
	courseCode := strings.TrimSpace(strings.ToLower(card.CourseCode))

	// course_code IS NULL rows aren't caught by the (word, course_code)
	// UNIQUE constraint (NULL never equals NULL there); they're covered
	// instead by the word_cards_word_legacy_key partial unique index, which
	// needs its own ON CONFLICT target.
	conflictTarget := "(word, course_code)"
	if courseCode == "" {
		conflictTarget = "(word) WHERE course_code IS NULL"
	}
	query := `INSERT INTO word_cards (
		word, definition, pos, noun_gender, opposite_gender_word, transcription, definition_ru,
		examples_json, verb_forms_json, display_en, course_code, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
	ON CONFLICT ` + conflictTarget + ` DO UPDATE SET
		definition = COALESCE(excluded.definition, word_cards.definition),
		pos = COALESCE(excluded.pos, word_cards.pos),
		noun_gender = COALESCE(excluded.noun_gender, word_cards.noun_gender),
		opposite_gender_word = COALESCE(excluded.opposite_gender_word, word_cards.opposite_gender_word),
		transcription = COALESCE(excluded.transcription, word_cards.transcription),
		definition_ru = COALESCE(excluded.definition_ru, word_cards.definition_ru),
		examples_json = COALESCE(excluded.examples_json, word_cards.examples_json),
		verb_forms_json = COALESCE(excluded.verb_forms_json, word_cards.verb_forms_json),
		display_en = COALESCE(excluded.display_en, word_cards.display_en),
		updated_at = CURRENT_TIMESTAMP`

	result, err := r.db.Exec(query,
		card.Word,
		card.Definition,
		card.POS,
		card.NounGender,
		card.OppositeGenderWord,
		card.Transcription,
		card.DefinitionRU,
		card.ExamplesJSON,
		card.VerbFormsJSON,
		card.DisplayEN,
		nullableCourseCode(courseCode),
	)
	if err != nil {
		return 0, fmt.Errorf("failed to upsert word card: %w", err)
	}

	id, err := result.LastInsertId()
	// LastInsertId() can return 0 or error when ON CONFLICT triggers UPDATE instead of INSERT
	// In that case, we need to get the ID by querying the database
	if err != nil || id == 0 {
		// Get ID by lemma+course (works for both INSERT and UPDATE cases)
		existing, err := r.GetWordCardByLemmaForCourse(card.Word, courseCode)
		if err != nil {
			return 0, fmt.Errorf("failed to get word card ID: %w", err)
		}
		if existing == nil {
			return 0, fmt.Errorf("word card not found after upsert")
		}
		id = existing.ID
	}

	r.logger.Debug("word card lemma upserted",
		zap.Int64("id", id),
		zap.String("lemma", card.Word),
		zap.String("course_code", courseCode),
	)

	return id, nil
}

// GetWordFormMapping retrieves word_card_id for a given word form
func (r *WordRepository) GetWordFormMapping(form string) (*models.WordForm, error) {
	query := `SELECT MIN(form), MIN(word_card_id) FROM word_forms WHERE LOWER(form) = LOWER(?) HAVING COUNT(DISTINCT word_card_id)=1`

	var wf models.WordForm
	err := r.db.QueryRow(query, form).Scan(&wf.Form, &wf.WordCardID)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get word form mapping: %w", err)
	}

	return &wf, nil
}

// GetWordFormMappingForCourse retrieves a word-form mapping only when the mapped
// word_card belongs to courseCode. It intentionally does not fall back to a
// different course: a same-spelled token in es_ru must never resolve to en_ru.
func (r *WordRepository) GetWordFormMappingForCourse(form, courseCode string) (*models.WordForm, error) {
	courseCode = strings.TrimSpace(strings.ToLower(courseCode))
	if courseCode == "" {
		return r.GetWordFormMapping(form)
	}
	query := `SELECT MIN(wf.form), MIN(wf.word_card_id)
			  FROM word_forms wf
			  JOIN word_cards wc ON wc.id = wf.word_card_id
			  WHERE LOWER(wf.form) = LOWER(?)
			    AND LOWER(COALESCE(wc.course_code, '')) = LOWER(?)
			  HAVING COUNT(DISTINCT wf.word_card_id)=1`

	var wf models.WordForm
	err := r.db.QueryRow(query, form, courseCode).Scan(&wf.Form, &wf.WordCardID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get course-scoped word form mapping: %w", err)
	}

	return &wf, nil
}

// UpsertWordFormMapping records an alias without overwriting homographs in either course.
func (r *WordRepository) UpsertWordFormMapping(form string, wordCardID int64) error {
	query := `INSERT INTO word_forms (form, word_card_id) 
			  VALUES (?, ?)
			  ON CONFLICT DO NOTHING`

	_, err := r.db.Exec(query, strings.ToLower(form), wordCardID)
	if err != nil {
		return fmt.Errorf("failed to upsert word form mapping: %w", err)
	}

	r.logger.Debug("word form mapping upserted",
		zap.String("form", form),
		zap.Int64("word_card_id", wordCardID),
	)

	return nil
}

// AddWordRequestHistory adds a history entry for a word request (backward compatibility)
func (r *WordRepository) AddWordRequestHistory(userID int64, word string) error {
	return r.AddWordRequestHistoryWithCard(userID, word, nil, nil)
}

// AddWordRequestHistoryWithCard adds a history entry with word_card_id and input_word
func (r *WordRepository) AddWordRequestHistoryWithCard(userID int64, inputWord string, wordCardID *int64, word *string) error {
	query := `INSERT INTO word_request_history (user_id, word, word_card_id, input_word, requested_at) 
			  VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)`

	_, err := r.db.Exec(query, userID, word, wordCardID, inputWord)
	if err != nil {
		return fmt.Errorf("failed to add word request history: %w", err)
	}

	r.logger.Debug("word request history added",
		zap.Int64("user_id", userID),
		zap.String("input_word", inputWord),
		zap.Int64p("word_card_id", wordCardID),
	)

	return nil
}

// GetUserIDsByWord gets telegram user IDs who requested a specific word (by lemma or input_word)
func (r *WordRepository) GetUserIDsByWord(word string) ([]int64, error) {
	// Try to find by word_card_id first (if word is a lemma)
	wordCard, err := r.GetWordCardByLemma(word)
	if err != nil {
		return nil, fmt.Errorf("failed to get word card: %w", err)
	}

	var query string
	var args []interface{}

	if wordCard != nil {
		// Search by word_card_id
		query = `SELECT DISTINCT user_id FROM word_request_history 
				 WHERE word_card_id = ? OR LOWER(input_word) = LOWER(?) OR LOWER(word) = LOWER(?)`
		args = []interface{}{wordCard.ID, word, word}
	} else {
		// Search by input_word or legacy word field
		query = `SELECT DISTINCT user_id FROM word_request_history 
				 WHERE LOWER(input_word) = LOWER(?) OR LOWER(word) = LOWER(?)`
		args = []interface{}{word, word}
	}

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query user IDs: %w", err)
	}
	defer rows.Close()

	var userIDs []int64
	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil {
			return nil, fmt.Errorf("failed to scan user ID: %w", err)
		}
		userIDs = append(userIDs, userID)
	}

	return userIDs, nil
}

// GetUserIDsByWordCardID gets user IDs who requested a specific word card. It matches the exact
// word_card_id (course-correct, since word_card_id is course-scoped after the multilingual split)
// plus a legacy fallback for old history rows that have no word_card_id, matched by input_word/word.
// This avoids GetUserIDsByWord's lemma re-resolution, which could pick a same-spelled word card
// from a different course and so fail to enqueue the word for the right course's training.
func (r *WordRepository) GetUserIDsByWordCardID(wordCardID int64, word string) ([]int64, error) {
	const query = `SELECT DISTINCT user_id FROM word_request_history
		WHERE word_card_id = ?
		   OR (word_card_id IS NULL AND (LOWER(input_word) = LOWER(?) OR LOWER(word) = LOWER(?)))`

	rows, err := r.db.Query(query, wordCardID, word, word)
	if err != nil {
		return nil, fmt.Errorf("failed to query user IDs by word card: %w", err)
	}
	defer rows.Close()

	var userIDs []int64
	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil {
			return nil, fmt.Errorf("failed to scan user ID: %w", err)
		}
		userIDs = append(userIDs, userID)
	}
	return userIDs, rows.Err()
}

// ListPronunciationCandidates returns recent distinct canonical words (lemmas)
// suitable for pronunciation prefetch.
func (r *WordRepository) ListPronunciationCandidates(courseCode string, limit int) ([]string, error) {
	if limit <= 0 {
		limit = 200
	}
	courseCode = strings.ToLower(strings.TrimSpace(courseCode))

	// Scope both the candidate pool and the "already done" check to this course:
	// word_cards.course_code may be empty for legacy/untagged rows (treated as
	// belonging to any course), but a non-empty value must match exactly so a
	// word tagged for one course is never claimed/voiced by another course's
	// TTS pipeline. Likewise, a ready/terminal status recorded under a
	// different course must not suppress generation for this one.
	query := `
		SELECT wc.word AS candidate
		FROM word_cards wc
		WHERE wc.word IS NOT NULL AND wc.word <> ''
		  AND (wc.course_code IS NULL OR wc.course_code = '' OR wc.course_code = ?)
		  AND NOT EXISTS (
			SELECT 1
			FROM tts_generation_status tgs
			WHERE LOWER(tgs.word) = LOWER(wc.word)
			  AND tgs.course_code = ?
			  AND tgs.state IN ('ready', 'failed_terminal')
		  )
		ORDER BY wc.created_at DESC
		LIMIT ?
	`

	rows, err := r.db.Query(query, courseCode, courseCode, limit*3)
	if err != nil {
		return nil, fmt.Errorf("failed to list pronunciation candidates: %w", err)
	}
	defer rows.Close()

	seen := make(map[string]struct{}, limit)
	candidates := make([]string, 0, limit)
	for rows.Next() {
		var candidate string
		if err := rows.Scan(&candidate); err != nil {
			return nil, fmt.Errorf("failed to scan pronunciation candidate: %w", err)
		}
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		key := strings.ToLower(candidate)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		candidates = append(candidates, candidate)
		if len(candidates) >= limit {
			break
		}
	}

	return candidates, nil
}

// ListRecentWords returns recent distinct canonical words from word_cards scoped to courseCode
// (legacy untagged rows with an empty course_code are included as they match any course).
func (r *WordRepository) ListRecentWords(courseCode string, limit int) ([]string, error) {
	return r.ListRecentWordsPage(courseCode, limit, 0)
}

// ListRecentWordsPage returns recent distinct canonical words from word_cards with offset support,
// scoped to courseCode so one course's external TTS worker never claims another course's words.
func (r *WordRepository) ListRecentWordsPage(courseCode string, limit, offset int) ([]string, error) {
	if limit <= 0 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	courseCode = strings.ToLower(strings.TrimSpace(courseCode))
	rows, err := r.db.Query(`
		SELECT wc.word
		FROM word_cards wc
		WHERE wc.word IS NOT NULL AND wc.word <> ''
		  AND (wc.course_code IS NULL OR wc.course_code = '' OR wc.course_code = ?)
		ORDER BY wc.created_at DESC
		LIMIT ? OFFSET ?`, courseCode, limit*3, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to list recent words: %w", err)
	}
	defer rows.Close()

	out := make([]string, 0, limit)
	seen := make(map[string]struct{}, limit)
	for rows.Next() {
		var word string
		if err := rows.Scan(&word); err != nil {
			return nil, fmt.Errorf("failed to scan recent word: %w", err)
		}
		word = strings.TrimSpace(word)
		if word == "" {
			continue
		}
		key := strings.ToLower(word)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, word)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

// MarkWordCardProcessedError marks a word card as processed with an error
func (r *WordRepository) MarkWordCardProcessedError(wordCardID int64, errorText string) error {
	query := `UPDATE word_cards 
			  SET processed_at = CURRENT_TIMESTAMP, 
			      processing_error = ?,
			      updated_at = CURRENT_TIMESTAMP
			  WHERE id = ?`

	_, err := r.db.Exec(query, errorText, wordCardID)
	if err != nil {
		return fmt.Errorf("failed to mark word card as processed with error: %w", err)
	}

	r.logger.Debug("word card marked as processed with error",
		zap.Int64("word_card_id", wordCardID),
		zap.String("error", errorText),
	)

	return nil
}

// ResetWordCardProcessed resets the processed status of a word card
func (r *WordRepository) ResetWordCardProcessed(wordCardID int64) error {
	query := `UPDATE word_cards 
			  SET processed_at = NULL, 
			      processing_error = NULL,
			      updated_at = CURRENT_TIMESTAMP
			  WHERE id = ?`

	_, err := r.db.Exec(query, wordCardID)
	if err != nil {
		return fmt.Errorf("failed to reset word card processed status: %w", err)
	}

	r.logger.Debug("word card processed status reset",
		zap.Int64("word_card_id", wordCardID),
	)

	return nil
}

// UpdateWordCardDefinition updates the definition of a word card
func (r *WordRepository) UpdateWordCardDefinition(wordCardID int64, definition string) error {
	query := `UPDATE word_cards 
			  SET definition = ?, 
			      updated_at = CURRENT_TIMESTAMP
			  WHERE id = ?`

	_, err := r.db.Exec(query, definition, wordCardID)
	if err != nil {
		return fmt.Errorf("failed to update word card definition: %w", err)
	}

	r.logger.Debug("word card definition updated",
		zap.Int64("word_card_id", wordCardID),
	)

	return nil
}

// UpdateWordCard updates all fields of a word card
func (r *WordRepository) UpdateWordCard(card *models.WordCard) error {
	models.NormalizeWordCardLegacyBeforeWrite(card)

	query := `UPDATE word_cards 
			  SET word = ?, definition = ?, pos = ?, transcription = ?, 
			      noun_gender = ?, opposite_gender_word = ?, definition_ru = ?, examples_json = ?, verb_forms_json = ?, 
			      display_en = ?, updated_at = CURRENT_TIMESTAMP
			  WHERE id = ?`

	_, err := r.db.Exec(query,
		card.Word,
		card.Definition,
		card.POS,
		card.Transcription,
		card.NounGender,
		card.OppositeGenderWord,
		card.DefinitionRU,
		card.ExamplesJSON,
		card.VerbFormsJSON,
		card.DisplayEN,
		card.ID,
	)
	if err != nil {
		return fmt.Errorf("failed to update word card: %w", err)
	}

	r.logger.Debug("word card updated",
		zap.Int64("word_card_id", card.ID),
		zap.String("word", card.Word),
	)

	return nil
}

// MergeWordFormInto relinks all references from a duplicate "form" word_card onto the
// canonical (lemma) word_card and deletes the form, in a single transaction.
// See MergeWordCardTx for exactly which references are relinked vs cascaded.
// TTS rows/audio for the form are NOT removed here; callers handle that separately.
func (r *WordRepository) MergeWordFormInto(ctx context.Context, formID, canonicalID int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin merge tx: %w", err)
	}
	defer tx.Rollback()

	if err := wordmerge.MergeWordCardTx(tx, formID, canonicalID); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit merge tx: %w", err)
	}

	r.logger.Info("merged duplicate word form into canonical lemma card",
		zap.Int64("form_word_card_id", formID),
		zap.Int64("canonical_word_card_id", canonicalID),
	)
	return nil
}

// GetTTSAudioRelPath returns the audio_rel_path for a (course_code, word) TTS row, or
// "" if there is no row / no audio. Used before removing stale pronunciation after a
// word_card's surface word changes (canonicalization to the lemma).
func (r *WordRepository) GetTTSAudioRelPath(courseCode, word string) (string, error) {
	var rel sql.NullString
	err := r.db.QueryRow(`SELECT audio_rel_path FROM tts_generation_status
		WHERE course_code = ? AND LOWER(word) = LOWER(?)`, courseCode, word).Scan(&rel)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get tts audio rel path: %w", err)
	}
	if !rel.Valid {
		return "", nil
	}
	return rel.String, nil
}

// DeleteTTSStatus removes the tts_generation_status row for a (course_code, word) so
// pronunciation is regenerated fresh for the new (lemma) surface form.
func (r *WordRepository) DeleteTTSStatus(courseCode, word string) error {
	_, err := r.db.Exec(`DELETE FROM tts_generation_status WHERE course_code = ? AND LOWER(word) = LOWER(?)`,
		courseCode, word)
	if err != nil {
		return fmt.Errorf("delete tts status: %w", err)
	}
	return nil
}

// WordCardAdminItem represents a word card with additional info for admin view
type WordCardAdminItem struct {
	models.WordCard
	HasTrainingCards bool
	RequestingUsers  []int64
	TTSState         *string
	TTSError         *string
	TTSAudioURL      *string
	CourseCodes      []string `json:"course_codes"`
}

// ListWordCardsAdmin lists word cards for admin view with optional filters.
// missingTrainingPOS: when set, only words that have no training card with this part of speech are returned (e.g. "noun" => words without a noun card).
func (r *WordRepository) ListWordCardsAdmin(filterUserID *int64, onlyWithErrors bool, hasAudio *bool, searchQuery string, missingTrainingPOS string, limit, offset int, sortBy string, sortOrder string) ([]*WordCardAdminItem, error) {
	return r.listWordCardsAdmin("", false, filterUserID, onlyWithErrors, hasAudio, searchQuery, missingTrainingPOS, limit, offset, sortBy, sortOrder)
}

// ListWordCardsAdminForCourse lists admin word cards, optionally restricted to one course.
func (r *WordRepository) ListWordCardsAdminForCourse(courseCode string, filterUserID *int64, onlyWithErrors bool, hasAudio *bool, searchQuery string, missingTrainingPOS string, limit, offset int, sortBy string, sortOrder string) ([]*WordCardAdminItem, error) {
	return r.listWordCardsAdmin(courseCode, true, filterUserID, onlyWithErrors, hasAudio, searchQuery, missingTrainingPOS, limit, offset, sortBy, sortOrder)
}

func (r *WordRepository) listWordCardsAdmin(courseCode string, includeCourseInfo bool, filterUserID *int64, onlyWithErrors bool, hasAudio *bool, searchQuery string, missingTrainingPOS string, limit, offset int, sortBy string, sortOrder string) ([]*WordCardAdminItem, error) {
	// Use LEFT JOIN with GROUP BY to check for training cards - more reliable than subquery
	query := `SELECT wc.id, wc.word, wc.definition,
			  COALESCE(wc.pos, '') as pos,
			  COALESCE(wc.noun_gender, '') as noun_gender,
			  COALESCE(wc.opposite_gender_word, '') as opposite_gender_word,
			  COALESCE(wc.transcription, '') as transcription,
			  COALESCE(wc.definition_ru, '') as definition_ru,
			  COALESCE(wc.examples_json, '') as examples_json,
			  COALESCE(wc.verb_forms_json, '') as verb_forms_json,
			  COALESCE(wc.display_en, '') as display_en,
			  COALESCE(CAST(wc.processed_at AS TEXT), '') as processed_at,
			  COALESCE(wc.processing_error, '') as processing_error,
			  COALESCE(tts.state, '') as tts_state,
			  COALESCE(tts.last_error_message, '') as tts_error,
			  COALESCE(tts.audio_rel_path, '') as tts_audio_rel_path`
	if includeCourseInfo {
		query += `,
			  CASE
			    WHEN NULLIF(TRIM(wc.course_code), '') IS NOT NULL THEN TRIM(wc.course_code)
			    ELSE COALESCE((
			      SELECT STRING_AGG(DISTINCT c.code, ',' ORDER BY c.code)
			      FROM learning_items li
			      JOIN courses c ON c.id = li.course_id
			      WHERE li.source_kind = 'word_card' AND li.source_id = CAST(wc.id AS TEXT)
			    ), '')
			  END AS course_codes`
	}
	query += `,
			  CAST(wc.created_at AS TEXT) as created_at,
			  CAST(wc.updated_at AS TEXT) as updated_at,
			  MAX(CASE WHEN tc.id IS NOT NULL THEN 1 ELSE 0 END) as has_training_cards
			  FROM word_cards wc
			  LEFT JOIN training_cards tc ON tc.word_card_id = wc.id
			  LEFT JOIN tts_generation_status tts ON LOWER(tts.word) = LOWER(wc.word)
			  	AND (wc.course_code IS NULL OR wc.course_code = '' OR tts.course_code = wc.course_code)`

	args := []interface{}{}
	conditions := []string{}
	if courseCode != "" {
		conditions = append(conditions, `(
			EXISTS (
				SELECT 1
				FROM learning_items li
				JOIN courses c ON c.id = li.course_id
				WHERE li.source_kind = 'word_card'
				  AND li.source_id = CAST(wc.id AS TEXT)
				  AND c.code = ?
			) OR (
				wc.course_code = ?
				AND NOT EXISTS (
					SELECT 1
					FROM learning_items li
					WHERE li.source_kind = 'word_card'
					  AND li.source_id = CAST(wc.id AS TEXT)
				)
			)
		) AND NOT (
			NULLIF(TRIM(wc.course_code), '') IS NOT NULL
			AND LOWER(wc.course_code) != LOWER(?)
			AND EXISTS (
				SELECT 1
				FROM learning_items li
				JOIN courses c ON c.id = li.course_id
				WHERE li.source_kind = 'word_card'
				  AND li.source_id = CAST(wc.id AS TEXT)
				  AND LOWER(c.code) = LOWER(?)
			)
			AND EXISTS (
				SELECT 1
				FROM learning_items li
				JOIN courses c ON c.id = li.course_id
				WHERE li.source_kind = 'word_card'
				  AND li.source_id = CAST(wc.id AS TEXT)
				  AND LOWER(c.code) = LOWER(wc.course_code)
			)
		)`)
		args = append(args, courseCode, courseCode, courseCode, courseCode)
	}

	// Filter by user if specified - use subquery to avoid duplicates from JOIN
	if filterUserID != nil {
		conditions = append(conditions, "wc.id IN (SELECT DISTINCT COALESCE(word_card_id, (SELECT id FROM word_cards WHERE LOWER(word) = LOWER(word_request_history.word))) FROM word_request_history WHERE user_id = ?)")
		args = append(args, *filterUserID)
	}

	// Filter by errors if specified
	if onlyWithErrors {
		conditions = append(conditions, "((wc.processing_error IS NOT NULL AND wc.processing_error != '') OR tts.state IN ('failed_retryable','failed_terminal'))")
	}

	// Filter by audio existence if specified
	if hasAudio != nil {
		if *hasAudio {
			conditions = append(conditions, "tts.state = 'ready' AND tts.audio_rel_path IS NOT NULL AND tts.audio_rel_path != ''")
		} else {
			conditions = append(conditions, "(tts.state IS NULL OR tts.state != 'ready' OR tts.audio_rel_path IS NULL OR tts.audio_rel_path = '')")
		}
	}

	// Filter: only words that have no training card with the given part of speech
	if missingTrainingPOS != "" {
		conditions = append(conditions, "wc.id NOT IN (SELECT word_card_id FROM training_cards WHERE pos = ?)")
		args = append(args, missingTrainingPOS)
	}

	// Filter by search query if specified (by word or translation) - case-insensitive
	if searchQuery != "" {
		searchLower := strings.ToLower(searchQuery)
		conditions = append(conditions, "(LOWER(wc.word) LIKE ? OR LOWER(wc.definition_ru) LIKE ?)")
		searchPattern := "%" + searchLower + "%"
		args = append(args, searchPattern, searchPattern)
	}

	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}

	query += " GROUP BY wc.id, wc.word, wc.definition, wc.pos, wc.noun_gender, wc.opposite_gender_word, wc.transcription, wc.definition_ru, wc.examples_json, wc.verb_forms_json, wc.display_en, wc.processed_at, wc.processing_error, tts.state, tts.last_error_message, tts.audio_rel_path"
	if includeCourseInfo {
		query += ", wc.course_code"
	}
	query += ", wc.created_at, wc.updated_at"

	// Build ORDER BY clause
	orderBy := "wc.created_at"

	// Validate and set sort column
	validSortColumns := map[string]string{
		"id":        "wc.id",
		"word":      "LOWER(wc.word)",
		"pos":       "wc.pos",
		"has_cards": "MAX(CASE WHEN tc.id IS NOT NULL THEN 1 ELSE 0 END)",
	}

	if sortBy != "" {
		if column, ok := validSortColumns[sortBy]; ok {
			orderBy = column
		}
	}

	// Validate sort order
	var orderDir string
	switch sortOrder {
	case "asc":
		orderDir = "ASC"
	case "desc":
		orderDir = "DESC"
	default:
		orderDir = "DESC"
	}

	query += " ORDER BY " + orderBy + " " + orderDir + " LIMIT ? OFFSET ?"
	args = append(args, limit, offset)

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list word cards: %w", err)
	}
	defer rows.Close()

	var items []*WordCardAdminItem
	for rows.Next() {
		var item WordCardAdminItem
		var createdAt, updatedAt, processedAtStr, processingErrorStr, ttsStateStr, ttsErrorStr, ttsAudioRelPath, courseCodesStr string
		var posStr, nounGenderStr, oppositeGenderWordStr, transcriptionStr, definitionRUStr, examplesJSONStr, verbFormsJSONStr, displayENStr string
		var hasTrainingCards int

		scanArgs := []interface{}{
			&item.ID, &item.Word, &item.Definition,
			&posStr, &nounGenderStr, &oppositeGenderWordStr, &transcriptionStr, &definitionRUStr, &examplesJSONStr, &verbFormsJSONStr, &displayENStr,
			&processedAtStr, &processingErrorStr,
			&ttsStateStr, &ttsErrorStr, &ttsAudioRelPath,
		}
		if includeCourseInfo {
			scanArgs = append(scanArgs, &courseCodesStr)
		}
		scanArgs = append(scanArgs, &createdAt, &updatedAt, &hasTrainingCards)
		err := rows.Scan(scanArgs...)
		if err != nil {
			return nil, fmt.Errorf("failed to scan word card: %w", err)
		}

		// Set optional fields
		if posStr != "" {
			item.POS = &posStr
		}
		if nounGenderStr != "" {
			item.NounGender = &nounGenderStr
		}
		if oppositeGenderWordStr != "" {
			item.OppositeGenderWord = &oppositeGenderWordStr
		}
		if transcriptionStr != "" {
			item.Transcription = &transcriptionStr
		}
		if definitionRUStr != "" {
			item.DefinitionRU = &definitionRUStr
		}
		if examplesJSONStr != "" {
			item.ExamplesJSON = &examplesJSONStr
		}
		if verbFormsJSONStr != "" {
			item.VerbFormsJSON = &verbFormsJSONStr
		}
		if displayENStr != "" {
			item.DisplayEN = &displayENStr
		}

		item.CreatedAt, _ = time.Parse("2006-01-02 15:04:05", createdAt)
		item.UpdatedAt, _ = time.Parse("2006-01-02 15:04:05", updatedAt)
		item.HasTrainingCards = hasTrainingCards > 0
		if courseCodesStr != "" {
			item.CourseCodes = strings.Split(courseCodesStr, ",")
		} else {
			item.CourseCodes = []string{}
		}

		if processedAtStr != "" {
			processedAt, _ := time.Parse("2006-01-02 15:04:05", processedAtStr)
			item.ProcessedAt = &processedAt
		}
		if processingErrorStr != "" {
			item.ProcessingError = &processingErrorStr
		}
		if ttsStateStr != "" {
			item.TTSState = &ttsStateStr
		}
		if ttsErrorStr != "" {
			item.TTSError = &ttsErrorStr
		}
		if ttsStateStr == models.TTSStateReady && ttsAudioRelPath != "" {
			audioURL := "/media/tts/" + strings.TrimLeft(ttsAudioRelPath, "/")
			item.TTSAudioURL = &audioURL
		}

		models.SyncWordCardNeutralAliases(&item.WordCard)

		// Get requesting users for this word
		userIDs, err := r.GetUserIDsByWord(item.Word)
		if err != nil {
			r.logger.Warn("failed to get requesting users", zap.Error(err), zap.String("word", item.Word))
		} else {
			item.RequestingUsers = userIDs
		}

		items = append(items, &item)
	}

	return items, nil
}

// CountWordCardsAdmin counts total word cards matching filters (for pagination).
// missingTrainingPOS: when set, only words that have no training card with this part of speech are counted.
func (r *WordRepository) CountWordCardsAdmin(filterUserID *int64, onlyWithErrors bool, hasAudio *bool, searchQuery string, missingTrainingPOS string) (int, error) {
	return r.CountWordCardsAdminForCourse("", filterUserID, onlyWithErrors, hasAudio, searchQuery, missingTrainingPOS)
}

// CountWordCardsAdminForCourse counts admin word cards, optionally restricted to one course.
func (r *WordRepository) CountWordCardsAdminForCourse(courseCode string, filterUserID *int64, onlyWithErrors bool, hasAudio *bool, searchQuery string, missingTrainingPOS string) (int, error) {
	query := `SELECT COUNT(DISTINCT wc.id) FROM word_cards wc
			  LEFT JOIN tts_generation_status tts ON LOWER(tts.word) = LOWER(wc.word)
			  	AND (wc.course_code IS NULL OR wc.course_code = '' OR tts.course_code = wc.course_code)`

	args := []interface{}{}
	conditions := []string{}
	if courseCode != "" {
		conditions = append(conditions, `(
			EXISTS (
				SELECT 1
				FROM learning_items li
				JOIN courses c ON c.id = li.course_id
				WHERE li.source_kind = 'word_card'
				  AND li.source_id = CAST(wc.id AS TEXT)
				  AND c.code = ?
			) OR (
				wc.course_code = ?
				AND NOT EXISTS (
					SELECT 1
					FROM learning_items li
					WHERE li.source_kind = 'word_card'
					  AND li.source_id = CAST(wc.id AS TEXT)
				)
			)
		) AND NOT (
			NULLIF(TRIM(wc.course_code), '') IS NOT NULL
			AND LOWER(wc.course_code) != LOWER(?)
			AND EXISTS (
				SELECT 1
				FROM learning_items li
				JOIN courses c ON c.id = li.course_id
				WHERE li.source_kind = 'word_card'
				  AND li.source_id = CAST(wc.id AS TEXT)
				  AND LOWER(c.code) = LOWER(?)
			)
			AND EXISTS (
				SELECT 1
				FROM learning_items li
				JOIN courses c ON c.id = li.course_id
				WHERE li.source_kind = 'word_card'
				  AND li.source_id = CAST(wc.id AS TEXT)
				  AND LOWER(c.code) = LOWER(wc.course_code)
			)
		)`)
		args = append(args, courseCode, courseCode, courseCode, courseCode)
	}

	// Filter by user if specified
	if filterUserID != nil {
		conditions = append(conditions, "wc.word IN (SELECT DISTINCT word FROM word_request_history WHERE user_id = ?)")
		args = append(args, *filterUserID)
	}

	// Filter by errors if specified
	if onlyWithErrors {
		conditions = append(conditions, "((wc.processing_error IS NOT NULL AND wc.processing_error != '') OR tts.state IN ('failed_retryable','failed_terminal'))")
	}

	// Filter by audio existence if specified
	if hasAudio != nil {
		if *hasAudio {
			conditions = append(conditions, "tts.state = 'ready' AND tts.audio_rel_path IS NOT NULL AND tts.audio_rel_path != ''")
		} else {
			conditions = append(conditions, "(tts.state IS NULL OR tts.state != 'ready' OR tts.audio_rel_path IS NULL OR tts.audio_rel_path = '')")
		}
	}

	// Filter: only words that have no training card with the given part of speech
	if missingTrainingPOS != "" {
		conditions = append(conditions, "wc.id NOT IN (SELECT word_card_id FROM training_cards WHERE pos = ?)")
		args = append(args, missingTrainingPOS)
	}

	// Filter by search query if specified (by word or translation) - case-insensitive
	if searchQuery != "" {
		searchLower := strings.ToLower(searchQuery)
		conditions = append(conditions, "(LOWER(wc.word) LIKE ? OR LOWER(wc.definition_ru) LIKE ?)")
		searchPattern := "%" + searchLower + "%"
		args = append(args, searchPattern, searchPattern)
	}

	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}

	var count int
	err := r.db.QueryRow(query, args...).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count word cards: %w", err)
	}

	return count, nil
}

// GetWordCardRequestingUsers gets user IDs who requested a specific word card
func (r *WordRepository) GetWordCardRequestingUsers(wordCardID int64) ([]int64, error) {
	// First get the word
	var word string
	err := r.db.QueryRow(`SELECT word FROM word_cards WHERE id = ?`, wordCardID).Scan(&word)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get word: %w", err)
	}

	return r.GetUserIDsByWord(word)
}

// DeleteWordCard deletes a word card by ID and all related data
// Explicitly deletes training_cards and user_cards to ensure cleanup even if CASCADE doesn't work
func (r *WordRepository) DeleteWordCard(wordCardID int64) error {
	// Get word before deletion for logging
	var word string
	err := r.db.QueryRow("SELECT word FROM word_cards WHERE id = ?", wordCardID).Scan(&word)
	if err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("word card not found")
		}
		return fmt.Errorf("failed to get word: %w", err)
	}

	// Step 1: Delete user_cards that reference training_cards for this word_card_id
	// This must be done first to avoid foreign key violations
	deleteUserCardsQuery := `DELETE FROM user_cards 
		WHERE training_card_id IN (
			SELECT id FROM training_cards WHERE word_card_id = ?
		)`
	userCardsResult, err := r.db.Exec(deleteUserCardsQuery, wordCardID)
	if err != nil {
		r.logger.Warn("failed to delete user cards", zap.Error(err), zap.Int64("word_card_id", wordCardID))
		// Continue with deletion even if this fails
	} else {
		userCardsAffected, _ := userCardsResult.RowsAffected()
		r.logger.Info("deleted user cards",
			zap.Int64("word_card_id", wordCardID),
			zap.Int64("user_cards_deleted", userCardsAffected),
		)
	}

	// Step 2: Delete training_cards for this word_card_id
	deleteTrainingCardsQuery := `DELETE FROM training_cards WHERE word_card_id = ?`
	trainingCardsResult, err := r.db.Exec(deleteTrainingCardsQuery, wordCardID)
	if err != nil {
		r.logger.Warn("failed to delete training cards", zap.Error(err), zap.Int64("word_card_id", wordCardID))
		// Continue with deletion even if this fails
	} else {
		trainingCardsAffected, _ := trainingCardsResult.RowsAffected()
		r.logger.Info("deleted training cards",
			zap.Int64("word_card_id", wordCardID),
			zap.Int64("training_cards_deleted", trainingCardsAffected),
		)
	}

	// Step 3: Delete the word card itself
	query := `DELETE FROM word_cards WHERE id = ?`
	result, err := r.db.Exec(query, wordCardID)
	if err != nil {
		return fmt.Errorf("failed to delete word card: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("word card not found")
	}

	r.logger.Info("deleted word card and all related data",
		zap.Int64("word_card_id", wordCardID),
		zap.String("word", word),
	)

	return nil
}
