package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/davidamunga/timecodin/internal/store"
)

func TestGoalAlert(t *testing.T) {
	ctx := context.Background()
	var mu sync.Mutex
	var got []string
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		got = append(got, body["text"])
		mu.Unlock()
	}))
	t.Cleanup(hook.Close)

	st := openTestStore(t)
	t.Cleanup(func() { st.Close() })
	srv := New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{ForwardPrivate: true})
	u, _, _ := st.CreateUser(ctx, "kim")
	berlin, _ := time.LoadLocation("Europe/Berlin")
	// Two hours on "api" on Tuesday, March 3, 2026.
	var hbs []heartbeat.Heartbeat
	start := time.Date(2026, 3, 3, 10, 0, 0, 0, berlin)
	for i := 0; i <= 60; i++ {
		hbs = append(hbs, heartbeat.Heartbeat{Entity: "/src/api/main.go", Type: "file", Time: float64(start.Add(time.Duration(i) * 2 * time.Minute).Unix()), Project: "api", Language: "Go"})
	}
	st.InsertHeartbeats(ctx, u.ID, hbs)
	st.SetPrefs(ctx, u.ID, store.Prefs{WeeklyGoalMinutes: 20 * 60, Timezone: "Europe/Berlin", DigestURL: hook.URL, DigestEnabled: true, DigestSentWeek: "2026-03-02"})
	st.SetProjectGoal(ctx, u.ID, "api", 5*60) // 2h of 5h: only 25 minutes behind, not mentioned
	st.SetProjectGoal(ctx, u.ID, "web", 3*60) // nothing yet: behind

	srv.DigestOnce(ctx, time.Date(2026, 3, 4, 12, 0, 0, 0, berlin)) // Wednesday
	srv.DigestOnce(ctx, time.Date(2026, 3, 5, 8, 59, 0, 0, berlin)) // Thursday, too early
	if len(got) != 0 {
		t.Fatalf("sent early: %q", got)
	}
	srv.DigestOnce(ctx, time.Date(2026, 3, 5, 9, 5, 0, 0, berlin))
	srv.DigestOnce(ctx, time.Date(2026, 3, 5, 15, 0, 0, 0, berlin)) // once a week
	if len(got) != 1 {
		t.Fatalf("want one alert, got %d: %q", len(got), got)
	}
	msg := got[0]
	for _, want := range []string{"Thursday check-in", "behind pace on your weekly goal of 20h", "for the 4 days left", "- web:"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("missing %q in:\n%s", want, msg)
		}
	}
	if strings.Contains(msg, "- api:") {
		t.Fatalf("api is close enough to pace:\n%s", msg)
	}

	// Turned off: the next week stays quiet.
	st.SetGoalAlerts(ctx, u.ID, true, "2026-03-02")
	srv.DigestOnce(ctx, time.Date(2026, 3, 12, 10, 0, 0, 0, berlin))
	for _, m := range got[1:] { // the Monday digest still goes out
		if strings.Contains(m, "check-in") {
			t.Fatalf("alert sent while off: %q", m)
		}
	}
}

func TestPace(t *testing.T) {
	thu := time.Date(2026, 3, 5, 9, 0, 0, 0, time.UTC)
	if p := pace(thu, false); math.Abs(p-(3*24+9)/168.0) > 1e-9 {
		t.Fatalf("pace: %v", p)
	}
	if p := pace(thu, true); math.Abs(p-(3*24+9)/120.0) > 1e-9 {
		t.Fatalf("weekdays pace: %v", p)
	}
	if p := pace(time.Date(2026, 3, 7, 12, 0, 0, 0, time.UTC), true); p != 1 {
		t.Fatalf("saturday with weekends off: %v", p)
	}
	if n := daysLeft(thu, true); n != 2 {
		t.Fatalf("days left: %d", n)
	}
	if n := daysLeft(thu, false); n != 4 {
		t.Fatalf("days left: %d", n)
	}
}
