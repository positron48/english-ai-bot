package repository

import (
	"testing"
	"time"

	"tgbot-skeleton/internal/testutil"

	"go.uber.org/zap"
)

func TestReminderStatsByCourseAndLocalWeek(t *testing.T) {
	db := testutil.SetupTestDB(t)
	user, err := NewUserRepository(db, zap.NewNop()).GetOrCreateUser(177150)
	if err != nil {
		t.Fatal(err)
	}
	loc, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		t.Fatal(err)
	}
	// A Spanish week including the autumn clock change is longer than 168 hours.
	today := time.Date(2026, 10, 28, 0, 0, 0, 0, loc)
	week := today.AddDate(0, 0, -7)
	addCard := func(course string) int64 {
		t.Helper()
		var id int64
		err := db.QueryRow(`
			WITH w AS (
				INSERT INTO word_cards (word, definition, course_code) VALUES (?, 'test', ?) RETURNING id
			), c AS (
				INSERT INTO training_cards (word_card_id, word_en, word_ru, meaning_en)
				SELECT id, 'test', 'тест', 'test' FROM w RETURNING id
			)
			INSERT INTO user_cards (user_id, training_card_id, direction)
			SELECT ?, id, 'en_to_ru' FROM c RETURNING id`, "reminder-"+course, course, user.ID).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	es, en := addCard("es_ru"), addCard("en_ru")
	answer := func(card int64, at *time.Time, correct any) {
		t.Helper()
		_, err := db.Exec(`INSERT INTO review_events (user_id,user_card_id,direction,answered_at,is_correct)
			VALUES (?,?,'en_to_ru',?,?)`, user.ID, card, at, correct)
		if err != nil {
			t.Fatal(err)
		}
	}
	previous := week.Add(-time.Second)
	outside := today.AddDate(0, 0, -14).Add(-time.Second)
	answer(es, &week, 1)
	answer(es, &week, 0) // Two answers on the same word.
	answer(es, &previous, 1)
	answer(es, &outside, 0)
	answer(es, &today, 0)
	answer(es, nil, 0)
	answer(es, &week, nil)
	answer(en, &week, 1)
	for _, language := range []string{"en", "es"} {
		textID := "reminder-fixture-" + language
		if _, err := db.Exec(`INSERT INTO reading_texts (text_id,category_id,title,level,target_language,reading_passage)
			VALUES (?, 'test','test','A1',?,'{}')`, textID, language); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := db.Exec(`DELETE FROM reading_texts WHERE text_id = ?`, textID); err != nil {
				t.Error(err)
			}
		})
		if _, err := db.Exec(`INSERT INTO reading_text_progress (user_id, chapter_id, read_at)
			VALUES (?,?,?)`, user.ID, textID, week); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSessionRepository(db, zap.NewNop())
	for code, want := range map[string]ReminderStats{
		"es_ru": {Answers: 2, Correct: 1, Words: 1, PreviousAnswers: 1, PreviousCorrect: 1, TextsRead: 1, ReadingCategories: 1, LastText: "test", LowestReadingLevel: "A1", HighestReadingLevel: "A1"},
		"en_ru": {Answers: 1, Correct: 1, Words: 1, TextsRead: 1, ReadingCategories: 1, LastText: "test", LowestReadingLevel: "A1", HighestReadingLevel: "A1"},
		"":      {Answers: 3, Correct: 2, Words: 2, PreviousAnswers: 1, PreviousCorrect: 1, TextsRead: 2, ReadingCategories: 1, LastText: "test", LowestReadingLevel: "A1", HighestReadingLevel: "A1"},
	} {
		got, err := repo.GetReminderStats(user.ID, code, code, today.Add(19*time.Hour))
		if err != nil || got != want {
			t.Fatalf("%q: got %+v, want %+v, err %v", code, got, want, err)
		}
	}
}

