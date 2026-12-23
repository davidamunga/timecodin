package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

// A database made before the outbox had kinds gets the new columns on open,
// and keeps the mail that was waiting.
func TestOldOutboxGetsNewColumns(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE outbox (
		id INTEGER PRIMARY KEY AUTOINCREMENT, to_addr TEXT NOT NULL, subject TEXT NOT NULL, body TEXT NOT NULL,
		created_at BIGINT NOT NULL, next_try BIGINT NOT NULL, attempts INTEGER NOT NULL DEFAULT 0,
		sent_at BIGINT NOT NULL DEFAULT 0, last_error TEXT NOT NULL DEFAULT '');
		INSERT INTO outbox (to_addr, subject, body, created_at, next_try) VALUES ('a@example.com', 'waiting', 'b', 1, 1);`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	for range 2 { // opening twice changes nothing more
		st, err := Open(ctx, path, KeySource{})
		if err != nil {
			t.Fatal(err)
		}
		due, err := st.DueMail(ctx, time.Now(), 10)
		st.Close()
		if err != nil || len(due) != 1 || due[0].Subject != "waiting" || due[0].Kind != MailAccount {
			t.Fatalf("due after open: %+v %v", due, err)
		}
	}
}

// A profile saved before profiles had names, countries and the leaderboard
// keeps its settings, and is on no leaderboard.
func TestOldProfileGetsNewColumns(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE profiles (user_id BIGINT PRIMARY KEY, public INTEGER NOT NULL DEFAULT 0, show_projects INTEGER NOT NULL DEFAULT 0);
		INSERT INTO profiles VALUES (7, 1, 1);`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	for range 2 {
		st, err := Open(ctx, path, KeySource{})
		if err != nil {
			t.Fatal(err)
		}
		p, err := st.Profile(ctx, 7)
		st.Close()
		if err != nil || p != (Profile{Public: true, ShowProjects: true}) {
			t.Fatalf("profile after open: %+v %v", p, err)
		}
	}
}
