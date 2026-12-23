package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestPruneEvents(t *testing.T) {
	for name, open := range backends(t) {
		t.Run(name, func(t *testing.T) {
			ctx, s, now := context.Background(), open(t), time.Now()
			defer s.Close()
			add := func(kind string, user int64, daysAgo int) {
				t.Helper()
				if err := s.AddEvent(ctx, Event{Kind: kind, UserID: user, Action: "x", Created: now.AddDate(0, 0, -daysAgo).Unix()}); err != nil {
					t.Fatal(err)
				}
			}
			add(EventAdmin, 0, 400)
			add(EventAdmin, 0, 100)
			add(EventServer, 0, 100)
			add(EventSecurity, 1, 100)
			add(EventSecurity, 1, 10)
			for range maxOwnEvents + 7 {
				add(EventOwn, 2, 1)
			}
			if err := s.PruneEvents(ctx, now); err != nil {
				t.Fatal(err)
			}
			if l, err := s.ServerEvents(ctx, "", 0, 100); err != nil || len(l) != 3 {
				t.Fatalf("server's: %d %v, want 3", len(l), err)
			}
			if l, err := s.UserEvents(ctx, 1, 0, 100); err != nil || len(l) != 1 {
				t.Fatalf("user 1's: %d %v, want 1", len(l), err)
			}
			if l, err := s.UserEvents(ctx, 2, 0, 5000); err != nil || len(l) != maxOwnEvents {
				t.Fatalf("user 2's: %d %v, want %d", len(l), err, maxOwnEvents)
			}
		})
	}
}

// A backup leaves a line while the server runs, and none in a database that
// isn't there.
func TestNoteEvent(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	db := filepath.Join(dir, "live.db")
	st, err := OpenSQLite(db, KeySource{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := NoteEvent(ctx, db, Event{Kind: EventServer, Action: "server.backup", Detail: "1.0 MB"}); err != nil {
		t.Fatal(err)
	}
	if l, err := st.ServerEvents(ctx, EventServer, 0, 10); err != nil || len(l) != 1 || l[0].Detail != "1.0 MB" {
		t.Fatalf("%+v %v", l, err)
	}
	missing := filepath.Join(dir, "missing.db")
	if err := NoteEvent(ctx, missing, Event{Kind: EventServer, Action: "x"}); err == nil {
		t.Fatal("made a database to write in")
	}
}
