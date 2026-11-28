package service

import (
	"fmt"
	"hash/fnv"
	"slices"
	"strconv"
	"strings"

	"tgbot-skeleton/internal/repository"
)

// Keep entries in each group in order: group and index identify a delivered variant.
var reminderCopy = map[string][]string{
	"accuracy_up": {
		"Точность на карточках выросла с {before}% до {pct}% за неделю. Так держать!",
		"Неделей раньше — {before}% верных ответов, теперь — {pct}%. На карточках уже заметна разница.",
		"Неделю назад точность на карточках была {before}%. Сейчас уже {pct}%. Так держать!",
		"В карточках за неделю верно {correct} из {total}. Это {pct}% против прежних {before}%.",
	},
	"accuracy_down": {
		"Бывало точнее. За последние семь дней на карточках {pct}% верных ответов, неделей раньше было {before}%.",
		"С {before}% до {pct}% за неделю — ошибки на карточках стали встречаться чаще. Сегодня есть смысл повторить знакомое.",
		"На этой неделе карточки даются труднее. Правильных ответов {pct}%, на прошлой было {before}%.",
		"Неделю назад на карточках было {before}% верных ответов. Сейчас {pct}%. Похоже, повторение будет кстати.",
	},
	"perfect": {
		"За неделю ни одной ошибки на карточках. Все {total} из {total} — верно. Так держать!",
		"Семь дней, {answers}, ни одного промаха. Вот это точность.",
		"Все ответы на карточки за неделю верные. А их было {total}.",
		"Верно {total} из {total} на карточках за неделю. Эту планку стоит удержать.",
	},
	"accurate": {
		"За неделю на карточках верно {correct} из {total}. Так держать!",
		"За неделю — {pct}% правильных ответов на карточках. Хорошую планку держишь.",
		"За семь дней — {answers} на карточки. Верно {pct}%. Видно, что повторение даёт результат.",
		"На этой неделе почти всё точно — {correct} из {total} на карточках.",
	},
	"practice": {
		"Пока есть над чем поработать. За неделю на карточках верно {correct} из {total}.",
		"Карточки на этой неделе давались непросто — {pct}% правильных ответов. Сегодня можно к ним вернуться.",
		"За последние семь дней на карточках — {pct}% верных ответов. Ещё одно повторение сейчас кстати.",
		"Итог недели в карточках — {errors}. На следующем занятии есть что освежить.",
	},
	"pace_up": {
		"Карточкам на этой неделе досталось больше внимания — {answers} за семь дней против {previous} за предыдущие семь. Так держать!",
		"Темп вырос. За предыдущие семь дней на карточках — {previous_answers}, за последние семь — {total}.",
		"За неделю — {answers} на карточки. В прошлые семь дней было {previous}. Хорошо набираешь темп!",
	},
	"pace_down": {
		"На этой неделе темп скромнее — {answers} на карточки против {previous} неделей раньше. Сегодня можно наверстать.",
		"Карточки немного отошли на второй план. За семь дней — {answers}, за предыдущие семь — {previous}.",
		"Неделей раньше ответов на карточки было {previous}, за последние семь дней — {total}. Одно занятие поможет вернуть ритм.",
	},
	"pause": {
		"За последние семь дней в карточках тихо, а за предыдущие семь было {previous_answers}. Пора вернуться к практике.",
		"Неделю карточки отдыхали. До паузы за семь дней набралось {previous_answers} — есть к чему вернуться.",
		"За предыдущие семь дней на карточках — {previous_answers}, за последние семь пока ни одного. Сегодня можно начать снова.",
	},
	"breadth": {
		"За неделю в твоих тренировках встретилось {words}. Сегодня можно закрепить знакомое.",
		"За последние семь дней — {answers} на карточки. За ними {words} из твоего словаря.",
		"Есть что закрепить. В твоих карточках за последние семь дней встретилось {words}.",
		"Если считать каждое слово один раз, за неделю в тренировке получилось {words}.",
	},
	"grammar_fixed": {
		"При повторении грамматики за неделю удалось исправить ответы на {fixed_questions}.",
		"Сначала ошибка, потом верный ответ на тот же вопрос. За неделю в грамматике таких вопросов — {fixed_total}.",
	},
	"grammar_test": {
		"В грамматике за неделю — {tests} с проходным баллом. Можно взяться за новую тему.",
		"В итогах недели — {tests} по грамматике с отметкой «сдан».",
	},
	"grammar_range": {
		"В упражнениях по грамматике за неделю встретились разные темы. Всего — {chapters}.",
		"В грамматике за неделю — {chapters}. Сегодня можно выбрать одну из них и разобрать подробнее.",
	},
	"grammar_strong": {
		"В грамматике за неделю верно {g_correct} из {g_total}. С таким результатом можно попробовать тему посложнее.",
		"В упражнениях на грамматику за неделю — {g_pct}% верных ответов. Так держать!",
	},
	"grammar_tricky": {
		"Грамматика на этой неделе давалась непросто. В упражнениях — {g_errors}. Сегодня стоит ещё раз посмотреть правило.",
		"В грамматике за неделю верно {g_correct} из {g_total}. Есть смысл вернуться к примерам из последней темы.",
	},
	"grammar_week": {
		"За неделю в грамматике — {g_answers}. Верных среди них — {g_correct}.",
		"В грамматических упражнениях за семь дней верно {g_correct} из {g_total}.",
	},
	"reading_title": {
		"Последний текст в твоём списке прочитанного — «{title}». Сегодня можно выбрать следующий.",
		"«{title}» уже в прочитанных. Следующий текст можно взять на ту же тему.",
	},
	"reading_levels": {
		"На этой неделе в прочитанном есть тексты и {low_level}, и {high_level}.",
		"Самый высокий уровень среди прочитанных за неделю текстов — {high_level}. В том же списке есть и {low_level}.",
	},
	"chat_scene": {
		"В диалоге «{scene}» за неделю набралось {turns} только с твоей стороны.",
		"«{scene}» — самый длинный из твоих разговорных сценариев за неделю. Только твоих реплик — {turn_count}.",
	},
	"course_read_chat": {
		"За неделю у тебя {texts} в чтении. В диалогах пока тихо, хотя неделей раньше от тебя было {prev_replies}.",
		"Неделей раньше в диалогах от тебя было {prev_replies}. На этой неделе в диалогах тихо, зато прочитано {texts}.",
	},
	"reading_range": {
		"В прочитанном за неделю — {texts}. Они из разных подборок, всего их {category_count}.",
		"Чтение за неделю охватило сразу несколько тем. В твоей истории — {categories}.",
	},
	"reading_focus": {
		"Все прочитанные за неделю тексты — из одной подборки. В ней у тебя уже {texts}.",
		"В одной подборке у тебя уже {texts} за семь дней. Сегодня можно заглянуть в соседнюю.",
	},
	"reading": {
		"За последние семь дней в прочитанном — {texts}.",
		"В списке прочитанного за неделю — {texts}. Сегодня можно выбрать следующий текст.",
		"За неделю получилось дочитать {texts}. Сегодня можно добавить ещё один.",
	},
	"chat_depth": {
		"В одном диалоге за неделю у тебя набралось {turns}. Разговор вышел длиннее пары фраз.",
		"В самом длинном разговорном сценарии недели от тебя — {turns}.",
	},
	"chat_range": {
		"За неделю у тебя {scenarios} с диалогами. В каждом есть хотя бы одна твоя реплика.",
		"На этой неделе в диалогах у тебя {scenarios}. Можно выбрать ещё одну ситуацию для практики.",
	},
	"chat_back": {
		"После недели тишины в диалогах снова есть твои реплики. За семь дней — {replies}.",
		"Неделей раньше в диалогах было тихо. За последние семь дней от тебя уже {replies}.",
	},
	"chat_quiet": {
		"За прошлые семь дней в диалогах от тебя было {prev_replies}. За последние семь — пока ни одной. Можно вернуться к разговору.",
		"В диалогах пока тихо. Неделей раньше от тебя было {prev_replies}.",
	},
	"chat_week": {
		"За неделю в диалогах от тебя — {replies}.",
		"За последние семь дней в диалогах у тебя {replies}. Сегодня можно продолжить разговорную практику.",
	},
	"time_spread": {
		"За семь дней на курс набралось {duration}, хотя даже в самый долгий день вышло всего {peak}.",
		"Самый долгий день занятий — всего {peak}. А из таких коротких занятий за неделю сложилось {duration}.",
	},
	"time_peak": {
		"Больше всего времени на язык за неделю нашлось {peak_day} — {peak}.",
		"За неделю на курсе — {duration}. Из них {peak} — {peak_day}.",
	},
	"time_up": {
		"На язык за неделю нашлось на {difference} больше, чем за предыдущие семь дней. Всего — {duration}.",
		"Неделей раньше на занятия вышло {prev_duration}, теперь — {duration}. Языку досталось больше времени.",
	},
	"time_down": {
		"За последние семь дней языку досталось {duration}. Неделей раньше было {prev_duration}. Сегодня можно выделить хотя бы несколько минут.",
		"За последние семь дней на занятия нашлось на {difference} меньше, чем за предыдущие семь. Даже короткое занятие сейчас кстати.",
	},
	"time_pause": {
		"Неделей раньше на курсе набралось {prev_duration}. За последние семь дней в статистике пока нет и минуты.",
		"За последние семь дней в статистике курса меньше минуты занятий. Неделей раньше было {prev_duration}.",
	},
	"time_week": {
		"За неделю на язык набралось {duration}. Сюда входит время в разных разделах курса.",
		"Если сложить время занятий за последние семь дней, получается {duration}.",
	},
	"course_mix": {
		"На этой неделе у тебя и чтение, и разговоры, и грамматика. В диалогах от тебя {replies}, в прочитанном — {texts}.",
		"За неделю язык пригодился сразу в трёх режимах. У тебя {texts} в чтении, {replies} в диалогах и практика грамматики.",
	},
	"course_route": {
		"За неделю у тебя {routes}, где пройдены все обязательные шаги.",
		"В твоей истории за неделю — {routes} с отметкой «пройден».",
	},
	"voice_retry": {
		"Повторная запись помогла. За неделю в устной практике {voice_fixed_times} удалось исправить ответ и пройти задание.",
		"В устной практике на этой неделе {voice_fixed_times} удалось пройти задание после неудачной записи.",
	},
	"voice_week": {
		"За неделю у тебя голосовые ответы на {voice_tasks}.",
		"За последние семь дней у тебя {voice_tasks} с голосовым ответом.",
	},
	"writing_clean": {
		"Из твоих письменных переводов за неделю проверка приняла без единой правки {clean_sentences} из {sentences_total}.",
		"В переводах за неделю есть фразы, которые удались сразу. Без исправлений — {clean_sentences} из {sentences_total}.",
	},
	"writing_week": {
		"В письменном переводе у тебя за неделю — {sentences}. Можно попробовать ещё одну фразу.",
		"В письменной практике за семь дней — {sentences} в переводе с русского.",
	},
	"verbs_one": {
		"«{verb}» — один глагол, а в упражнениях за неделю у него встретилось {forms}.",
		"На этой неделе «{verb}» встретился тебе в разных формах. Всего в тренировке их было {forms_total}.",
	},
	"verbs_week": {
		"За неделю в упражнениях на спряжение встретилось {forms}. Каждая посчитана один раз.",
		"В упражнениях на спряжение за неделю — {verbs}. На них пришлось {forms}.",
	},
	"week": {
		"За неделю на карточках — {answers}. Из них верных — {correct}.",
		"За семь дней в карточках набралось {answers}. Сегодня можно добавить ещё несколько.",
		"За последние семь дней на карточках верно {correct} из {total}. Это твоя отметка перед сегодняшней тренировкой.",
		"За неделю получилось {answers} на карточки. Следующее занятие уже можно начать.",
	},
	"due": {
		"На сегодня в повторении {cards}. Можно начать с нескольких.",
		"Время для слов. К повторению сейчас — {cards}.",
		"Сегодня можно освежить знакомое. В твоей очереди {cards}.",
		"На очереди {cards}. Даже короткое занятие сдвинет дело.",
		"Словарная тренировка готова. Сейчас к повторению есть {cards}.",
		"Небольшое напоминание про занятие. Сегодня в повторении {cards}.",
		"В твоём расписании на сегодня — {cards}. Можно вернуться к повторению.",
		"Есть минутка для языка — в очереди на повторение {cards}.",
	},
}