func TestReminderStatsCourseActivities(t *testing.T) {
	db := testutil.SetupTestDB(t)
	log := zap.NewNop()
	user, err := NewUserRepository(db, log).GetOrCreateUser(177151)
	if err != nil {
		t.Fatal(err)
	}
	courses := NewCourseRepository(db, log)
	es, err := courses.SelectCurrentCourse(t.Context(), user.ID, "es_ru")
	if err != nil {
		t.Fatal(err)
	}
	en, err := courses.SelectCurrentCourse(t.Context(), user.ID, "en_ru")
	if err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	day := time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC)
	last := day.AddDate(0, 0, -1)
	earlier := day.AddDate(0, 0, -2)
	uid, course := user.ID, es.UserCourse.ID
	exec(`INSERT INTO grammar_attempts(user_id,language,course_id,chapter_id,theory_block_id,question_id,is_correct,answered_at)
		VALUES (?,'es','es','uno','b','q',false,?), (?,'es','es','uno','b','q',true,?),
		       (?,'es','es','dos','b','q',false,?), (?,'en','en','one','b','q',true,?)`,
		uid, earlier, uid, last, uid, last, uid, last)
	exec(`INSERT INTO exercise_attempts(user_course_id, mode, answered_at, is_correct) VALUES
		(?,'grammar_test',?,true), (?,'grammar_test',?,false), (?,'grammar_training',?,true), (?,'grammar_test',?,true)`,
		course, last, course, last, course, last, en.UserCourse.ID, last)
	exec(`INSERT INTO daily_course_stats(user_course_id,local_date,active_seconds)
		VALUES (?,?,659), (?,?,902), (?,?,600), (?,?,9999), (?,?,8000)`,
		course, last.Format(time.DateOnly), course, earlier.Format(time.DateOnly), course, day.AddDate(0, 0, -8).Format(time.DateOnly),
		en.UserCourse.ID, last.Format(time.DateOnly), course, day.Format(time.DateOnly))
	exec(`INSERT INTO mode_daily_stats(user_course_id,local_date,mode,active_seconds) VALUES (?,?,'chat',600)`,
		course, last.Format(time.DateOnly))
	exec(`INSERT INTO learning_events(user_course_id,event_type,event_time)
		VALUES (?,'chat_message_sent',?), (?,'chat_message_sent',?), (?,'chat_message_sent',?),
		       (?,'chat_message_sent',?), (?,'grammar_test_submitted',?), (?,'chat_message_sent',?)`,
		course, last, course, earlier, course, last, course, day.AddDate(0, 0, -20), course, last, en.UserCourse.ID, last)
	exec(`WITH scenario AS (
		INSERT INTO conversation_scenarios(course_id, code, place_type, cefr_level, title, npc_name, npc_persona, scene_setup)
		SELECT id,'reminder','cafe','A2','En el café','Mar','barista','cafe' FROM courses WHERE code='es_ru' RETURNING id
	), session AS (
		INSERT INTO conversation_sessions(user_course_id, scenario_id) SELECT ?,id FROM scenario RETURNING id
	)
	INSERT INTO conversation_messages(session_id,seq,role,content,created_at)
	SELECT id,n,CASE WHEN n=3 THEN 'assistant' ELSE 'user' END,'hola',? FROM session,generate_series(1,3) n`, course, last)
	const taskID = "reminder-stats-speaking"
	exec(`INSERT INTO speaking_tasks (task_id,category_id,title,level,task_type,target_language,task_json)
		VALUES (?,'test','Speaking test','A1','repeat','es','{}')`, taskID)
	t.Cleanup(func() {
		exec(`DELETE FROM speaking_tasks WHERE task_id = ?`, taskID)
	})
	exec(`WITH session AS (INSERT INTO speaking_sessions(user_id,category_id,task_ids) VALUES (?,'test','[]') RETURNING id)
		INSERT INTO speaking_attempts(user_id,session_id,task_id,attempt_no,is_acceptable,created_at)
		SELECT ?,id,?,n,n=2,? FROM session,generate_series(1,2) n`, uid, uid, taskID, last)
	exec(`WITH s AS (INSERT INTO sentence_sets(user_id,course_code,generation_date) VALUES (?,'es_ru',?) RETURNING id)
		INSERT INTO sentence_items(set_id,position,prompt_ru,reference_es,attempted_at,outcome)
		SELECT id,n,'кот','gato',?,CASE WHEN n=1 THEN 'star' ELSE 'passed' END FROM s,generate_series(1,2) n`,
		uid, last.Format(time.DateOnly), last)
	exec(`INSERT INTO daily_journeys(id,user_course_id,journey_date,day_timezone,status,algorithm_version,completed_at)
		VALUES ('reminder',?,?,'UTC','completed',1,?)`, course, last.Format(time.DateOnly), last)
	const lemma = "reminder-stats-verb"
	exec(`WITH w AS (INSERT INTO word_cards(word,definition,course_code) VALUES (?,'test','es_ru') RETURNING id),
		l AS (INSERT INTO verb_lemmas(lemma,language) VALUES (?,'es') RETURNING id),
		f AS (INSERT INTO verb_forms_dict(verb_lemma_id,mood,tense,person,number,surface_form)
		      SELECT id,'ind','present','1','sg','pruebo' FROM l RETURNING id),
		c AS (INSERT INTO verb_training_cards(word_card_id,verb_form_dict_id,card_type,prompt_json,answer_json)
		      SELECT w.id,f.id,'produce','{}','{}' FROM w,f RETURNING id),
		u AS (INSERT INTO user_verb_cards(user_id,verb_training_card_id) SELECT ?,id FROM c RETURNING id)
		INSERT INTO verb_review_events(user_id,user_verb_card_id,answered_at,is_correct,quality)
		SELECT ?,id,?,1,4 FROM u, generate_series(1,2)`, lemma, lemma, uid, uid, last)
	t.Cleanup(func() {
		exec(`DELETE FROM verb_lemmas WHERE lemma = ? AND language = 'es'`, lemma)
	})
	got, err := NewSessionRepository(db, log).GetReminderStats(uid, "es_ru", "es_ru", day)
	want := ReminderStats{GrammarAnswers: 3, GrammarCorrect: 1, GrammarFixed: 1, GrammarChapters: 2, TestsPassed: 1,
		ChatMessages: 3, HadEarlierChat: true, LongestDialogue: 2, Scenarios: 1, LongestScene: "En el café",
		Minutes: 26, PreviousMinutes: 10, PeakMinutes: 15, TimedDays: 2, PeakWeekday: 1,
		VoiceTasks: 1, VoiceRetriesPassed: 1, Sentences: 2, CleanSentences: 1, Journeys: 1,
		VerbForms: 1, DifferentVerbs: 1, SingleVerb: lemma}
	if err != nil || got != want {
		t.Fatalf("got %+v, want %+v, err %v", got, want, err)
	}
}
