package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

func TestTodayIsTheirs(t *testing.T) {
	srv, st := newServer(t, Config{})
	ctx := context.Background()
	u, key, err := st.CreateUser(ctx, "ada")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetPrefs(ctx, u.ID, store.Prefs{WeeklyGoalMinutes: 60}); err != nil {
		t.Fatal(err)
	}
	browser := signInBrowser(t, srv.URL, `{"api_key":"`+key+`"}`)
	// When a person's day began, as the editor's status bar sees it.
	began := func(query string) string {
		t.Helper()
		code, body := do(t, "GET", srv.URL+"/api/v1/users/current/status_bar/today"+query, key, "")
		if code != 200 {
			t.Fatalf("status bar: %d %s", code, body)
		}
		var today struct {
			Data struct {
				Range struct{ Start string }
			}
		}
		if err := json.Unmarshal([]byte(body), &today); err != nil {
			t.Fatal(err)
		}
		return today.Data.Range.Start
	}
	midnight := func(zone string) string {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		n := time.Now().In(loc)
		return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, loc).UTC().Format(time.RFC3339)
	}
	// One of these is always on another date than the server.
	for _, zone := range []string{"Pacific/Kiritimati", "Pacific/Pago_Pago", "Africa/Nairobi"} {
		if got, want := began("?timezone="+zone), midnight(zone); got != want {
			t.Errorf("sent %s: began %s, want %s", zone, got, want)
		}
		// An editor that doesn't say gets the zone the browser saved.
		if code, body := sendJSON(t, browser, "PUT", srv.URL+"/api/account/timezone", `{"timezone":"`+zone+`"}`); code != 204 {
			t.Fatalf("save %s: %d %v", zone, code, body)
		}
		if got, want := began(""), midnight(zone); got != want {
			t.Errorf("saved %s: began %s, want %s", zone, got, want)
		}
		if _, me := do(t, "GET", srv.URL+"/api/auth/me", key, ""); !strings.Contains(me, `"timezone":"`+zone+`"`) {
			t.Errorf("me says %s", me)
		}
	}
	for _, bad := range []string{"", "Local", "Mars/Olympus"} {
		if code, _ := sendJSON(t, browser, "PUT", srv.URL+"/api/account/timezone", `{"timezone":"`+bad+`"}`); code != 400 {
			t.Errorf("saved %q: %d", bad, code)
		}
	}
	if p, _ := st.Prefs(ctx, u.ID); p.WeeklyGoalMinutes != 60 {
		t.Error("saving the zone lost the weekly goal")
	}
	// Someone with no choices saved yet.
	b, _, err := st.CreateUser(ctx, "grace")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetTimezone(ctx, b.ID, "Africa/Nairobi"); err != nil {
		t.Fatal(err)
	}
	if p, _ := st.Prefs(ctx, b.ID); p.Timezone != "Africa/Nairobi" {
		t.Errorf("a new person's zone: %+v", p)
	}
}
