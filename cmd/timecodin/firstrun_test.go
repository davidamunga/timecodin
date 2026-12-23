package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/davidamunga/timecodin/internal/client"
	"github.com/davidamunga/timecodin/internal/store"
)

func TestFirstRun(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	t.Setenv("TIMECODIN_CONFIG", filepath.Join(dir, "config"))
	t.Setenv("TIMECODIN_API_URL", "")
	t.Setenv("TIMECODIN_API_KEY", "")
	st, err := store.Open(ctx, filepath.Join(dir, "t.db"), store.KeySource{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const base = "http://127.0.0.1:8080"
	begin := func() firstRun {
		t.Helper()
		run, err := beginFirstRun(ctx, st, "ada", base)
		if err != nil {
			t.Fatal(err)
		}
		return run
	}

	run := begin()
	if run.key == "" || run.user != "ada" || !strings.HasPrefix(run.link, base+"/start#token=") || !strings.HasSuffix(run.link, run.visit.Token) || len(run.visit.Token) != 64 {
		t.Fatalf("first start: %+v", run)
	}
	if err := run.connectHere(ctx, st, base); err != nil || !run.connected {
		t.Fatal("did not connect this computer:", err)
	}
	saved := client.LoadConfig()
	if saved.APIURL != base+"/api/v1" {
		t.Fatalf("sends to %q", saved.APIURL)
	}
	if u, err := st.UserByAPIKey(ctx, saved.APIKey); err != nil || u.ID != run.visit.UserID {
		t.Fatal("the saved key is not that person's:", err)
	}

	// A computer that already sends its time somewhere is left alone.
	again := run
	again.connected = false
	if err := again.connectHere(ctx, st, "http://127.0.0.1:9999"); err != nil || again.connected || client.LoadConfig() != saved {
		t.Fatal("changed where this computer sends its time")
	}

	// Lost the link? Starting again makes another, and no second account.
	next := begin()
	if next.key != "" || next.link == "" || next.link == run.link || next.visit.UserID != run.visit.UserID {
		t.Fatalf("second start: %+v", next)
	}
	// With a password there is another way in, so no more links.
	if err := st.SetPassword(ctx, run.visit.UserID, "a hash"); err != nil {
		t.Fatal(err)
	}
	if done := begin(); done.visit != nil || done.link != "" {
		t.Fatalf("a link for an account with a password: %+v", done)
	}
}

func TestFirstRunLeavesOthersAlone(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "t.db"), store.KeySource{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, name := range []string{"ada", "grace"} {
		if _, _, err := st.CreateUser(ctx, name); err != nil {
			t.Fatal(err)
		}
	}
	if run, err := beginFirstRun(ctx, st, "linus", "http://x"); err != nil || run.visit != nil {
		t.Fatalf("a link on a server with people on it: %+v %v", run, err)
	}
}
