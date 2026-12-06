-- An alias may be shared by courses and by different lemmas ("llamas").
-- The imported SQLite primary key has a different name in existing installations.
DO $$
DECLARE old_key text;
BEGIN
    SELECT conname INTO old_key FROM pg_constraint
    WHERE conrelid='word_forms'::regclass AND contype='p'
      AND pg_get_constraintdef(oid)='PRIMARY KEY (form)';
    IF old_key IS NOT NULL THEN
        EXECUTE format('ALTER TABLE word_forms DROP CONSTRAINT %I', old_key);
        ALTER TABLE word_forms ADD PRIMARY KEY (form, word_card_id);
    END IF;
END $$;

-- Verified false mappings. Retain homographs, including vino/venir and calles/calle,
-- which have valid readings in context. This changes only the alias relation.
DELETE FROM word_forms wf USING word_cards wc,
    (VALUES ('es_ru','antes','ante'), ('es_ru','english','inglés'),
            ('es_ru','familiares','familia'), ('en_ru','internas','internal'),
            ('en_ru','manda','mandate'), ('en_ru','isn','is'),
            ('en_ru','happily','happy'), ('en_ru','genuinely','genuine'),
            ('en_ru','flawlessly','flawless'), ('en_ru','steadily','steady'),
            ('en_ru','thoughtfully','thoughtful'), ('en_ru','urgently','urgent'),
            ('en_ru','warmly','warm'), ('en_ru','correcto','correct'),
            ('en_ru','grandes','grand'), ('en_ru','humano','human'),
            ('en_ru','naturales','natural'), ('en_ru','perfecta','perfect'),
            ('en_ru','resolver','resolve'), ('en_ru','versiones','version'),
            ('en_ru','existe','exist'), ('en_ru','consiste','consist'),
            ('en_ru','insiste','insist'), ('en_ru','procede','proceed'),
            ('en_ru','propone','propose'), ('en_ru','responde','respond'),
            ('en_ru','accomplish','prod'), ('en_ru','accomplishes','prod'),
            ('en_ru','accomplished','prod'), ('en_ru','accomplishing','prod'),
            ('en_ru','read','despite'), ('en_ru','reader','despite'),
            ('es_ru','buscar','busco')) AS bad(course,form,lemma)
WHERE wf.word_card_id=wc.id AND wc.course_code=bad.course
  AND lower(wf.form)=bad.form AND lower(wc.word)=bad.lemma;