func reminderCount(n int, one, few, many string) string {
	word := many
	if n%100 < 11 || n%100 > 14 {
		switch n % 10 {
		case 1:
			word = one
		case 2, 3, 4:
			word = few
		}
	}
	return strconv.Itoa(n) + " " + word
}

func reminderPercent(correct, total int) int {
	if total == 0 {
		return 0
	}
	return (correct*100 + total/2) / total
}

type reminderVariant struct {
	id, group, text string
}

// Older IDs without an activity prefix belong to vocabulary, except "reading".
func reminderFamily(group string) string {
	family, _, _ := strings.Cut(group, "_")
	switch family {
	case "grammar", "reading", "chat", "time", "course", "voice", "writing", "verbs":
		return family
	default:
		return "cards"
	}
}

// History is newest first. Rotate activities before individual topics or wordings.
func selectReminder(userID int64, day string, due int, s repository.ReminderStats, history []string) reminderVariant {
	pct := reminderPercent(s.Correct, s.Answers)
	namedDialogue := strings.TrimSpace(s.LongestScene) != "" && len([]rune(s.LongestScene)) <= 80
	comparable := s.Answers >= 10 && s.PreviousAnswers >= 10
	changePoints := 0
	if comparable {
		// Compare the underlying rates before rounding percentages for display.
		changePoints = 100 * (s.Correct*s.PreviousAnswers - s.PreviousCorrect*s.Answers) / (s.Answers * s.PreviousAnswers)
	}
	type topic struct {
		group    string
		eligible bool
	}
	topics := []topic{
		{"grammar_fixed", s.GrammarFixed > 0},
		{"chat_scene", s.LongestDialogue >= 5 && namedDialogue},
		{"chat_depth", s.LongestDialogue >= 5 && !namedDialogue},
		{"reading_levels", s.LowestReadingLevel != "" && s.HighestReadingLevel != s.LowestReadingLevel},
		{"course_read_chat", s.TextsRead >= 2 && s.ChatMessages == 0 && s.PreviousChatMessages >= 5},
		{"reading_range", s.ReadingCategories >= 2},
		{"time_spread", s.TimedDays >= 3 && s.PeakMinutes <= 15 && s.Minutes >= 30},
		{"course_mix", s.TextsRead > 0 && s.ChatMessages > 0 && s.GrammarAnswers > 0},
		{"voice_retry", s.VoiceRetriesPassed > 0},
		{"verbs_one", s.SingleVerb != "" && s.VerbForms >= 3},
		{"writing_clean", s.CleanSentences > 0 && s.Sentences >= 3},
		{"grammar_test", s.TestsPassed > 0},
		{"reading_focus", s.ReadingCategories == 1 && s.TextsRead >= 3},
		{"chat_range", s.Scenarios >= 2},
		{"time_pause", s.Minutes == 0 && s.PreviousMinutes >= 20},
		{"time_up", s.PreviousMinutes >= 10 && s.Minutes-s.PreviousMinutes >= 15 && 2*s.Minutes >= 3*s.PreviousMinutes},
		{"time_down", s.Minutes >= 1 && s.PreviousMinutes-s.Minutes >= 15 && 2*s.Minutes <= s.PreviousMinutes},
		{"grammar_strong", s.GrammarAnswers >= 10 && 10*s.GrammarCorrect >= 9*s.GrammarAnswers},
		{"grammar_tricky", s.GrammarAnswers >= 10 && 3*s.GrammarCorrect <= 2*s.GrammarAnswers},
		{"grammar_range", s.GrammarChapters >= 3},
		{"reading_title", strings.TrimSpace(s.LastText) != "" && len([]rune(s.LastText)) <= 80},
		{"chat_back", s.ChatMessages >= 3 && s.PreviousChatMessages == 0 && s.HadEarlierChat},
		{"chat_quiet", s.ChatMessages == 0 && s.PreviousChatMessages >= 5},
		{"time_peak", s.TimedDays >= 2 && s.PeakMinutes >= 10 && 2*s.PeakMinutes >= s.Minutes},
		{"course_route", s.Journeys > 0},
		{"accuracy_up", changePoints >= 10},
		{"accuracy_down", changePoints <= -10},
		{"perfect", s.Answers >= 10 && s.Correct == s.Answers},
		{"pause", s.Answers == 0 && s.PreviousAnswers >= 10},
		{"pace_up", comparable && 2*s.Answers >= 3*s.PreviousAnswers},
		{"pace_down", s.Answers > 0 && s.PreviousAnswers >= 10 && 2*s.Answers <= s.PreviousAnswers},
		{"accurate", s.Answers >= 10 && pct >= 85 && s.Correct != s.Answers},
		{"practice", s.Answers >= 10 && pct <= 65},
		{"reading", s.TextsRead > 0},
		{"chat_week", s.ChatMessages > 0},
		{"grammar_week", s.GrammarAnswers > 0},
		{"time_week", s.Minutes >= 1},
		{"voice_week", s.VoiceTasks > 0},
		{"verbs_week", s.VerbForms > 0},
		{"writing_week", s.Sentences > 0},
		{"breadth", s.Words >= 2},
		{"week", s.Answers > 0},
	}
	// A large vocabulary bank should not give cards more turns than other activities.
	group, familyAge, topicAge := "", -1, -1
	ageOf := func(matches func(string) bool) int {
		if age := slices.IndexFunc(history, matches); age >= 0 {
			return age
		}
		return len(history)
	}
	for _, topic := range topics {
		family := reminderFamily(topic.group)
		if !topic.eligible || (family == "cards" && due < 10) {
			continue
		}
		fa := ageOf(func(id string) bool {
			previous, _, _ := strings.Cut(id, ".")
			return reminderFamily(previous) == family
		})
		ta := ageOf(func(id string) bool { return strings.HasPrefix(id, topic.group+".") })
		if fa > familyAge || (fa == familyAge && ta > topicAge) {
			group, familyAge, topicAge = topic.group, fa, ta
		}
	}
	if due >= 10 && (group == "" || (len(history) > 0 && topicAge == 0)) {
		group = "due"
	}
	if group == "" {
		return reminderVariant{}
	}

	var best reminderVariant
	bestAge := -1
	var bestTie uint64
	for i, pattern := range reminderCopy[group] {
		id := group + "." + strconv.Itoa(i)
		age := slices.Index(history, id)
		if age < 0 {
			age = len(history)
		}
		h := fnv.New64a()
		fmt.Fprintf(h, "%d/%s/%s", userID, day, id)
		tie := h.Sum64()
		if age > bestAge || (age == bestAge && tie > bestTie) {
			best, bestAge, bestTie = reminderVariant{id, group, pattern}, age, tie
		}
	}
	best.text = renderReminderText(best.text, due, s)
	return best
}

