package web

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"tgbot-skeleton/internal/grammarbundle"
	"tgbot-skeleton/internal/readingbundle"
	"tgbot-skeleton/internal/readingsync"
	"tgbot-skeleton/internal/repository"
	"tgbot-skeleton/internal/wordlookup"

	"go.uber.org/zap"
)

type readingIndex struct {
	Version     string                     `json:"version"`
	GeneratedAt string                     `json:"generated_at"`
	Categories  map[string]readingCategory `json:"categories"`
	Texts       map[string]string          `json:"texts"`
}

type readingCategory struct {
	ID                string            `json:"id"`
	Title             string            `json:"title"`
	TitleTranslations map[string]string `json:"title_translations,omitempty"`
	Level             string            `json:"level"`
	Order             int               `json:"order"`
	TextIDs           []string          `json:"text_ids"`
}

type readingTextDoc struct {
	ID                string                 `json:"id"`
	CategoryID        string                 `json:"category_id"`
	Title             string                 `json:"title"`
	TitleTranslations map[string]string      `json:"title_translations,omitempty"`
	Level             string                 `json:"level"`
	TargetLanguage    string                 `json:"target_language"`
	CoverThumbRelPath string                 `json:"cover_thumb_rel_path,omitempty"`
	CoverHeroRelPath  string                 `json:"cover_hero_rel_path,omitempty"`
	CoverImagePrompt  string                 `json:"cover_image_prompt,omitempty"`
	ReadingPassage    map[string]interface{} `json:"reading_passage"`
}

// SyncReadingCatalogFromBundle loads reading content from the grammar bundle into the database.
func (r *Router) SyncReadingCatalogFromBundle(ctx context.Context) error {
	if r == nil || r.readingCatalogRepo == nil {
		return nil
	}
	return readingsync.SyncFromBundle(ctx, r.config, r.readingCatalogRepo, r.logger)
}

func docFromRepo(d *repository.ReadingTextDocument) *readingTextDoc {
	if d == nil {
		return nil
	}
	return &readingTextDoc{
		ID:                d.ID,
		CategoryID:        d.CategoryID,
		Title:             d.Title,
		TitleTranslations: d.TitleTranslations,
		Level:             d.Level,
		TargetLanguage:    d.TargetLanguage,
		CoverThumbRelPath: d.CoverThumbRelPath,
		CoverHeroRelPath:  d.CoverHeroRelPath,
		CoverImagePrompt:  d.CoverImagePrompt,
		ReadingPassage:    d.ReadingPassage,
	}
}

func snapshotToReadingIndex(snap *repository.ReadingCatalogSnapshot) *readingIndex {
	idx := &readingIndex{
		Version:     snap.Version,
		GeneratedAt: snap.GeneratedAt,
		Categories:  make(map[string]readingCategory, len(snap.Categories)),
		Texts:       make(map[string]string),
	}
	for id, c := range snap.Categories {
		idx.Categories[id] = readingCategory{
			ID:                c.CategoryID,
			Title:             c.Title,
			TitleTranslations: c.TitleTranslations,
			Level:             c.Level,
			Order:             c.Order,
			TextIDs:           append([]string(nil), c.TextIDs...),
		}
		for _, tid := range c.TextIDs {
			idx.Texts[tid] = ""
		}
	}
	return idx
}

