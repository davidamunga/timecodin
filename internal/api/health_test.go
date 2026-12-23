package api

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

func TestHealth(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	srv, st := newServer(t, Config{AllowSignup: true, DataDir: dir, BackupDirs: []string{filepath.Join(dir, "missing"), dir},
		MaxDatabaseBytes: 1 << 40, Mail: &inbox{}, MailDailyLimit: 100, PublicURL: "https://time.example.com"})
	root := newClient(t, srv)
	root.must(201, "POST", "/api/auth/register", `{"username":"root","password":"root-password"}`)
	read := func(want ...string) health {
		t.Helper()
		var h health
		if err := json.Unmarshal([]byte(root.must(200, "GET", "/api/admin/health", "")), &h); err != nil {
			t.Fatal(err)
		}
		// How full this computer's disk is isn't the test's business.
		h.Problems = slices.DeleteFunc(h.Problems, func(p string) bool { return p == problemDisk })
		if !slices.Equal(h.Problems, want) {
			t.Fatalf("problems %v, want %v", h.Problems, want)
		}
		return h
	}
	h := read(problemNoBackup, problemOneStep)
	if h.Database == 0 || h.StartedAt == 0 || !h.Backups || h.Mail == nil || h.Mail.Limit != 100 {
		t.Fatalf("%+v", h)
	}

	// A copy in the folder counts, and so does one the log knows of.
	copied := filepath.Join(dir, "timecodin-1.db")
	if err := os.WriteFile(copied, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-72 * time.Hour)
	if err := os.Chtimes(copied, old, old); err != nil {
		t.Fatal(err)
	}
	if h := read(problemOldBackup, problemOneStep); h.LastBackup != old.Unix() {
		t.Fatalf("last backup %d", h.LastBackup)
	}
	if err := st.AddEvent(ctx, store.Event{Kind: store.EventServer, Action: "server.backup"}); err != nil {
		t.Fatal(err)
	}
	read(problemOneStep)

	now := time.Now()
	for range 2 {
		if err := st.QueueMail(ctx, store.Mail{Kind: store.MailAccount, To: "a@example.com", Subject: "s", Body: "b"}); err != nil {
			t.Fatal(err)
		}
	}
	due, err := st.DueMail(ctx, now.Add(time.Minute), 10)
	if err != nil || len(due) != 2 {
		t.Fatalf("%d %v", len(due), err)
	}
	if err := st.MailFailed(ctx, due[0].ID, time.Time{}, "no such person"); err != nil {
		t.Fatal(err)
	}
	if err := st.AddEvent(ctx, store.Event{Kind: store.EventSecurity, Action: "signin.password_wrong"}); err != nil {
		t.Fatal(err)
	}
	if h := read(problemMailFailed, problemGuessing, problemOneStep); h.Mail.Waiting != 1 || h.Mail.Failed != 1 || h.Guessed != 1 {
		t.Fatalf("%+v %+v", h, h.Mail)
	}
	late, err := New(st, nil, Config{Mail: &inbox{}, MaxDatabaseBytes: 1}).health(ctx, now.Add(2*time.Hour))
	if err != nil || !slices.Equal(late.Problems, []string{problemDatabase, problemMailFailed, problemMailWaiting, problemGuessing}) {
		t.Fatalf("%v %v", late.Problems, err)
	}
	if late.Disk != nil || late.Backups { // as on Postgres
		t.Fatalf("%+v", late)
	}

	other := newClient(t, srv)
	other.must(201, "POST", "/api/auth/register", `{"username":"other","password":"other-password"}`)
	other.must(403, "GET", "/api/admin/health", "")
}