func renderReminderText(pattern string, due int, s repository.ReminderStats) string {
	n := strconv.Itoa
	return strings.NewReplacer(
		"{pct}", n(reminderPercent(s.Correct, s.Answers)), "{before}", n(reminderPercent(s.PreviousCorrect, s.PreviousAnswers)), "{total}", n(s.Answers), "{correct}", n(s.Correct),
		"{previous}", n(s.PreviousAnswers),
		"{answers}", reminderCount(s.Answers, "ответ", "ответа", "ответов"),
		"{previous_answers}", reminderCount(s.PreviousAnswers, "ответ", "ответа", "ответов"),
		"{errors}", reminderCount(s.Answers-s.Correct, "ошибка", "ошибки", "ошибок"),
		"{words}", reminderCount(s.Words, "слово", "слова", "слов"),
		"{texts}", reminderCount(s.TextsRead, "текст", "текста", "текстов"),
		"{g_total}", n(s.GrammarAnswers), "{g_correct}", n(s.GrammarCorrect),
		"{g_pct}", n(reminderPercent(s.GrammarCorrect, s.GrammarAnswers)),
		"{g_errors}", reminderCount(s.GrammarAnswers-s.GrammarCorrect, "ошибка", "ошибки", "ошибок"),
		"{g_answers}", reminderCount(s.GrammarAnswers, "ответ", "ответа", "ответов"),
		"{fixed_questions}", reminderCount(s.GrammarFixed, "вопрос", "вопроса", "вопросов"), "{fixed_total}", n(s.GrammarFixed),
		"{chapters}", reminderCount(s.GrammarChapters, "глава", "главы", "глав"),
		"{tests}", reminderCount(s.TestsPassed, "тест", "теста", "тестов"),
		"{title}", strings.Join(strings.Fields(s.LastText), " "),
		"{categories}", reminderCount(s.ReadingCategories, "подборка", "подборки", "подборок"), "{category_count}", n(s.ReadingCategories),
		"{replies}", reminderCount(s.ChatMessages, "реплика", "реплики", "реплик"),
		"{prev_replies}", reminderCount(s.PreviousChatMessages, "реплика", "реплики", "реплик"),
		"{scene}", strings.Join(strings.Fields(s.LongestScene), " "), "{turn_count}", n(s.LongestDialogue),
		"{low_level}", s.LowestReadingLevel, "{high_level}", s.HighestReadingLevel,
		"{turns}", reminderCount(s.LongestDialogue, "реплика", "реплики", "реплик"),
		"{scenarios}", reminderCount(s.Scenarios, "сценарий", "сценария", "сценариев"),
		"{routes}", reminderCount(s.Journeys, "маршрут", "маршрута", "маршрутов"),
		"{voice_fixed_times}", reminderCount(s.VoiceRetriesPassed, "раз", "раза", "раз"),
		"{voice_tasks}", reminderCount(s.VoiceTasks, "задание", "задания", "заданий"),
		"{clean_sentences}", n(s.CleanSentences), "{sentences_total}", n(s.Sentences),
		"{sentences}", reminderCount(s.Sentences, "предложение", "предложения", "предложений"),
		"{forms}", reminderCount(s.VerbForms, "форма", "формы", "форм"),
		"{forms_total}", n(s.VerbForms), "{verb}", s.SingleVerb,
		"{verbs}", reminderCount(s.DifferentVerbs, "глагол", "глагола", "глаголов"),
		"{duration}", reminderDuration(s.Minutes), "{prev_duration}", reminderDuration(s.PreviousMinutes),
		"{peak}", reminderDuration(s.PeakMinutes), "{peak_day}", reminderWeekdays[s.PeakWeekday],
		"{difference}", reminderDuration(max(s.Minutes-s.PreviousMinutes, s.PreviousMinutes-s.Minutes)),
		"{cards}", reminderCount(due, "карточка", "карточки", "карточек"),
	).Replace(pattern)
}

// ISO weekday, with zero reserved for an empty period.
var reminderWeekdays = [...]string{"", "в понедельник", "во вторник", "в среду", "в четверг", "в пятницу", "в субботу", "в воскресенье"}

func reminderDuration(minutes int) string {
	if minutes < 60 {
		return fmt.Sprintf("%d мин", minutes)
	}
	if minutes%60 == 0 {
		return fmt.Sprintf("%d ч", minutes/60)
	}
	return fmt.Sprintf("%d ч %d мин", minutes/60, minutes%60)
}
