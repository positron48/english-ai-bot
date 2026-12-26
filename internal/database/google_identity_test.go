package database

import (
	"database/sql"
	"testing"
	"time"
)

func TestGoogleIdentityMigrationPreservesLegacyUsers(t *testing.T) {
	dsn := startTestPostgres(t)
	var db *sql.DB
	var err error
	for attempt := 1; attempt <= 10; attempt++ {
		db, err = openPostgresDB(dsn)
		if err == nil {
			break
		}
		time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`
		CREATE TABLE users (id BIGSERIAL PRIMARY KEY, telegram_id BIGINT NOT NULL UNIQUE, settings_json TEXT);
		CREATE TABLE progress (user_id BIGINT NOT NULL REFERENCES users(id), score INT);
		INSERT INTO users (id,telegram_id,settings_json) VALUES (19,76543,'{"current_course_code":"es_ru"}');
		INSERT INTO progress VALUES (19,73);`); err != nil {
		t.Fatal(err)
	}
	body, err := embeddedMigrations.ReadFile("migrations/000089_google_identity.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(body)); err != nil {
		t.Fatal(err)
	}
	var unchanged bool
	if err := db.QueryRow(`SELECT EXISTS (
		SELECT 1 FROM users u JOIN progress p ON p.user_id=u.id
		WHERE id=19 AND telegram_id=76543 AND score=73 AND settings_json::jsonb->>'current_course_code'='es_ru'
			AND google_sub IS NULL AND google_email IS NULL)`).Scan(&unchanged); err != nil || !unchanged {
		t.Fatalf("legacy user or progress changed: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO users (google_sub) VALUES ('first'),('second')`); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO users DEFAULT VALUES`, `INSERT INTO users (google_sub) VALUES (' ')`,
		`INSERT INTO users (telegram_id) VALUES (76543)`, `INSERT INTO users (google_sub) VALUES ('first')`,
		`UPDATE users SET telegram_id=NULL WHERE id=19`,
	} {
		if _, err := db.Exec(statement); err == nil {
			t.Errorf("unexpectedly succeeded: %s", statement)
		}
	}
}
