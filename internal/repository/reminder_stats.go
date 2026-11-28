package repository

import "time"

// ReminderStats compares the last two complete seven-day periods in the learner's timezone.
type ReminderStats struct {
	Answers, Correct, Words, PreviousAnswers, PreviousCorrect                  int
	GrammarAnswers, GrammarCorrect, GrammarFixed, GrammarChapters, TestsPassed int
	TextsRead, ReadingCategories                                               int
	LastText, LowestReadingLevel, HighestReadingLevel                          string
	ChatMessages, PreviousChatMessages, LongestDialogue, Scenarios             int
	LongestScene                                                               string
	HadEarlierChat                                                             bool
	Minutes, PreviousMinutes, PeakMinutes, TimedDays, PeakWeekday              int
	Journeys                                                                   int
	VoiceTasks, VoiceRetriesPassed                                             int
	Sentences, CleanSentences                                                  int
	VerbForms, DifferentVerbs                                                  int
	SingleVerb                                                                 string
}

func reminderMidnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// A reminder about either course is redundant once the learner has practised today.
func (r *SessionRepository) HasReminderActivityToday(userID int64, now time.Time) (bool, error) {
	day := reminderMidnight(now)
	const query = `
		WITH enrolled AS (SELECT id FROM user_courses WHERE user_id = $1)
		SELECT EXISTS (SELECT 1 FROM training_sessions WHERE user_id = $1 AND started_at >= $2 AND started_at < $3)
		    OR EXISTS (SELECT 1 FROM review_events WHERE user_id = $1 AND answered_at >= $2 AND answered_at < $3)
		    OR EXISTS (SELECT 1 FROM grammar_attempts WHERE user_id = $1 AND answered_at >= $2 AND answered_at < $3)
		    OR EXISTS (SELECT 1 FROM reading_text_progress WHERE user_id = $1 AND read_at >= $2 AND read_at < $3)
		    OR EXISTS (SELECT 1 FROM verb_review_events WHERE user_id = $1 AND answered_at >= $2 AND answered_at < $3)
		    OR EXISTS (SELECT 1 FROM speaking_attempts WHERE user_id = $1 AND created_at >= $2 AND created_at < $3)
		    OR EXISTS (SELECT 1 FROM sentence_items i JOIN sentence_sets s ON s.id = i.set_id WHERE s.user_id = $1
		                AND i.attempted_at >= $2 AND i.attempted_at < $3)
		    OR EXISTS (SELECT 1 FROM exercise_attempts WHERE user_course_id IN (SELECT id FROM enrolled)
		                AND answered_at >= $2 AND answered_at < $3)
		    OR EXISTS (SELECT 1 FROM learning_events WHERE user_course_id IN (SELECT id FROM enrolled)
		                AND event_type = 'chat_message_sent' AND event_time >= $2 AND event_time < $3)
		    OR EXISTS (SELECT 1 FROM daily_course_stats WHERE user_course_id IN (SELECT id FROM enrolled)
		                AND local_date = $4 AND active_seconds > 0)
		    OR EXISTS (SELECT 1 FROM daily_journeys WHERE user_course_id IN (SELECT id FROM enrolled)
		                AND completed_at >= $2 AND completed_at < $3)`
	var active bool
	err := r.db.QueryRow(query, userID, day, day.AddDate(0, 0, 1), day.Format(time.DateOnly)).Scan(&active)
	return active, err
}

