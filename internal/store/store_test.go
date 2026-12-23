package store

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
)

// The same behavioural contract runs against every backend. Set
// TIMECODIN_TEST_PG_DSN to a throwaway Postgres database to include Postgres.
func backends(t *testing.T) map[string]func(*testing.T) Store {
	m := map[string]func(*testing.T) Store{
		"sqlite": func(t *testing.T) Store {
			s, err := OpenSQLite(":memory:", KeySource{})
			if err != nil {
				t.Fatal(err)
			}
			return s
		},
	}
	if dsn := os.Getenv("TIMECODIN_TEST_PG_DSN"); dsn != "" {
		m["postgres"] = func(t *testing.T) Store {
			s, err := OpenPostgres(context.Background(), dsn, KeySource{Value: testKey})
			if err != nil {
				t.Fatal(err)
			}
			ps := s.(*pgStore)
			if _, err := ps.pool.Exec(context.Background(), `TRUNCATE heartbeats, users, orgs, server_events RESTART IDENTITY CASCADE`); err != nil {
				t.Fatal(err)
			}
			return s
		}
	}
	return m
}

func TestStoreContract(t *testing.T) {
	for name, open := range backends(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			s := open(t)
			defer s.Close()

			if n, _ := s.UserCount(ctx); n != 0 {
				t.Fatalf("fresh store has %d users", n)
			}
			u, key, err := s.CreateUser(ctx, "alice")
			if err != nil || key == "" {
				t.Fatalf("create user: %v", err)
			}
			if got, err := s.UserByAPIKey(ctx, key); err != nil || got.ID != u.ID {
				t.Fatalf("lookup: %v %v", got, err)
			}
			if _, err := s.UserByAPIKey(ctx, "wrong"); err != ErrNotFound {
				t.Fatalf("bad key: %v", err)
			}
			if _, _, err := s.CreateUser(ctx, "alice"); err == nil {
				t.Fatal("duplicate username accepted")
			}

			lines := 42
			in := []heartbeat.Heartbeat{
				{Time: 100, Entity: "/a.go", Type: "file", Category: "coding", Project: "p", Language: "Go",
					Dependencies: heartbeat.Deps{"fmt", "os"}, Lines: &lines, IsWrite: true, Editor: "vscode", OS: "darwin"},
				{Time: 160.5, Entity: "/b.go", Type: "file", Category: "coding", Project: "p"},
			}
			ids, added, err := s.InsertHeartbeats(ctx, u.ID, in)
			if err != nil || len(ids) != 2 || ids[0] == ids[1] || added != 2 {
				t.Fatalf("insert: %v added=%d %v", ids, added, err)
			}
			// Duplicates return the existing ids, add no rows, and are not counted.
			again, added, err := s.InsertHeartbeats(ctx, u.ID, in)
			if err != nil || again[0] != ids[0] || again[1] != ids[1] || added != 0 {
				t.Fatalf("dedup: %v added=%d %v (first %v)", again, added, err, ids)
			}
			// A batch mixing one new and one known heartbeat counts only the new one.
			// (Its new heartbeat sits far outside the ranges read below.)
			mixed := []heartbeat.Heartbeat{in[0], {Time: 50_000, Entity: "/c.go", Type: "file", Category: "coding"}}
			if _, added, err := s.InsertHeartbeats(ctx, u.ID, mixed); err != nil || added != 1 {
				t.Fatalf("mixed: added=%d %v", added, err)
			}

			got, err := s.Heartbeats(ctx, u.ID, 0, 1000)
			if err != nil || len(got) != 2 {
				t.Fatalf("read: %v %v", got, err)
			}
			a := got[0]
			if a.Entity != "/a.go" || a.Language != "Go" || !a.IsWrite || a.Editor != "vscode" ||
				a.Lines == nil || *a.Lines != 42 || len(a.Dependencies) != 2 || a.Dependencies[1] != "os" {
				t.Fatalf("roundtrip mismatch: %+v", a)
			}
			if got[1].Lines != nil || got[1].Time != 160.5 {
				t.Fatalf("second heartbeat: %+v", got[1])
			}
			if sub, _ := s.Heartbeats(ctx, u.ID, 150, 1000); len(sub) != 1 {
				t.Fatalf("range filter: %d", len(sub))
			}

			// Passwords and sessions.
			if _, hash, err := s.UserForLogin(ctx, "alice"); err != nil || hash != "" {
				t.Fatalf("fresh user login: %q %v", hash, err)
			}
			if err := s.SetPassword(ctx, u.ID, "hash123"); err != nil {
				t.Fatal(err)
			}
			if lu, hash, err := s.UserForLogin(ctx, "alice"); err != nil || hash != "hash123" || lu.ID != u.ID {
				t.Fatalf("login lookup: %v %q %v", lu, hash, err)
			}
			if _, _, err := s.UserForLogin(ctx, "nobody"); err != ErrNotFound {
				t.Fatalf("unknown login: %v", err)
			}
			tok, err := s.CreateSession(ctx, u.ID, time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			if su, err := s.UserBySession(ctx, tok); err != nil || su.ID != u.ID {
				t.Fatalf("session lookup: %v %v", su, err)
			}
			if _, err := s.UserBySession(ctx, "bogus"); err != ErrNotFound {
				t.Fatalf("bogus session: %v", err)
			}
			expired, _ := s.CreateSession(ctx, u.ID, -time.Minute)
			if _, err := s.UserBySession(ctx, expired); err != ErrNotFound {
				t.Fatalf("expired session accepted: %v", err)
			}
			_ = s.DeleteSession(ctx, tok)
			if _, err := s.UserBySession(ctx, tok); err != ErrNotFound {
				t.Fatalf("deleted session still valid: %v", err)
			}

			// Another user must not see these heartbeats.
			bob, _, _ := s.CreateUser(ctx, "bob")
			if other, _ := s.Heartbeats(ctx, bob.ID, 0, 1000); len(other) != 0 {
				t.Fatal("heartbeats leaked across users")
			}
		})
	}
}
