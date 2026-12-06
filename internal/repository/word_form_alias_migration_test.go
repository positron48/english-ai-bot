package repository

import (
	"os"
	"testing"
)

func TestWordFormAliasMigrationPreservesHomographsAndProgress(t *testing.T) {
	db := setupWordTestDB(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	_, err = tx.Exec(`
		CREATE TEMP TABLE word_cards(id bigint PRIMARY KEY,course_code text,word text);
		CREATE TEMP TABLE word_forms(form text CONSTRAINT imported_sqlite_key PRIMARY KEY,word_card_id bigint REFERENCES word_cards);
		INSERT INTO word_cards VALUES (1,'en_ru','happy'),(2,'es_ru','venir'),(3,'en_ru','vino');
		CREATE TEMP TABLE user_cards(user_id bigint,word_card_id bigint);
		INSERT INTO user_cards VALUES (42,1),(42,2);
		INSERT INTO word_forms VALUES ('happily',1),('vino',2);
	`)
	if err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../database/migrations/000088_word_form_aliases.sql")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err = tx.Exec(string(migration)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = tx.Exec(`INSERT INTO word_forms VALUES('vino',3) ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	var wrong, shared, cards int
	err = tx.QueryRow(`SELECT count(*) FILTER(WHERE form='happily'),count(*) FILTER(WHERE form='vino'),(SELECT count(*) FROM user_cards) FROM word_forms`).Scan(&wrong, &shared, &cards)
	if err != nil || wrong != 0 || shared != 2 || cards != 2 {
		t.Fatalf("invalid cleanup: wrong=%d shared=%d progress=%d err=%v", wrong, shared, cards, err)
	}
}
