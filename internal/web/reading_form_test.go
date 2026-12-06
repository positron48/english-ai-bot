package web

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"

	"tgbot-skeleton/internal/wordlookup"
)

func TestReadingWordLookupResolvesEitherHalfAndEnrollsOnlyLemma(t *testing.T) {
	r, db, user := setupReadingCoverageDB(t)
	ser := insertReadingWordCard(t, db, "ser", "es_ru")
	haber := insertReadingWordCard(t, db, "haber", "es_ru")
	if _, err := db.Exec(`INSERT INTO word_forms(form,word_card_id) VALUES('ha sido',?)`, haber); err != nil {
		t.Fatal(err)
	}
	for _, q := range []url.Values{
		{"lemma": {"ha"}, "before": {"ella"}, "after": {"sido amable"}},
		{"lemma": {"ser"}, "surface": {"sido"}, "before": {"ella ha"}},
		{"lemma": {"ha sido"}},
	} {
		q.Set("course_code", "es_ru")
		req := setUserIDInContext(httptest.NewRequest(http.MethodGet, "/api/reading/word-lookup?"+q.Encode(), nil), user)
		w := httptest.NewRecorder()
		r.handleReadingWordLookup(w, req)
		var data struct {
			Lemma string
			ID    int64 `json:"word_card_id"`
			Form  wordlookup.Form
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &data) != nil {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		if data.Lemma != "ser" || data.ID != ser || data.Form.Surface != "ha sido" || len(data.Form.Readings) != 1 || data.Form.Readings[0].Person != "3" || data.Form.Example == nil {
			t.Fatalf("bad card %+v", data)
		}
	}
	var total, aux int
	if err := db.QueryRow(`SELECT count(*),count(*) FILTER(WHERE tc.word_card_id=?) FROM user_cards uc JOIN training_cards tc ON tc.id=uc.training_card_id WHERE uc.user_id=?`, haber, user).Scan(&total, &aux); err != nil || total != 2 || aux != 0 {
		t.Fatalf("cards %d, auxiliary %d, error %v", total, aux, err)
	}
}

func TestProtectedFormsUsesCourseAliasesWithoutEnrolling(t *testing.T) {
	r, db, user := setupReadingCoverageDB(t)
	es := insertReadingWordCard(t, db, "ser", "es_ru")
	en := insertReadingWordCard(t, db, "ser", "en_ru")
	for _, row := range []struct {
		id int64
		s  string
	}{{es, "alias-es"}, {en, "alias-en"}, {en, "shared"}, {es, "shared"}} {
		if _, err := db.Exec(`INSERT INTO word_forms(form,word_card_id) VALUES(?,?)`, row.s, row.id); err != nil {
			t.Fatal(err)
		}
	}
	w := httptest.NewRecorder()
	r.handleReadingProtectedForms(w, setUserIDInContext(httptest.NewRequest("GET", "/api/reading/protected-forms?lemma=ser&course_code=es_ru", nil), user))
	var forms []string
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &forms) != nil || !slices.Contains(forms, "alias-es") || !slices.Contains(forms, "shared") || slices.Contains(forms, "alias-en") || !slices.Contains(forms, "ha sido") {
		t.Fatalf("wrong protection, status %d: %s", w.Code, w.Body.String())
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM user_cards WHERE user_id=?`, user).Scan(&count); err != nil || count != 0 {
		t.Fatalf("checking exclusions created cards: %d %v", count, err)
	}
}

func TestReadingWordLookupKnownFormWithoutVocabularyCard(t *testing.T) {
	r, db, user := setupReadingCoverageDB(t)
	for _, withWordCard := range []bool{false, true} {
		if withWordCard {
			if _, err := db.Exec(`INSERT INTO word_cards(word,definition,definition_ru,course_code) VALUES('ser','','быть','es_ru')`); err != nil {
				t.Fatal(err)
			}
		}
		w := httptest.NewRecorder()
		r.handleReadingWordLookup(w, setUserIDInContext(httptest.NewRequest("GET", "/api/reading/word-lookup?lemma=sido&before=ha&course_code=es_ru", nil), user))
		var data struct {
			FormOnly bool `json:"form_only"`
			Form     wordlookup.Form
			Lemma    string
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &data) != nil || !data.FormOnly || data.Form.Surface != "ha sido" || data.Lemma != "ser" {
			t.Fatalf("expected offline card, got %d %s", w.Code, w.Body.String())
		}
	}
}

func TestReadingLookupCallsGeneratorOnlyForUnknownWords(t *testing.T) {
	r, db, user := setupReadingCoverageDB(t)
	var calls []string
	r.wordService = &readingCoverageWordService{isSingle: true, onCourse: func(_ context.Context, _ *sql.DB, _ int64, word, course string) error {
		calls = append(calls, word)
		insertReadingWordCard(t, db, word, course)
		return nil
	}}
	for _, s := range []string{"ha sido", "ornitorrinquísimo", "ornitorrinquísimo"} {
		req := httptest.NewRequest("GET", "/api/reading/word-lookup?course_code=es_ru&lemma="+url.QueryEscape(s), nil)
		w := httptest.NewRecorder()
		r.handleReadingWordLookup(w, setUserIDInContext(req, user))
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", s, w.Code, w.Body.String())
		}
	}
	if !slices.Equal(calls, []string{"ornitorrinquísimo"}) {
		t.Fatalf("generator calls: %v", calls)
	}
}