// cardCourse stays empty on legacy single-course installations with untagged word cards.
func (r *SessionRepository) GetReminderStats(userID int64, courseCode, cardCourse string, today time.Time) (ReminderStats, error) {
	day := reminderMidnight(today)
	week, previous := day.AddDate(0, 0, -7), day.AddDate(0, 0, -14)
	const query = `
		WITH enrolled AS (
			SELECT uc.id FROM user_courses uc JOIN courses c ON c.id = uc.course_id
			WHERE uc.user_id = $1 AND ($2 = '' OR c.code = $2)
		), reviews AS (
			SELECT re.answered_at >= $4 AS recent, re.is_correct, wc.id AS word_id
			FROM review_events re
			JOIN user_cards uc ON uc.id = re.user_card_id AND uc.user_id = re.user_id
			JOIN training_cards tc ON tc.id = uc.training_card_id
			JOIN word_cards wc ON wc.id = tc.word_card_id
			WHERE re.user_id = $1 AND re.answered_at >= $3 AND re.answered_at < $5 AND re.is_correct IN (0, 1)
			  AND ($9 = '' OR COALESCE(NULLIF(wc.course_code, ''), NULLIF(tc.course_code, ''),
			                          NULLIF(uc.course_code, ''), re.course_code) = $9)
		), words AS (
			SELECT COUNT(*) FILTER (WHERE recent), COUNT(*) FILTER (WHERE recent AND is_correct = 1),
			       COUNT(DISTINCT word_id) FILTER (WHERE recent), COUNT(*) FILTER (WHERE NOT recent),
			       COUNT(*) FILTER (WHERE NOT recent AND is_correct = 1) FROM reviews
		), questions AS (
			SELECT language, course_id, chapter_id, theory_block_id, question_id,
			       COUNT(*) AS answers, COUNT(*) FILTER (WHERE is_correct) AS correct,
			       MAX(answered_at) FILTER (WHERE is_correct) > MAX(answered_at) FILTER (WHERE NOT is_correct) AS fixed
			FROM grammar_attempts
			WHERE user_id = $1 AND ($2 = '' OR language = split_part($2, '_', 1))
			  AND answered_at >= $4 AND answered_at < $5
			GROUP BY language, course_id, chapter_id, theory_block_id, question_id
		), grammar AS (
			SELECT COALESCE(SUM(answers), 0), COALESCE(SUM(correct), 0), COUNT(*) FILTER (WHERE fixed),
			       COUNT(DISTINCT (language, course_id, chapter_id)) FROM questions
		), reading AS (
			SELECT COUNT(*), COUNT(DISTINCT NULLIF(t.category_id, '')),
			       COALESCE((array_agg(t.title ORDER BY p.read_at DESC, t.text_id))[1], ''),
			       COALESCE(MIN(t.level) FILTER (WHERE t.level IN ('A0','A1','A2','B1','B2','C1','C2')), ''),
			       COALESCE(MAX(t.level) FILTER (WHERE t.level IN ('A0','A1','A2','B1','B2','C1','C2')), '')
			FROM reading_text_progress p JOIN reading_texts t ON t.text_id = p.chapter_id
			WHERE p.user_id = $1 AND p.read_at >= $4 AND p.read_at < $5
			  AND ($2 = '' OR t.target_language = split_part($2, '_', 1))
		), voice_tasks AS (
			SELECT a.session_id, a.task_id,
			       MAX(a.attempt_no) FILTER (WHERE a.is_acceptable) > MIN(a.attempt_no) FILTER (WHERE NOT a.is_acceptable) AS corrected
			FROM speaking_attempts a JOIN speaking_tasks t ON t.task_id = a.task_id
			WHERE a.user_id = $1 AND ($2 = '' OR t.target_language = split_part($2, '_', 1))
			  AND a.created_at >= $4 AND a.created_at < $5 GROUP BY a.session_id, a.task_id
		), voice AS (
			SELECT COUNT(DISTINCT task_id), COUNT(DISTINCT task_id) FILTER (WHERE corrected) FROM voice_tasks
		), writing AS (
			SELECT COUNT(*), COUNT(*) FILTER (WHERE i.outcome = 'star')
			FROM sentence_items i JOIN sentence_sets s ON s.id = i.set_id
			WHERE s.user_id = $1 AND ($2 = '' OR s.course_code = $2)
			  AND i.attempted_at >= $4 AND i.attempted_at < $5
		), verbs AS (
			SELECT COUNT(DISTINCT f.id), COUNT(DISTINCT l.id),
			       CASE WHEN COUNT(DISTINCT l.id) = 1 THEN MIN(l.lemma) ELSE '' END
			FROM verb_review_events e JOIN user_verb_cards u ON u.id = e.user_verb_card_id
			JOIN verb_training_cards c ON c.id = u.verb_training_card_id
			JOIN verb_forms_dict f ON f.id = c.verb_form_dict_id JOIN verb_lemmas l ON l.id = f.verb_lemma_id
			WHERE e.user_id = $1 AND ($2 = '' OR l.language = split_part($2, '_', 1))
			  AND e.answered_at >= $4 AND e.answered_at < $5
		), chat(recent, previous) AS (
			SELECT COUNT(*) FILTER (WHERE event_time >= $4), COUNT(*) FILTER (WHERE event_time < $4)
			FROM learning_events WHERE user_course_id IN (SELECT id FROM enrolled)
			  AND event_type = 'chat_message_sent' AND event_time >= $3 AND event_time < $5
		), dialogues AS (
			SELECT s.scenario_id, s.id AS session_id, COUNT(*) AS replies
			FROM conversation_sessions s JOIN conversation_messages m ON m.session_id = s.id
			WHERE s.user_course_id IN (SELECT id FROM enrolled) AND m.role = 'user'
			  AND m.created_at >= $4 AND m.created_at < $5 GROUP BY s.id, s.scenario_id
		), dialogue_stats AS (
			SELECT COALESCE(MAX(replies), 0), COUNT(DISTINCT d.scenario_id),
			       COALESCE((array_agg(s.title ORDER BY replies DESC, d.session_id DESC))[1], '')
			FROM dialogues d JOIN conversation_scenarios s ON s.id = d.scenario_id
		), days AS (
			SELECT local_date, SUM(active_seconds) AS seconds FROM daily_course_stats
			WHERE user_course_id IN (SELECT id FROM enrolled) AND local_date >= $6 AND local_date < $8
			  AND active_seconds > 0 GROUP BY local_date
		), practice_time AS (
			SELECT FLOOR(COALESCE(SUM(seconds) FILTER (WHERE local_date >= $7), 0) / 60)::int,
			       FLOOR(COALESCE(SUM(seconds) FILTER (WHERE local_date < $7), 0) / 60)::int,
			       FLOOR(COALESCE(MAX(seconds) FILTER (WHERE local_date >= $7), 0) / 60)::int,
			       COUNT(*) FILTER (WHERE local_date >= $7),
			       COALESCE((array_agg(EXTRACT(ISODOW FROM local_date)::int ORDER BY seconds DESC, local_date DESC)
			         FILTER (WHERE local_date >= $7))[1], 0) FROM days
		)
		SELECT words.*, grammar.*,
		       (SELECT COUNT(DISTINCT (user_course_id, prompt_json->>'scope_type', COALESCE(NULLIF(prompt_json->>'scope_id',''), id::text)))
		        FROM exercise_attempts WHERE user_course_id IN (SELECT id FROM enrolled)
		        AND mode = 'grammar_test' AND is_correct AND answered_at >= $4 AND answered_at < $5),
		       reading.*, chat.*,
		       CASE WHEN chat.recent >= 3 AND chat.previous = 0 THEN EXISTS (
		           SELECT 1 FROM learning_events WHERE user_course_id IN (SELECT id FROM enrolled)
		             AND event_type = 'chat_message_sent' AND event_time < $3) ELSE false END,
		       dialogue_stats.*, practice_time.*, voice.*, writing.*, verbs.*,
		       (SELECT COUNT(*) FROM daily_journeys WHERE user_course_id IN (SELECT id FROM enrolled)
		        AND status = 'completed' AND completed_at >= $4 AND completed_at < $5)
		FROM words, grammar, reading, chat, dialogue_stats, practice_time, voice, writing, verbs`
	var s ReminderStats
	err := r.db.QueryRow(query, userID, courseCode, previous, week, day, previous.Format(time.DateOnly),
		week.Format(time.DateOnly), day.Format(time.DateOnly), cardCourse).Scan(
		&s.Answers, &s.Correct, &s.Words, &s.PreviousAnswers, &s.PreviousCorrect,
		&s.GrammarAnswers, &s.GrammarCorrect, &s.GrammarFixed, &s.GrammarChapters, &s.TestsPassed,
		&s.TextsRead, &s.ReadingCategories, &s.LastText, &s.LowestReadingLevel, &s.HighestReadingLevel, &s.ChatMessages, &s.PreviousChatMessages,
		&s.HadEarlierChat, &s.LongestDialogue, &s.Scenarios, &s.LongestScene, &s.Minutes, &s.PreviousMinutes, &s.PeakMinutes, &s.TimedDays, &s.PeakWeekday,
		&s.VoiceTasks, &s.VoiceRetriesPassed, &s.Sentences, &s.CleanSentences, &s.VerbForms, &s.DifferentVerbs, &s.SingleVerb, &s.Journeys)
	return s, err
}
