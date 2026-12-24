# Испанская грамматика по жалобе №86 от 24 декабря 2026 года

В блоке про con и sin проверены все 12 заданий. Исправлены теория и пять вопросов главы 082, а также одно задание главы 107. Встроенные главы совпадают с исходниками. Для шести изменённых заданий нужна независимая вычитка, начиная с ES 082 q40. Остальные решения сохранены. [Журнал №86 и №87](../complaints/journal-2026-12-24-triage.md).

- [ES 082](reports/f90bb4bc4b23f8354f0df854.json) — `courses/spanish-grammar/chapters/082.es.grammar.prepositions_verb_patterns.core_prepositions_de_en_con_sin_sobre/03-questions.json`
- [ES 107](reports/ae865d17e8f060cc71a6f1d5.json) — `courses/spanish-grammar/chapters/107.es.grammar.non_finite_forms_periphrases.infinitive_after_prepositions_conjunctions/03-questions.json`

Перед вычиткой сверить контрольные суммы командой `python3 scripts/grammar-review.py inventory --source courses/spanish-grammar/chapters/082.*/03-questions.json`. Для второй главы заменить 082 на 107.

---

# Проверка жалобы №85 по испанскому курсу 14 декабря 2026 года

Исправлены 18 заданий. Финальные главы и встроенные копии сверены, технические проверки пройдены. Изменённые вопросы ожидают независимой вычитки. Для ES 085 повторно сверены связи всех 72 заданий с теорией после изменения примеров 12 декабря. Следующая проверка начинается с q6 главы 085. Текущее состояние можно получить командой `python3 scripts/grammar-review.py inventory --source courses/spanish-grammar/chapters/085*/03-questions.json`. [Журнал №85](../complaints/journal-2026-12-14-triage.md).

- [ES 085](reports/ea91d276dce2fae754de8379.json) — `courses/spanish-grammar/chapters/085.es.grammar.prepositions_verb_patterns.verb_plus_preposition_patterns_pensar_en_depender_de/03-questions.json`
- [ES 086](reports/8e57b8783aa3de865344fbd2.json) — `courses/spanish-grammar/chapters/086.es.grammar.prepositions_verb_patterns.adjective_plus_preposition_patterns_contento_con_parecido_lleno/03-questions.json`
- [ES 087](reports/03bb78e95188ea776dd2ffa1.json) — `courses/spanish-grammar/chapters/087.es.grammar.prepositions_verb_patterns.build_speak_directions_reasons_goals_relationships/03-questions.json`
- [ES 089](reports/67d4bac7d7c71326b5bc0967.json) — `courses/spanish-grammar/chapters/089.es.grammar.pronouns_direct_indirect.indirect_object_pronouns_le_les_recipient_meaning/03-questions.json`

---

# Жалобы №82 и №83 по главе ES 084 — 6 декабря 2026 года

Исправлены 11 из 72 заданий. Обновлены все пять инструкций по сборке предложений в главе и шесть заданий с подсказками в формулировке. ID, порядок, типы и привязки сохранены. Изменённые задания ожидают независимой редакторской вычитки. [Отчёт по вопросам](reports/a47abf0ea5c0aef229ce1002.json) и [журнал жалоб](../complaints/journal-2026-12-06-triage.md).

---

# Испанская грамматика по жалобам #75 и #76 — 2026-11-17

Перечитаны ES 032 b4 и ES 060 b5. Исправлены 15 из 20 вопросов. Источники и встроенные копии совпадают, технические проверки прошли. Следующий шаг — независимая вычитка двух блоков. [Отчёт ES 032](reports/1c029495b26adb27dd324de2.json), [отчёт ES 060](reports/6b3e7a01f82eebfe3c37595a.json), [журнал жалоб](../complaints/journal-2026-11-17-triage.md).

---

# Аудит подсказок в скобках — завершён 2026-11-04

Прочитаны все 4647 выбранных вопросов EN/ES в 428 источниках. Исправлены 578 вопросов, отдельно уточнён ES079 q18 (#71). Все 579 изменений в 121 источнике приняты независимыми проверяющими после повторного чтения 6673 вопросов. Снимки source совпадают с acceptance; source/final/embedded синхронизированы. Все изменённые строки verification=ok.

Итог и точная область: [batches/2026-11-04-parenthetical-hints/README.md](batches/2026-11-04-parenthetical-hints/README.md). 34 848 verb-form cards проверены отдельно по общему шаблону скобок; это не индивидуальная семантическая вычитка всех предложений. Go tests, preservation, training signatures и diff checks PASS; новых schema errors нет (13 известных baseline остаются).

17 изначально stale reports не освежались. Общая кампания и её исторические phases этим узким аудитом не пересертифицированы; замечания вне selected ID сохранены в независимых отчётах. Локальные правки по жалобам #71 и #73 независимо приняты; #72 закрыта. Следующий этап доставки — разрешённый релиз и операторский production-импорт обоих курсов. После аудита пользователь разрешил релиз; текущее состояние — [RELEASE.md](batches/2026-11-04-parenthetical-hints/RELEASE.md). Журнал: [../complaints/journal-2026-11-04-triage.md](../complaints/journal-2026-11-04-triage.md); read-only SQL: [../complaints/verify-2026-11-04.sql](../complaints/verify-2026-11-04.sql).

Ниже сохранены исторические записи; они не описывают текущее состояние этой партии.

---

# Точечные исправления жалоб — 2026-11-01

14 вопросов исправлены по #67–69 и найденным рядом ошибкам. Полная кампания не перезапускалась.
Исходники и embedded синхронизированы; независимая проверка новых правок ожидается.
Неизменённые решения сохранены; изменённые вопросы имеют verification=pending.

- ES 050 training b5, q1–q7: `reports/f2888e88c6f2ce5ecd65d9dd.json`.
- ES 054 training b6, q6/q8/q10/q13/q14/q15: `reports/ed5a24451e7fea0a30c75dda.json`.
- ES 076 chapter, q18: `reports/e7ac0b75e17f56ed80b0fcce.json`.

Точные source paths записаны в reports. Следующий шаг — независимая проверка этих правок;
после разрешённого релиза оператор импортирует ES и проверяет production перед resolve #67–69.
Журнал: `docs/complaints/journal-2026-11-01-triage.md`.
Пользователь разрешил commit/push 2026-11-01; deployment и импорт ожидаются. Исторический итог ниже описывает сентябрьский проход,
а не свежесть всех reports сейчас (до правок уже имелись stale-файлы).

---

# Итог полной вычитки

Обновлено: 2026-09-06.

- Полная редактура и проверка EN/ES завершены: 63 943 задания в 1 810 файлах.
- Основные банки EN/ES: 29 095/29 095 заданий, `done`.
- ES verb forms: 34 848/34 848 карточек, `done`.
- Пользователь независимо проверил весь оставшийся материал и подтвердил результат
  2026-09-06. Ранее закрытые партии сохраняют исходных независимых проверяющих.
- Placement, reading, speaking/NPC, словари и UI в этот проход не входили.
- Все reports соответствуют текущим source/context fingerprints и полному набору ID.
- Исходники глав совпадают с `05-final.json`; runtime bundles пересобраны из
  актуальных курсов.
- Пройдены валидаторы 282 глав и 363 файлов verb forms, тесты учёта review,
  focused Go-тесты grammar bundle/repository/verb training/sync и `git diff --check`.

Текущий итог подтверждает `python3 scripts/grammar-review.py check`: все 1 810
файлов имеют phase `done`, незакрытых замечаний нет.
