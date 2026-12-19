package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/davidamunga/timecodin/internal/demo"
)

func TestDemo(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	t.Cleanup(func() { st.Close() })

	now := time.Now()
	if err := demo.Seed(ctx, st, now); err != nil {
		t.Fatal(err)
	}
	u, _, err := st.UserForLogin(ctx, demo.Username)
	if err != nil {
		t.Fatal(err)
	}
	year := float64(now.AddDate(-1, 0, -1).Unix())
	first, _ := st.Heartbeats(ctx, u.ID, year, float64(now.Unix())+1)
	if len(first) < 1000 {
		t.Fatalf("expected about a year of heartbeats, got %d", len(first))
	}

	// Seeding again on the next start adds nothing that already exists.
	if err := demo.Seed(ctx, st, now); err != nil {
		t.Fatal(err)
	}
	again, _ := st.Heartbeats(ctx, u.ID, year, float64(now.Unix())+1)
	if len(again) != len(first) {
		t.Fatalf("reseeding changed heartbeats: %d -> %d", len(first), len(again))
	}

	cfg := Config{Demo: &DemoAccount{Username: demo.Username, Password: demo.Password, Org: demo.OrgSlug}}
	srv := httptest.NewServer(New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), cfg).Handler())
	t.Cleanup(srv.Close)
	c := &http.Client{Jar: newJar()}
	call := func(method, path, body string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	if code, body := call("GET", "/api/auth/config", ""); code != 200 || !strings.Contains(body, `"password":"`+demo.Password+`"`) {
		t.Fatalf("config: %d %s", code, body)
	}
	if code, body := call("POST", "/api/auth/login", `{"username":"demo","password":"`+demo.Password+`"}`); code != 200 {
		t.Fatalf("login: %d %s", code, body)
	}

	end := now.Format(time.DateOnly)
	start := now.AddDate(0, 0, -29).Format(time.DateOnly)
	code, body := call("GET", "/api/orgs/acme/summaries?start="+start+"&end="+end, "")
	if code != 200 {
		t.Fatalf("summaries: %d %s", code, body)
	}
	var s struct {
		Members []struct{ Username string } `json:"members"`
		Total   struct{ Seconds float64 }   `json:"cumulative_total"`
	}
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatal(err)
	}
	if len(s.Members) != 4 || s.Total.Seconds < 3600 {
		t.Fatalf("expected 4 members with time, got %d members and %.0fs", len(s.Members), s.Total.Seconds)
	}

	// The shared account cannot change anything.
	if code, _ := call("PATCH", "/api/orgs/acme", `{"name":"Hijacked"}`); code != http.StatusForbidden {
		t.Fatalf("demo PATCH should be forbidden, got %d", code)
	}
	if code, _ := call("POST", "/api/orgs", `{"slug":"spam","name":"Spam"}`); code != http.StatusForbidden {
		t.Fatalf("demo org create should be forbidden, got %d", code)
	}
	if code, body := call("GET", "/api/auth/me", ""); code != 200 || !strings.Contains(body, `"demo":true`) {
		t.Fatalf("me: %d %s", code, body)
	}
}