func (r *Router) handleLearningReadingCategories(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID := getUserIDFromContext(req.Context())
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	idx, err := r.readReadingIndex()
	if err != nil {
		r.logger.Error("failed to read reading index", zap.Error(err))
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Show only categories for the selected course's target language (e.g. es_*).
	lang := grammarBundleForCourse(r.requestedCourseCodeForUser(req, userID))

	progressRepo := repository.NewReadingTextProgressRepository(r.db)

	type categoryResponse struct {
		CategoryID        string            `json:"category_id"`
		Title             string            `json:"title"`
		TitleTranslations map[string]string `json:"title_translations,omitempty"`
		Level             string            `json:"level"`
		Order             int               `json:"order"`
		TextCount         int               `json:"text_count"`
		ReadCount         int               `json:"read_count"`
	}
	out := make([]categoryResponse, 0, len(idx.Categories))
	for id, cat := range idx.Categories {
		// Category IDs are prefixed by target language (e.g. "es_daily_life").
		if lang != "" && !strings.HasPrefix(strings.ToLower(id), lang+"_") {
			continue
		}
		title := strings.TrimSpace(cat.Title)
		if title == "" {
			title = id
		}
		readCount, _ := progressRepo.CountReadInSet(userID, cat.TextIDs)
		out = append(out, categoryResponse{
			CategoryID:        id,
			Title:             title,
			TitleTranslations: cat.TitleTranslations,
			Level:             cat.Level,
			Order:             cat.Order,
			TextCount:         len(cat.TextIDs),
			ReadCount:         readCount,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Order == out[j].Order {
			return out[i].CategoryID < out[j].CategoryID
		}
		return out[i].Order < out[j].Order
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"categories": out})
}

func (r *Router) handleLearningReadingCategoryTexts(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID := getUserIDFromContext(req.Context())
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	path := strings.TrimPrefix(req.URL.Path, "/api/learning/reading/categories/")
	path = strings.Trim(path, "/")
	if !strings.HasSuffix(path, "/texts") {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	categoryID := strings.Trim(strings.TrimSuffix(path, "/texts"), "/")
	if categoryID == "" {
		http.Error(w, "category_id required", http.StatusBadRequest)
		return
	}

	idx, err := r.readReadingIndex()
	if err != nil {
		r.logger.Error("failed to read reading index", zap.Error(err))
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	cat, ok := idx.Categories[categoryID]
	if !ok {
		http.Error(w, "Category not found", http.StatusNotFound)
		return
	}

	lang := grammarBundleForCourse(r.requestedCourseCodeForUser(req, userID))

	q := req.URL.Query()
	archive := q.Get("archive") == "true"
	page := 1
	perPage := 20
	if v := q.Get("page"); v != "" {
		if n, err2 := fmt.Sscanf(v, "%d", &page); n != 1 || err2 != nil || page < 1 {
			page = 1
		}
	}
	if v := q.Get("per_page"); v != "" {
		if n, err2 := fmt.Sscanf(v, "%d", &perPage); n != 1 || err2 != nil || perPage < 1 {
			perPage = 20
		}
	}

	progressRepo := repository.NewReadingTextProgressRepository(r.db)
	type textResponse struct {
		TextID            string            `json:"text_id"`
		CategoryID        string            `json:"category_id"`
		Title             string            `json:"title"`
		TitleTranslations map[string]string `json:"title_translations,omitempty"`
		Level             string            `json:"level"`
		TargetLanguage    string            `json:"target_language"`
		CoverThumbRelPath string            `json:"cover_thumb_rel_path,omitempty"`
		CoverHeroRelPath  string            `json:"cover_hero_rel_path,omitempty"`
		IsRead            bool              `json:"is_read"`
	}
	all := make([]textResponse, 0, len(cat.TextIDs))
	for _, textID := range cat.TextIDs {
		doc, err := r.readReadingText(idx, textID)
		if err != nil {
			r.logger.Warn("failed to read reading text", zap.String("text_id", textID), zap.Error(err))
			continue
		}
		// Keep only texts for the selected course's target language.
		if lang != "" && doc.TargetLanguage != "" && !strings.EqualFold(doc.TargetLanguage, lang) {
			continue
		}
		progress, err := progressRepo.Get(userID, textID)
		if err != nil {
			r.logger.Warn("failed to get reading progress", zap.Int64("user_id", userID), zap.String("text_id", textID), zap.Error(err))
		}
		isRead := progress != nil
		if isRead != archive {
			continue
		}
		all = append(all, textResponse{
			TextID:            doc.ID,
			CategoryID:        doc.CategoryID,
			Title:             doc.Title,
			TitleTranslations: doc.TitleTranslations,
			Level:             doc.Level,
			TargetLanguage:    doc.TargetLanguage,
			CoverThumbRelPath: doc.CoverThumbRelPath,
			CoverHeroRelPath:  doc.CoverHeroRelPath,
			IsRead:            isRead,
		})
	}

	total := len(all)
	start := (page - 1) * perPage
	if start > total {
		start = total
	}
	end := start + perPage
	if end > total {
		end = total
	}
	out := all[start:end]

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"category": map[string]interface{}{
			"category_id":        categoryID,
			"title":              cat.Title,
			"title_translations": cat.TitleTranslations,
			"level":              cat.Level,
		},
		"texts":    out,
		"total":    total,
		"page":     page,
		"per_page": perPage,
	})
}

func (r *Router) handleLearningReadingTexts(w http.ResponseWriter, req *http.Request) {
	switch req.Method {
	case http.MethodGet:
		r.handleLearningReadingTextGet(w, req)
		return
	case http.MethodPost:
		r.handleLearningReadingTextMarkRead(w, req)
		return
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
}

func (r *Router) handleLearningReadingTextGet(w http.ResponseWriter, req *http.Request) {
	userID := getUserIDFromContext(req.Context())
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	textID, ok := readingTextIDFromPath(req.URL.Path, false)
	if !ok {
		http.Error(w, "text_id required", http.StatusBadRequest)
		return
	}

	idx, err := r.readReadingIndex()
	if err != nil {
		r.logger.Error("failed to read reading index", zap.Error(err))
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	doc, err := r.readReadingText(idx, textID)
	if err != nil {
		http.Error(w, "Text not found", http.StatusNotFound)
		return
	}

	block := map[string]interface{}{
		"id":    "reading_passage_" + textID,
		"type":  "reading_passage",
		"title": doc.Title,
		"reading_passage": func() map[string]interface{} {
			if doc.ReadingPassage == nil {
				return map[string]interface{}{}
			}
			return doc.ReadingPassage
		}(),
	}

	progressRepo := repository.NewReadingTextProgressRepository(r.db)
	progress, err := progressRepo.Get(userID, textID)
	if err != nil {
		r.logger.Warn("failed to get reading progress", zap.Int64("user_id", userID), zap.String("text_id", textID), zap.Error(err))
	}
	readingProgress := map[string]interface{}{"is_read": progress != nil}
	if progress != nil {
		readingProgress["read_at"] = progress.ReadAt.Format("2006-01-02T15:04:05Z")
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"text_id":              doc.ID,
		"category_id":          doc.CategoryID,
		"title":                doc.Title,
		"title_translations":   doc.TitleTranslations,
		"level":                doc.Level,
		"target_language":      doc.TargetLanguage,
		"cover_thumb_rel_path": doc.CoverThumbRelPath,
		"cover_hero_rel_path":  doc.CoverHeroRelPath,
		"cover_image_prompt":   doc.CoverImagePrompt,
		"block":                block,
		"reading_progress":     readingProgress,
	})
}

func (r *Router) handleLearningReadingTextMarkRead(w http.ResponseWriter, req *http.Request) {
	userID := getUserIDFromContext(req.Context())
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	textID, ok := readingTextIDFromPath(req.URL.Path, true)
	if !ok {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	progressRepo := repository.NewReadingTextProgressRepository(r.db)
	if err := progressRepo.MarkRead(userID, textID); err != nil {
		r.logger.Error("failed to mark reading text as read", zap.Int64("user_id", userID), zap.String("text_id", textID), zap.Error(err))
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	if r.linglowEventRepo != nil {
		if _, err := r.linglowEventRepo.RecordReadingCompleted(req.Context(), repository.ReadingCompletedInput{
			UserID:     userID,
			CourseCode: r.currentCourseCodeForUser(req.Context(), userID),
			ChapterID:  textID,
		}); err != nil {
			r.logger.Warn("failed to record linglow reading event", zap.Int64("user_id", userID), zap.String("text_id", textID), zap.Error(err))
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"text_id": textID,
	})
}

func readingTextIDFromPath(path string, expectMarkRead bool) (string, bool) {
	trimmed := strings.Trim(strings.TrimPrefix(path, "/api/learning/reading/texts/"), "/")
	if trimmed == "" {
		return "", false
	}
	if expectMarkRead {
		if !strings.HasSuffix(trimmed, "/mark-read") {
			return "", false
		}
		textID := strings.Trim(strings.TrimSuffix(trimmed, "/mark-read"), "/")
		return textID, textID != ""
	}
	if strings.Contains(trimmed, "/") {
		return "", false
	}
	return trimmed, true
}

func (r *Router) handleReadingWordLookup(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID := getUserIDFromContext(req.Context())
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	lemma := strings.TrimSpace(req.URL.Query().Get("lemma"))
	if lemma == "" {
		http.Error(w, "lemma required", http.StatusBadRequest)
		return
	}

	// Scope the lookup to the learner's selected course so Spanish words resolve/create
	// under es_ru (not the instance default course).
	courseCode := r.requestedCourseCodeForUser(req, userID)

	var canonicalLemma string
	var wordCardID int64
	var found bool
	var err error

	// Cyrillic: prefer an exact training-card native translation before LLM lemma resolve.
	if readingInputContainsCyrillic(lemma) {
		canonicalLemma, wordCardID, found, err = r.findReadingWordCardByNativeTranslation(lemma, courseCode)
		if err != nil {
			r.logger.Error("reading word lookup: failed native translation lookup", zap.String("lemma", lemma), zap.Error(err))
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
	}

	lookupLemma := lemma
	if !found && readingInputContainsCyrillic(lemma) {
		if ws := r.getReadingWordService(); ws != nil {
			if resolver, ok := ws.(readingNativeWordResolver); ok {
				resolved, resolveErr := resolver.ResolveNativeWordToTargetLemma(req.Context(), lemma, courseCode)
				if resolveErr != nil {
					r.logger.Warn("reading word lookup: native word resolve failed", zap.String("lemma", lemma), zap.Error(resolveErr))
				} else if strings.TrimSpace(resolved) != "" {
					lookupLemma = strings.TrimSpace(resolved)
				}
			}
		}
	}

	// Preserve the authored lemma as a fallback for older pre-tokenised passages.
	q := req.URL.Query()
	surface := strings.TrimSpace(q.Get("surface"))
	if surface == "" {
		surface = lemma
	}
	local := wordlookup.Match{}
	lang := courseCode
	if lang == "" {
		lang = r.defaultCourseCode()
	}
	if !readingInputContainsCyrillic(lemma) {
		local = wordlookup.Resolve(lang, surface, q.Get("before"), q.Get("after"), lemma)
		if local.Lemma != "" {
			lookupLemma = local.Lemma
		}
	}
	findCard := r.findReadingWordCardByInput
	if local.Lemma != "" {
		findCard = r.findReadingExactCard
	}
	if !found {
		canonicalLemma, wordCardID, found, err = findCard(lookupLemma, courseCode)
		if err != nil {
			r.logger.Error("reading word lookup: failed to resolve word card", zap.String("lemma", lemma), zap.Error(err))
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
	}
	if !found && local.Form != nil {
		writeLocalForm(w, local.Lemma, local.Form, "")
		return
	}
	if !found {
		if ws := r.getReadingWordService(); ws != nil && (ws.IsSingleWord(lookupLemma) || readingInputContainsCyrillic(lemma)) {
			// Reuse the same path as chat single-word lookup: DB + word_forms + LLM fallback,
			// but generate the card in the learner's course.
			if _, err := ws.GetWordDefinitionForCourse(req.Context(), userID, lookupLemma, courseCode); err != nil {
				r.logger.Warn("reading word lookup: word service fallback failed", zap.String("lemma", lookupLemma), zap.Error(err))
			}
			canonicalLemma, wordCardID, found, err = findCard(lookupLemma, courseCode)
			if err != nil {
				r.logger.Error("reading word lookup: failed to resolve word card after fallback", zap.String("lemma", lemma), zap.Error(err))
				http.Error(w, "Internal server error", http.StatusInternalServerError)
				return
			}
		}
		if !found {
			http.Error(w, "Word not found", http.StatusNotFound)
			return
		}
	}

	userWordKnowledgeRepo := repository.NewUserWordKnowledgeRepository(r.db, r.logger)
	isKnown, err := userWordKnowledgeRepo.IsKnown(userID, wordCardID)
	if err != nil {
		r.logger.Warn("reading word lookup: failed to check known status", zap.Int64("user_id", userID), zap.Int64("word_card_id", wordCardID), zap.Error(err))
	}
	if !isKnown {
		wordSetService := r.getWordSetServiceForCourse(courseCode)
		nativeHint := ""
		if readingInputContainsCyrillic(lemma) {
			nativeHint = strings.TrimSpace(lemma)
		}
		if local.Form != nil {
			err = wordSetService.EnsureUserCardsForWord(userID, wordCardID)
		} else {
			err = wordSetService.EnsureCardsForWordWithNativeHint(req.Context(), userID, wordCardID, nativeHint)
		}
		if err != nil {
			r.logger.Error("reading word lookup: failed to ensure cards", zap.Int64("user_id", userID), zap.Int64("word_card_id", wordCardID), zap.Error(err))
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
		// Clicking an unknown word adds it to learning → invalidate cached vocabulary counts.
		r.BumpUserCache(userID)
	}

	form := local.Form
	if form == nil && !readingInputContainsCyrillic(surface) && !strings.EqualFold(surface, canonicalLemma) {
		form = &wordlookup.Form{Surface: surface}
	}
	r.handleVocabWordCardsByID(w, req, userID, wordCardID, canonicalLemma, form)
}

type readingWordLookupService interface {
	IsSingleWord(text string) bool
	GetWordDefinition(ctx context.Context, userID int64, word string) (string, error)
	GetWordDefinitionForCourse(ctx context.Context, userID int64, word, courseCode string) (string, error)
}

type readingNativeWordResolver interface {
	ResolveNativeWordToTargetLemma(ctx context.Context, nativeWord, courseCode string) (string, error)
}

func readingInputContainsCyrillic(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Cyrillic, r) {
			return true
		}
	}
	return false
}

func (r *Router) getReadingWordService() readingWordLookupService {
	if r == nil || r.wordService == nil {
		return nil
	}
	ws, ok := r.wordService.(readingWordLookupService)
	if !ok {
		return nil
	}
	return ws
}

func (r *Router) findReadingExactCard(lemma, course string) (string, int64, bool, error) {
	var word string
	var id int64
	err := r.db.QueryRow(`SELECT word, id FROM word_cards WHERE LOWER(word)=LOWER(?) AND (? = '' OR LOWER(course_code)=LOWER(?)) ORDER BY id LIMIT 1`, lemma, course, course).Scan(&word, &id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, false, nil
	}
	return word, id, err == nil, err
}

func (r *Router) findReadingWordCardByInput(input, courseCode string) (string, int64, bool, error) {
	normalized := strings.TrimSpace(strings.ToLower(input))
	if normalized == "" {
		return "", 0, false, nil
	}
	courseCode = strings.TrimSpace(strings.ToLower(courseCode))

	if courseCode != "" {
		if lemma, id, found, err := r.findReadingWordCardByFormMapping(normalized, courseCode); found || err != nil {
			return lemma, id, found, err
		}
		var canonicalLemma string
		var wordCardID int64
		err := r.db.QueryRow(`SELECT word, id FROM word_cards WHERE LOWER(word) = LOWER(?) AND LOWER(course_code) = ?`, normalized, courseCode).Scan(&canonicalLemma, &wordCardID)
		if err == nil {
			return canonicalLemma, wordCardID, true, nil
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", 0, false, err
		}
		if lemma, id, found, err := r.findReadingWordCardByVerbSurface(normalized, courseCode); found || err != nil {
			return lemma, id, found, err
		}
		return "", 0, false, nil
	}

	if lemma, id, found, err := r.findReadingWordCardByFormMapping(normalized, ""); found || err != nil {
		return lemma, id, found, err
	}
	var canonicalLemma string
	var wordCardID int64
	err := r.db.QueryRow(`SELECT word, id FROM word_cards WHERE LOWER(word) = LOWER(?)`, normalized).Scan(&canonicalLemma, &wordCardID)
	if err == nil {
		return canonicalLemma, wordCardID, true, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		if lemma, id, found, err := r.findReadingWordCardByVerbSurface(normalized, ""); found || err != nil {
			return lemma, id, found, err
		}
		return "", 0, false, nil
	}
	return "", 0, false, err
}

func (r *Router) findReadingWordCardByNativeTranslation(nativeWord, courseCode string) (string, int64, bool, error) {
	if r == nil || r.db == nil {
		return "", 0, false, nil
	}
	repo := repository.NewTrainingCardRepository(r.db, r.logger)
	lemma, wordCardID, found, err := repo.LookupWordCardByExactNativeTranslation(nativeWord, courseCode)
	if err != nil {
		return "", 0, false, err
	}
	return lemma, wordCardID, found, nil
}

func (r *Router) findReadingWordCardByFormMapping(normalizedForm, courseCode string) (string, int64, bool, error) {
	var canonicalLemma string
	var wordCardID int64
	var err error
	if courseCode != "" {
		err = r.db.QueryRow(`
SELECT MIN(wc.word), MIN(wc.id)
FROM word_forms wf
JOIN word_cards wc ON wc.id = wf.word_card_id
WHERE LOWER(wf.form) = LOWER(?) AND LOWER(wc.course_code) = ?
HAVING COUNT(DISTINCT wc.id)=1`, normalizedForm, courseCode).Scan(&canonicalLemma, &wordCardID)
	} else {
		err = r.db.QueryRow(`
SELECT MIN(wc.word), MIN(wc.id)
FROM word_forms wf
JOIN word_cards wc ON wc.id = wf.word_card_id
WHERE LOWER(wf.form) = LOWER(?)
HAVING COUNT(DISTINCT wc.id)=1`, normalizedForm).Scan(&canonicalLemma, &wordCardID)
	}
	if err == nil {
		return canonicalLemma, wordCardID, true, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, false, nil
	}
	return "", 0, false, err
}

func (r *Router) findReadingWordCardByVerbSurface(normalizedForm, courseCode string) (string, int64, bool, error) {
	if r == nil || r.db == nil {
		return "", 0, false, nil
	}
	var canonicalLemma string
	var wordCardID int64
	var err error
	if courseCode != "" {
		err = r.db.QueryRow(`
SELECT wc.word, wc.id
FROM verb_forms_dict d
JOIN verb_lemmas vl ON vl.id = d.verb_lemma_id
JOIN word_verb_lemmas wvl ON wvl.verb_lemma_id = vl.id
JOIN word_cards wc ON wc.id = wvl.word_card_id
WHERE LOWER(d.surface_form) = LOWER(?) AND LOWER(wc.course_code) = ?
LIMIT 1`, normalizedForm, courseCode).Scan(&canonicalLemma, &wordCardID)
	} else {
		err = r.db.QueryRow(`
SELECT wc.word, wc.id
FROM verb_forms_dict d
JOIN verb_lemmas vl ON vl.id = d.verb_lemma_id
JOIN word_verb_lemmas wvl ON wvl.verb_lemma_id = vl.id
JOIN word_cards wc ON wc.id = wvl.word_card_id
WHERE LOWER(d.surface_form) = LOWER(?)
LIMIT 1`, normalizedForm).Scan(&canonicalLemma, &wordCardID)
	}
	if err == nil {
		return canonicalLemma, wordCardID, true, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, false, nil
	}
	return "", 0, false, err
}

// BootstrapReadingWordCards pre-creates reading vocabulary word cards after deploy/startup.
// It scans all reading tokens and ensures a word card exists (DB lookup -> word_forms -> LLM if missing).
func (r *Router) BootstrapReadingWordCards(ctx context.Context) {
	if r == nil || r.db == nil {
		return
	}
	if r.courseRepo != nil && r.courseRepo.HasMultipleActiveCourses(ctx) {
		r.logger.Info("reading bootstrap skipped for multi-course database")
		return
	}
	idx, err := r.readReadingIndex()
	if err != nil {
		r.logger.Warn("reading bootstrap: failed to read index", zap.Error(err))
		return
	}
	if len(idx.Texts) == 0 {
		return
	}

	wordSetService := r.getWordSetService()
	ws := r.getReadingWordService()
	seen := make(map[string]struct{}, 1024)
	total := 0
	created := 0

	for textID := range idx.Texts {
		select {
		case <-ctx.Done():
			r.logger.Info("reading bootstrap stopped by context", zap.Int("processed_tokens", total), zap.Int("created_cards", created))
			return
		default:
		}
		doc, err := r.readReadingText(idx, textID)
		if err != nil {
			r.logger.Warn("reading bootstrap: failed to read text", zap.String("text_id", textID), zap.Error(err))
			continue
		}
		for _, token := range readingBootstrapTokens(doc) {
			n := strings.ToLower(strings.TrimSpace(token))
			if n == "" {
				continue
			}
			if _, ok := seen[n]; ok {
				continue
			}
			seen[n] = struct{}{}
			total++

			if _, _, found, err := r.findReadingWordCardByInput(n, ""); err == nil && found {
				continue
			}
			if ws != nil && !ws.IsSingleWord(n) {
				continue
			}
			if _, err := wordSetService.EnsureWordCardExists(ctx, n); err != nil {
				r.logger.Warn("reading bootstrap: failed to ensure word card", zap.String("token", n), zap.Error(err))
				continue
			}
			created++
		}
	}

	r.logger.Info("reading bootstrap completed",
		zap.Int("unique_tokens", total),
		zap.Int("created_cards", created),
	)
}

func readingBootstrapTokens(doc *readingTextDoc) []string {
	out := make([]string, 0, 64)
	if doc == nil || doc.ReadingPassage == nil {
		return out
	}
	segs, ok := doc.ReadingPassage["segments"].([]interface{})
	if !ok {
		return out
	}
	for _, segRaw := range segs {
		seg, ok := segRaw.(map[string]interface{})
		if !ok {
			continue
		}
		tokens, ok := seg["tokens"].([]interface{})
		if !ok {
			continue
		}
		for _, tokenRaw := range tokens {
			tok, ok := tokenRaw.(map[string]interface{})
			if !ok {
				continue
			}
			clickable, _ := tok["clickable"].(bool)
			if !clickable {
				continue
			}
			if lemma, _ := tok["lemma"].(string); strings.TrimSpace(lemma) != "" {
				out = append(out, lemma)
			}
			if surface, _ := tok["surface"].(string); strings.TrimSpace(surface) != "" {
				out = append(out, surface)
			}
		}
	}
	return out
}

func (r *Router) handleLearningReadingAudio(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	audioPath := strings.TrimSpace(req.URL.Query().Get("path"))
	if audioPath == "" {
		http.Error(w, "path required", http.StatusBadRequest)
		return
	}
	if strings.Contains(audioPath, "..") || strings.HasPrefix(audioPath, "/") {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}
	audioPath = filepath.Clean(audioPath)
	var bundleFS fs.FS
	var err error
	if courseCode := strings.TrimSpace(req.URL.Query().Get("course_code")); courseCode != "" {
		bundleID := grammarBundleForCourse(courseCode)
		bundleFS, err = grammarbundle.BundleFS(bundleID)
	}
	if bundleFS == nil {
		bundleFS, err = readingbundle.BundleFS(r.config)
	}
	if err != nil {
		r.logger.Error("failed to select grammar bundle filesystem", zap.Error(err))
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	data, err := fs.ReadFile(bundleFS, audioPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			http.Error(w, "Not found", http.StatusNotFound)
			return
		}
		r.logger.Error("failed to read grammar audio asset", zap.String("path", audioPath), zap.Error(err))
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(data)
}

func (r *Router) handleLearningReadingImage(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	imagePath := strings.TrimSpace(req.URL.Query().Get("path"))
	if imagePath == "" {
		http.Error(w, "path required", http.StatusBadRequest)
		return
	}
	if strings.Contains(imagePath, "..") || strings.HasPrefix(imagePath, "/") {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}
	imagePath = filepath.Clean(imagePath)
	var bundleFS fs.FS
	var err error
	if courseCode := strings.TrimSpace(req.URL.Query().Get("course_code")); courseCode != "" {
		bundleID := grammarBundleForCourse(courseCode)
		bundleFS, err = grammarbundle.BundleFS(bundleID)
	}
	if bundleFS == nil {
		bundleFS, err = readingbundle.BundleFS(r.config)
	}
	if err != nil {
		r.logger.Error("failed to select grammar bundle filesystem", zap.Error(err))
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	data, err := fs.ReadFile(bundleFS, imagePath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			http.Error(w, "Not found", http.StatusNotFound)
			return
		}
		r.logger.Error("failed to read reading image asset", zap.String("path", imagePath), zap.Error(err))
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	contentType := "application/octet-stream"
	switch strings.ToLower(filepath.Ext(imagePath)) {
	case ".webp":
		contentType = "image/webp"
	case ".png":
		contentType = "image/png"
	case ".jpg", ".jpeg":
		contentType = "image/jpeg"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(data)
}

func (r *Router) readReadingText(idx *readingIndex, textID string) (*readingTextDoc, error) {
	if r.readingCatalogRepo != nil {
		doc, ok, err := r.readingCatalogRepo.GetTextDocument(textID)
		if err != nil {
			return nil, err
		}
		if ok {
			return docFromRepo(doc), nil
		}
	}
	if idx == nil {
		return nil, fmt.Errorf("text not found: %s", textID)
	}
	relPath, ok := idx.Texts[textID]
	if !ok {
		return nil, fmt.Errorf("text not found: %s", textID)
	}
	if strings.TrimSpace(relPath) == "" {
		return nil, fmt.Errorf("text not found: %s", textID)
	}
	if strings.Contains(relPath, "..") || strings.HasPrefix(relPath, "/") {
		return nil, fmt.Errorf("invalid reading text path")
	}
	bundleFS, err := readingbundle.BundleFS(r.config)
	if err != nil {
		return nil, err
	}
	data, err := fs.ReadFile(bundleFS, filepath.Join("reading", filepath.Clean(relPath)))
	if err != nil {
		return nil, err
	}
	var doc readingTextDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if strings.TrimSpace(doc.ID) == "" {
		doc.ID = textID
	}
	return &doc, nil
}

func (r *Router) readReadingIndex() (*readingIndex, error) {
	if r.readingCatalogRepo != nil {
		n, err := r.readingCatalogRepo.CountCategories()
		if err != nil {
			r.logger.Warn("reading index: db category count failed, falling back to bundle", zap.Error(err))
		} else if n > 0 {
			snap, err := r.readingCatalogRepo.LoadSnapshot()
			if err != nil {
				r.logger.Warn("reading index: db snapshot failed, falling back to bundle", zap.Error(err))
			} else {
				return snapshotToReadingIndex(snap), nil
			}
		}
	}
	return r.readReadingIndexFromBundleFS()
}

func (r *Router) readReadingIndexFromBundleFS() (*readingIndex, error) {
	bundleFS, err := readingbundle.BundleFS(r.config)
	if err != nil {
		return nil, err
	}
	data, err := fs.ReadFile(bundleFS, "reading/index.json")
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return &readingIndex{
				Version:     "1.0.0",
				GeneratedAt: "",
				Categories:  map[string]readingCategory{},
				Texts:       map[string]string{},
			}, nil
		}
		return nil, fmt.Errorf("read reading/index.json: %w", err)
	}
	var idx readingIndex
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, fmt.Errorf("parse reading/index.json: %w", err)
	}
	if idx.Categories == nil {
		idx.Categories = map[string]readingCategory{}
	}
	if idx.Texts == nil {
		idx.Texts = map[string]string{}
	}
	return &idx, nil
}

// handleReadingProtectedForms is a read-only lookup for training hints. It never
// generates a card or enrolls the learner when an example is rendered.
func (r *Router) handleReadingProtectedForms(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID := getUserIDFromContext(req.Context())
	if userID == 0 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	lemma := strings.TrimSpace(req.URL.Query().Get("lemma"))
	if lemma == "" {
		http.Error(w, "lemma required", http.StatusBadRequest)
		return
	}
	course := r.requestedCourseCodeForUser(req, userID)
	lang := course
	if lang == "" {
		lang = r.defaultCourseCode()
	}
	forms := wordlookup.ProtectedForms(lang, lemma)
	if len(forms) == 1 {
		card, err := repository.NewWordRepository(r.db, r.logger).GetWordCardByLemmaForCourse(forms[0], course)
		if err != nil {
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
		if card != nil {
			forms = append(forms, wordlookup.ProtectedCardForms(lang, card)...)
		}
	}
	rows, err := r.db.QueryContext(req.Context(), `SELECT wf.form FROM word_forms wf JOIN word_cards wc ON wc.id=wf.word_card_id
		WHERE LOWER(wc.word)=LOWER(?) AND (?='' OR LOWER(wc.course_code)=LOWER(?))
		UNION SELECT f.surface_form FROM verb_forms_dict f JOIN verb_lemmas v ON v.id=f.verb_lemma_id
		WHERE v.lemma=LOWER(?) AND v.language=?`, forms[0], course, course, forms[0], repository.GrammarBundleIDForCourse(lang))
	if err != nil {
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
		forms = append(forms, s)
	}
	if rows.Err() != nil {
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if text := req.URL.Query().Get("text"); text != "" {
		forms = wordlookup.ProtectedInText(lang, text, forms)
	}
	json.NewEncoder(w).Encode(forms)
}
