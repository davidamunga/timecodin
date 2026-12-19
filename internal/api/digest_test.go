package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/davidamunga/timecodin/internal/store"
)

func TestWeeklyDigest(t *testing.T) {
	ctx := context.Background()
	var mu sync.Mutex
	var got []map[string]string
	status := http.StatusOK
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		got = append(got, body)
		w.WriteHeader(status)
		mu.Unlock()
	}))
	t.Cleanup(hook.Close)
	posts := func() int { mu.Lock(); defer mu.Unlock(); return len(got) }

	st := openTestStore(t)
	t.Cleanup(func() { st.Close() })
	srv := New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{ForwardPrivate: true})
	u, _, err := st.CreateUser(ctx, "kim")
	if err != nil {
		t.Fatal(err)
	}
	berlin, _ := time.LoadLocation("Europe/Berlin")
	// Two hours on "api" on Tuesday of the week of March 2, 2026.
	var hbs []heartbeat.Heartbeat
	start := time.Date(2026, 3, 3, 10, 0, 0, 0, berlin)
	for i := 0; i <= 60; i++ {
		hbs = append(hbs, heartbeat.Heartbeat{Entity: "/src/api/main.go", Type: "file", Time: float64(start.Add(time.Duration(i) * 2 * time.Minute).Unix()), Project: "api", Language: "Go"})
	}
	if _, _, err := st.InsertHeartbeats(ctx, u.ID, hbs); err != nil {
		t.Fatal(err)
	}
	if err := st.SetPrefs(ctx, u.ID, store.Prefs{WeeklyGoalMinutes: 60, Timezone: "Europe/Berlin", DigestURL: hook.URL, DigestEnabled: true, DigestSentWeek: "2026-03-02"}); err != nil {
		t.Fatal(err)
	}

	// Switched on in the week of March 2: nothing until the next Monday at
	// 09:00 in the user's own zone.
	srv.DigestOnce(ctx, time.Date(2026, 3, 8, 20, 0, 0, 0, berlin))
	srv.DigestOnce(ctx, time.Date(2026, 3, 9, 8, 59, 0, 0, berlin))
	if posts() != 0 {
		t.Fatalf("sent too early: %d", posts())
	}
	srv.DigestOnce(ctx, time.Date(2026, 3, 9, 9, 5, 0, 0, berlin))
	if posts() != 1 {
		t.Fatalf("want one digest, got %d", posts())
	}
	msg := got[0]["text"]
	for _, want := range []string{"Your week in code, Mar 2 to Mar 8", "Coded 2h 0m", "Weekly goal of 1h 0m: reached", "Most time on api 2h 0m"} {
		if !strings.Contains(msg, want) {
			t.Errorf("digest lacks %q:\n%s", want, msg)
		}
	}
	if got[0]["content"] != msg {
		t.Errorf("Discord field differs from Slack field")
	}
	// Once a week only.
	srv.DigestOnce(ctx, time.Date(2026, 3, 9, 9, 15, 0, 0, berlin))
	srv.DigestOnce(ctx, time.Date(2026, 3, 11, 12, 0, 0, 0, berlin))
	if posts() != 1 {
		t.Fatalf("sent twice in a week: %d", posts())
	}

	// A failing webhook is tried a few times, then left until next week.
	mu.Lock()
	status = http.StatusInternalServerError
	mu.Unlock()
	for i := range 6 {
		srv.DigestOnce(ctx, time.Date(2026, 3, 16, 9, 10*(i+1), 0, 0, berlin))
	}
	if posts() != 1+digestAttempts {
		t.Fatalf("want %d attempts, got %d", digestAttempts, posts()-1)
	}
	p, _ := st.Prefs(ctx, u.ID)
	if p.DigestSentWeek != "2026-03-16" {
		t.Fatalf("week not marked after giving up: %q", p.DigestSentWeek)
	}
}

func TestDigestTestEndpoint(t *testing.T) {
	var hits int
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++ }))
	t.Cleanup(hook.Close)
	st := openTestStore(t)
	t.Cleanup(func() { st.Close() })
	srv := httptest.NewServer(New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{AllowSignup: true}).Handler())
	t.Cleanup(srv.Close)
	a := newClient(t, srv)
	a.must(201, "POST", "/api/auth/register", `{"username":"ana","password":"ana-password"}`)

	a.must(400, "POST", "/api/account/prefs/digest-test", "")
	// Plain http is refused on a public instance.
	a.must(400, "PUT", "/api/account/prefs", `{"digest_url":"`+hook.URL+`"}`)
	// An https address that resolves to this machine is refused when sending.
	a.must(200, "PUT", "/api/account/prefs", `{"digest_url":"https://127.0.0.1:1/hook","digest_enabled":true}`)
	out := a.must(502, "POST", "/api/account/prefs/digest-test", "")
	if !strings.Contains(out, "private network") || hits != 0 {
		t.Fatalf("private address not blocked: %s", out)
	}
}
