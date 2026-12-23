package api

import (
	"context"
	"encoding/json"
	"golang.org/x/crypto/bcrypt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// routes reads every route this package registers, from its source, so a
// route added later is checked without anyone remembering to list it.
func routes(t *testing.T) [][2]string {
	t.Helper()
	files, _ := filepath.Glob("*.go")
	plain := regexp.MustCompile(`HandleFunc\("([A-Z]+) (/[^"]*)"`)
	prefixed := regexp.MustCompile(`HandleFunc\("([A-Z]+) "\+p\+"([^"]*)"`)
	var out [][2]string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range plain.FindAllStringSubmatch(string(b), -1) {
			out = append(out, [2]string{m[1], m[2]})
		}
		for _, m := range prefixed.FindAllStringSubmatch(string(b), -1) {
			for _, p := range []string{"/api", "/api/v1", "/api/compat/wakatime/v1"} {
				out = append(out, [2]string{m[1], p + m[2]})
			}
		}
	}
	if len(out) < 80 {
		t.Fatalf("found only %d routes; has registration changed shape?", len(out))
	}
	return out
}

// Routes anyone may call: signing in, public profiles, invite previews,
// the unsubscribe link in report emails, and the install scripts, which a new
// computer reads before it has a key. Leaderboard pictures and the sitemap are open
// too; TestLinkPreviews checks that they show only what is public.
var openRoutes = regexp.MustCompile(`^/api/auth/(register|login|logout|start|config|2fa|verify|passkey|passkey/begin|forgot|reset|reset/peek|oauth/.*)$|^/api/public/|^/api/device/(start|poll)$|^/api/(group-)?invites/\{token\}$|^/api/mail/unsubscribe$|^/install\.(sh|ps1)$|^/share/(leaderboard|groups/)|^/robots\.txt$|^/sitemap\.xml$|^/healthz$|^/metrics$`)

func fill(path string) string {
	r := strings.NewReplacer("{user}", "current", "{org}", "keyholder", "{provider}", "github", "{id}", "1",
		"{token}", "nope", "{username}", "keyholder", "{team}", "core", "{project}", "app", "{range}", "last_7_days")
	return r.Replace(path)
}

// Every route, every kind of sign-in: the editor key reaches only the editor
// routes, a read-only token never changes anything, and nothing outside the
// open routes answers without a sign-in.
func TestEveryRouteChecksHowYouSignedIn(t *testing.T) {
	srv, st := newServer(t, Config{Metrics: true})
	_, key, err := st.CreateUser(context.Background(), "keyholder")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := st.UserByAPIKey(context.Background(), key)
	tok, _, err := st.CreateToken(context.Background(), u.ID, "script")
	if err != nil {
		t.Fatal(err)
	}
	send := func(method, path, auth string) int {
		req, _ := http.NewRequest(method, srv.URL+fill(path), strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		if auth != "" {
			req.Header.Set("Authorization", "Bearer "+auth)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		return resp.StatusCode
	}
	checked := 0
	for _, rt := range routes(t) {
		method, path := rt[0], rt[1]
		if openRoutes.MatchString(path) {
			continue
		}
		checked++
		name := method + " " + path
		if code := send(method, path, ""); code != 401 {
			t.Errorf("%s with no sign-in: %d, want 401", name, code)
		}
		code := send(method, path, key)
		if editorRoute(fill(path)) {
			if code == 401 || code == 403 {
				t.Errorf("%s refused the editor key: %d", name, code)
			}
		} else if code != 403 {
			t.Errorf("%s with the editor key: %d, want 403", name, code)
		}
		if method != "GET" && method != "HEAD" {
			if code := send(method, path, tok); code != 403 {
				t.Errorf("%s with a read-only token: %d, want 403", name, code)
			}
		}
	}
	t.Logf("checked %d routes", checked)
}

func signInBrowser(t *testing.T, srvURL, body string) *http.Client {
	t.Helper()
	b := browser(t)
	resp, err := b.Post(srvURL+"/api/auth/login", "application/json", strings.NewReader(body))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("sign in: %v %v", err, resp)
	}
	resp.Body.Close()
	return b
}

func sendJSON(t *testing.T, c *http.Client, method, url, body string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m
}

// Risky changes need a recent confirmation, and the admin pages need a
// browser: an admin's editor key cannot reset anyone's password.
func TestRiskyChangesAskAgain(t *testing.T) {
	srv, st := newServer(t, Config{AllowSignup: true, Admins: []string{"root"}})
	// The admin's name can't be taken by signing up: it is made on the server.
	made, _, err := st.CreateUser(context.Background(), "root")
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct horse"), bcrypt.MinCost)
	st.SetPassword(context.Background(), made.ID, string(hash))
	_, victimKey, _ := st.CreateUser(context.Background(), "victim")
	victim, _ := st.UserByAPIKey(context.Background(), victimKey)
	root, _, _ := st.UserForLogin(context.Background(), "root")
	rootKey, err := st.RotateAPIKey(context.Background(), root.ID)
	if err != nil {
		t.Fatal(err)
	}
	reset := srv.URL + "/api/admin/users/" + strconv.FormatInt(victim.ID, 10) + "/password"

	// The admin's editor key.
	req, _ := http.NewRequest("POST", reset, strings.NewReader(`{"password":"taken over"}`))
	req.Header.Set("Authorization", "Bearer "+rootKey)
	resp, _ := srv.Client().Do(req)
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("admin action with the editor key: %d, want 403", resp.StatusCode)
	}

	b := signInBrowser(t, srv.URL, `{"username":"root","password":"correct horse"}`)
	later(t, 11*time.Minute)
	code, body := sendJSON(t, b, "POST", reset, `{"password":"taken over"}`)
	if code != 403 || body["confirm"] != true {
		t.Fatalf("stale sign-in: %d %v, want 403 with confirm", code, body)
	}
	if code, _ := sendJSON(t, b, "POST", srv.URL+"/api/auth/confirm", `{"password":"wrong"}`); code != 403 {
		t.Fatalf("confirm with a wrong password: %d", code)
	}
	if code, _ := sendJSON(t, b, "POST", srv.URL+"/api/auth/confirm", `{"password":"correct horse"}`); code != 204 {
		t.Fatalf("confirm: %d", code)
	}
	if code, body := sendJSON(t, b, "POST", reset, `{"password":"a new password"}`); code >= 300 {
		t.Fatalf("after confirming: %d %v", code, body)
	}
	later(t, 22*time.Minute)
	if code, body := sendJSON(t, b, "PUT", srv.URL+"/api/account/forward", `{"url":"https://example.com","api_key":"x"}`); code != 403 || body["confirm"] != true {
		t.Fatalf("forwarding after the confirmation ran out: %d %v", code, body)
	}
}

