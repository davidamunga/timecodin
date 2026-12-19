package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// client is a cookie-holding browser against srv.
type client struct {
	t   *testing.T
	srv *httptest.Server
	c   *http.Client
}

func newClient(t *testing.T, srv *httptest.Server) *client {
	return &client{t: t, srv: srv, c: &http.Client{Jar: newJar()}}
}

func (c *client) call(method, path, body string) (int, string) {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.srv.URL+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.c.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func (c *client) must(want int, method, path, body string) string {
	c.t.Helper()
	code, out := c.call(method, path, body)
	if code != want {
		c.t.Fatalf("%s %s: want %d, got %d: %s", method, path, want, code, out)
	}
	return out
}

func accountServer(t *testing.T) *httptest.Server {
	st := openTestStore(t)
	t.Cleanup(func() { st.Close() })
	srv := httptest.NewServer(New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{AllowSignup: true}).Handler())
	t.Cleanup(srv.Close)
	return srv
}

func TestAccount(t *testing.T) {
	srv := accountServer(t)
	a := newClient(t, srv)
	var reg struct {
		APIKey string `json:"api_key"`
	}
	json.Unmarshal([]byte(a.must(201, "POST", "/api/auth/register", `{"username":"kim","password":"first-pass"}`)), &reg)
	if reg.APIKey == "" {
		t.Fatal("no key at signup")
	}
	// Signup leaves the browser signed in; open a second session elsewhere.
	other := newClient(t, srv)
	other.must(200, "POST", "/api/auth/login", `{"username":"kim","password":"first-pass"}`)

	if out := a.must(200, "GET", "/api/account", ""); !strings.Contains(out, `"has_password":true`) {
		t.Fatalf("account: %s", out)
	}

	// Rotating the key needs the password, and retires the old key.
	a.must(403, "POST", "/api/account/key", `{"password":"wrong-pass"}`)
	var rot struct {
		APIKey string `json:"api_key"`
	}
	json.Unmarshal([]byte(a.must(200, "POST", "/api/account/key", `{"password":"first-pass"}`)), &rot)
	if rot.APIKey == "" || rot.APIKey == reg.APIKey {
		t.Fatal("key did not change")
	}
	if code, _ := do(t, "GET", srv.URL+"/api/v1/users/current/statusbar/today", reg.APIKey, ""); code != 401 {
		t.Fatalf("old key still works: %d", code)
	}
	if code, _ := do(t, "GET", srv.URL+"/api/v1/users/current/statusbar/today", rot.APIKey, ""); code != 200 {
		t.Fatalf("new key rejected: %d", code)
	}

	// Changing the password signs out other sessions but keeps this one.
	a.must(400, "PUT", "/api/account/password", `{"current":"first-pass","new":"short"}`)
	a.must(204, "PUT", "/api/account/password", `{"current":"first-pass","new":"second-pass"}`)
	a.must(200, "GET", "/api/auth/me", "")
	other.must(401, "GET", "/api/auth/me", "")
	newClient(t, srv).must(401, "POST", "/api/auth/login", `{"username":"kim","password":"first-pass"}`)
	newClient(t, srv).must(200, "POST", "/api/auth/login", `{"username":"kim","password":"second-pass"}`)

	// The sole owner of a shared org cannot delete their account.
	a.must(201, "POST", "/api/orgs", `{"slug":"kimco","name":"Kim Co"}`)
	a.must(400, "DELETE", "/api/account", `{"password":"second-pass","confirm":"nope"}`)
	if out := a.must(409, "DELETE", "/api/account", `{"password":"second-pass","confirm":"kim"}`); !strings.Contains(out, "Kim Co") {
		t.Fatalf("expected the blocking org named: %s", out)
	}
	a.must(204, "DELETE", "/api/orgs/kimco", "")
	a.must(204, "DELETE", "/api/account", `{"password":"second-pass","confirm":"kim"}`)
	a.must(401, "GET", "/api/auth/me", "")
	if code, _ := do(t, "GET", srv.URL+"/api/v1/users/current/statusbar/today", rot.APIKey, ""); code != 401 {
		t.Fatalf("deleted account's key still works: %d", code)
	}
	// The username, and its personal org slug, are free again.
	newClient(t, srv).must(201, "POST", "/api/auth/register", `{"username":"kim","password":"third-pass"}`)
}

func TestRevokeSessions(t *testing.T) {
	srv := accountServer(t)
	a := newClient(t, srv)
	a.must(201, "POST", "/api/auth/register", `{"username":"lee","password":"lee-password"}`)
	b := newClient(t, srv)
	b.must(200, "POST", "/api/auth/login", `{"username":"lee","password":"lee-password"}`)
	a.must(204, "POST", "/api/account/sessions/revoke", `{}`)
	a.must(200, "GET", "/api/auth/me", "")
	b.must(401, "GET", "/api/auth/me", "")
}
