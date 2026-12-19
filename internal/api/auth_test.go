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

	"github.com/davidamunga/timecodin/internal/store"
)

func newServer(t *testing.T, cfg Config) (*httptest.Server, store.Store) {
	t.Helper()
	st := openTestStore(t)
	t.Cleanup(func() { st.Close() })
	srv := httptest.NewServer(New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), cfg).Handler())
	t.Cleanup(srv.Close)
	return srv, st
}

func postJSON(t *testing.T, c *http.Client, url, body string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func TestSignupDisabledByDefault(t *testing.T) {
	srv, _ := newServer(t, Config{})
	resp, _ := postJSON(t, srv.Client(), srv.URL+"/api/auth/register", `{"username":"alice","password":"correct horse"}`)
	if resp.StatusCode != 403 {
		t.Fatalf("signup should be disabled: %d", resp.StatusCode)
	}
}

func TestRegisterLoginLogoutFlow(t *testing.T) {
	srv, _ := newServer(t, Config{AllowSignup: true})
	jar := newJar()
	c := &http.Client{Jar: jar}

	// Validation.
	for _, bad := range []string{
		`{"username":"ab","password":"correct horse"}`,        // too short
		`{"username":"current","password":"correct horse"}`,   // reserved
		`{"username":"Bad Name!","password":"correct horse"}`, // charset
		`{"username":"alice","password":"short"}`,             // weak password
	} {
		if resp, _ := postJSON(t, c, srv.URL+"/api/auth/register", bad); resp.StatusCode != 400 {
			t.Fatalf("%s accepted: %d", bad, resp.StatusCode)
		}
	}

	resp, body := postJSON(t, c, srv.URL+"/api/auth/register", `{"username":"Alice","password":"correct horse"}`)
	if resp.StatusCode != 201 {
		t.Fatalf("register: %d %s", resp.StatusCode, body)
	}
	var reg struct {
		Username string `json:"username"`
		APIKey   string `json:"api_key"`
	}
	json.Unmarshal([]byte(body), &reg)
	if reg.Username != "alice" || len(reg.APIKey) != 36 {
		t.Fatalf("register body: %s", body)
	}
	cookie := resp.Header.Get("Set-Cookie")
	if !strings.Contains(cookie, "HttpOnly") || !strings.Contains(cookie, "SameSite=Lax") {
		t.Fatalf("session cookie not hardened: %s", cookie)
	}
	if resp, _ := postJSON(t, c, srv.URL+"/api/auth/register", `{"username":"alice","password":"another pass"}`); resp.StatusCode != 409 {
		t.Fatalf("duplicate username: %d", resp.StatusCode)
	}

	// The cookie from register authenticates data endpoints.
	if r, _ := c.Get(srv.URL + "/api/v1/users/current/durations"); r.StatusCode != 200 {
		t.Fatalf("cookie auth: %d", r.StatusCode)
	}
	// Logout invalidates it server-side.
	if r, _ := postJSON(t, c, srv.URL+"/api/auth/logout", `{}`); r.StatusCode != 204 {
		t.Fatalf("logout: %d", r.StatusCode)
	}
	if r, _ := (&http.Client{}).Get(srv.URL + "/api/auth/me"); r.StatusCode != 401 {
		t.Fatalf("anonymous me: %d", r.StatusCode)
	}

	// Login by password, wrong password, and by API key.
	c2 := &http.Client{Jar: newJar()}
	if r, _ := postJSON(t, c2, srv.URL+"/api/auth/login", `{"username":"alice","password":"wrong pass!"}`); r.StatusCode != 401 {
		t.Fatalf("wrong password: %d", r.StatusCode)
	}
	if r, _ := postJSON(t, c2, srv.URL+"/api/auth/login", `{"username":"alice","password":"correct horse"}`); r.StatusCode != 200 {
		t.Fatalf("login: %d", r.StatusCode)
	}
	if r, _ := c2.Get(srv.URL + "/api/auth/me"); r.StatusCode != 200 {
		t.Fatalf("me after login: %d", r.StatusCode)
	}
	c3 := &http.Client{Jar: newJar()}
	if r, _ := postJSON(t, c3, srv.URL+"/api/auth/login", `{"api_key":"`+reg.APIKey+`"}`); r.StatusCode != 200 {
		t.Fatalf("api key login: %d", r.StatusCode)
	}
}

func TestLoginRequiresJSONContentType(t *testing.T) {
	srv, _ := newServer(t, Config{AllowSignup: true})
	req, _ := http.NewRequest("POST", srv.URL+"/api/auth/login", strings.NewReader(`username=a&password=b`))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, _ := http.DefaultClient.Do(req)
	if resp.StatusCode != 415 {
		t.Fatalf("form post accepted: %d", resp.StatusCode)
	}
}

func TestLoginBruteForceLimited(t *testing.T) {
	srv, st := newServer(t, Config{})
	st.CreateUser(context.Background(), "alice")
	var last int
	for i := 0; i < maxFailures+2; i++ {
		resp, _ := postJSON(t, srv.Client(), srv.URL+"/api/auth/login", `{"username":"alice","password":"nope nope"}`)
		last = resp.StatusCode
	}
	if last != 429 {
		t.Fatalf("expected 429 after repeated failures, got %d", last)
	}
}

func TestSummaries(t *testing.T) {
	srv, st := newServer(t, Config{})
	u, key, _ := st.CreateUser(context.Background(), "tester")
	loc := time.UTC
	day := time.Date(2026, 12, 10, 12, 0, 0, 0, loc)
	hb := func(off int, project, lang string) map[string]any {
		return map[string]any{"entity": "/f", "type": "file", "time": float64(day.Unix()) + float64(off),
			"project": project, "language": lang}
	}
	b, _ := json.Marshal([]map[string]any{
		hb(0, "timecodin", "Go"), hb(60, "timecodin", "Go"), hb(120, "web", "TypeScript"), hb(180, "web", "TypeScript"),
	})
	if code, resp := do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats.bulk", key, string(b)); code != 201 {
		t.Fatalf("seed: %d %s", code, resp)
	}
	_ = u

	code, body := do(t, "GET", srv.URL+"/api/v1/users/current/summaries?start=2026-12-09&end=2026-12-11&timezone=UTC", key, "")
	if code != 200 {
		t.Fatalf("summaries: %d %s", code, body)
	}
	var out struct {
		Data []struct {
			Date         string  `json:"date"`
			TotalSeconds float64 `json:"total_seconds"`
			Projects     []struct {
				Name         string  `json:"name"`
				TotalSeconds float64 `json:"total_seconds"`
			} `json:"projects"`
			Languages []struct {
				Name string `json:"name"`
			} `json:"languages"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil || len(out.Data) != 3 {
		t.Fatalf("shape: %v %s", err, body)
	}
	d := out.Data[1]
	if d.Date != "2026-12-10" || d.TotalSeconds != 180 || len(d.Projects) != 2 ||
		d.Projects[0].Name != "timecodin" || d.Projects[0].TotalSeconds != 120 {
		t.Fatalf("day summary: %+v", d)
	}
	if out.Data[0].TotalSeconds != 0 || out.Data[2].TotalSeconds != 0 {
		t.Fatalf("empty days should be zero: %+v", out.Data)
	}

	for _, q := range []string{"start=bogus", "end=2020-01-01&start=2021-01-01", "start=2020-01-01&end=2024-01-01", "timezone=Nope/Nope"} {
		if code, _ := do(t, "GET", srv.URL+"/api/v1/users/current/summaries?"+q, key, ""); code != 400 {
			t.Fatalf("%q should be 400, got %d", q, code)
		}
	}
}