func TestKeySignInCanBeOff(t *testing.T) {
	srv, st := newServer(t, Config{NoKeySignIn: true})
	_, key, _ := st.CreateUser(context.Background(), "solo")
	if code, _ := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/login", `{"api_key":"`+key+`"}`); code != 403 {
		t.Fatalf("key sign-in when off: %d, want 403", code)
	}
	_, cfg := sendJSON(t, srv.Client(), "GET", srv.URL+"/api/auth/config", "")
	if cfg["key_sign_in"] != false {
		t.Fatalf("config should say key sign-in is off: %v", cfg)
	}
	// Editors still send with it.
	if code, _ := do(t, "GET", srv.URL+"/api/v1/users/current/status_bar/today", key, ""); code != 200 {
		t.Fatalf("editor route: %d", code)
	}
}

func TestWrongKeysAreCountedApart(t *testing.T) {
	srv, _ := newServer(t, Config{AllowSignup: true})
	sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/register", `{"username":"dev","password":"correct horse"}`)
	var code int
	for range keyFailures + 1 {
		code, _ = do(t, "GET", srv.URL+"/api/v1/users/current/status_bar/today", "00000000-0000-4000-8000-000000000000", "")
	}
	if code != 429 {
		t.Fatalf("after %d wrong keys: %d, want 429", keyFailures, code)
	}
	// An old key left in an editor must not lock its owner out of signing in.
	if code, _ := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/login", `{"username":"dev","password":"correct horse"}`); code != 200 {
		t.Fatalf("password sign-in from the same address: %d", code)
	}
}

func TestMetricsNeedATokenFromOutside(t *testing.T) {
	srv, _ := newServer(t, Config{Metrics: true})
	get := func(hdr string) int {
		req, _ := http.NewRequest("GET", srv.URL+"/metrics", nil)
		if hdr != "" {
			req.Header.Set("X-Forwarded-For", hdr)
		}
		resp, _ := srv.Client().Do(req)
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := get(""); code != 200 {
		t.Errorf("from this machine: %d", code)
	}
	if code := get("203.0.113.9"); code != 401 {
		t.Errorf("through a proxy, no token: %d, want 401", code)
	}
}

// An account with no password confirms by signing in through its provider
// again, and only with the account already connected.
func TestConfirmThroughTheProvider(t *testing.T) {
	f := newFakeIssuer(t)
	st := openTestStore(t)
	t.Cleanup(func() { st.Close() })
	cfg := Config{AllowSignup: true, OAuth: []*OAuthProvider{OIDCProvider("oidc", "SSO", f.URL, "timecodin", "shh")}}
	srv := httptest.NewServer(New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), cfg).Handler())
	t.Cleanup(srv.Close)

	b := browser(t)
	signIn(t, b, srv.URL, f, "sub-ana", "")
	later(t, 11*time.Minute)
	if code, body := sendJSON(t, b, "POST", srv.URL+"/api/account/tokens", `{"name":"x"}`); code != 403 || body["confirm"] != true {
		t.Fatalf("stale: %d %v", code, body)
	}
	// Someone else's outside account does not confirm Ana.
	if dest := signIn(t, b, srv.URL, f, "sub-ben", "?confirm=1&return=/somewhere"); !strings.Contains(dest, "confirm_error=") {
		t.Fatalf("another person's account confirmed: %s", dest)
	}
	if dest := signIn(t, b, srv.URL, f, "sub-ana", "?confirm=1&return=//evil.example"); dest != "/" {
		t.Fatalf("a return to another site should land home: %s", dest)
	}
	if code, body := sendJSON(t, b, "POST", srv.URL+"/api/account/tokens", `{"name":"x"}`); code != 201 {
		t.Fatalf("after confirming through the provider: %d %v", code, body)
	}
}

// later moves the confirmation clock forward by d for the rest of the test.
func later(t *testing.T, d time.Duration) {
	t.Helper()
	t.Cleanup(func() { clock = time.Now })
	clock = func() time.Time { return time.Now().Add(d) }
}
