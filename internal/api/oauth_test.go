package api

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// fakeIssuer is a minimal OpenID Connect provider. The test decides which
// person "signs in" by setting next before each round.
type fakeIssuer struct {
	*httptest.Server
	mu         sync.Mutex
	challenges map[string]string // code -> PKCE challenge
	next       string            // subject for the next code
	users      map[string]map[string]any
}

func newFakeIssuer(t *testing.T) *fakeIssuer {
	f := &fakeIssuer{challenges: map[string]string{}, users: map[string]map[string]any{
		"sub-ana": {"sub": "sub-ana", "email": "ana@example.com", "preferred_username": "Ana Lee"},
		"sub-ben": {"sub": "sub-ben", "email": "ben@example.com", "preferred_username": "ben"},
	}}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{
			"authorization_endpoint": f.URL + "/auth", "token_endpoint": f.URL + "/token", "userinfo_endpoint": f.URL + "/userinfo",
		})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		f.mu.Lock()
		challenge, ok := f.challenges[r.Form.Get("code")]
		f.mu.Unlock()
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		if !ok || base64.RawURLEncoding.EncodeToString(sum[:]) != challenge || r.Form.Get("client_secret") != "shh" {
			w.WriteHeader(400)
			json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"access_token": "tok-" + strings.TrimPrefix(r.Form.Get("code"), "code-"), "token_type": "Bearer"})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		sub := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer tok-")
		u, ok := f.users[sub]
		if !ok {
			w.WriteHeader(401)
			return
		}
		json.NewEncoder(w).Encode(u)
	})
	mux.HandleFunc("/gh-user", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok-sub-octo" {
			w.WriteHeader(401)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"id": 4242, "login": "Octo.Cat", "email": nil})
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

// browser follows no redirects, so each hop can be checked.
func browser(t *testing.T) *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// signIn runs the whole flow as subject and returns where TimeCodin sends the
// browser at the end.
func signIn(t *testing.T, b *http.Client, srv string, f *fakeIssuer, subject, query string) string {
	t.Helper()
	return signInWith(t, b, srv, f, "oidc", subject, query)
}

func signInWith(t *testing.T, b *http.Client, srv string, f *fakeIssuer, provider, subject, query string) string {
	t.Helper()
	resp, err := b.Get(srv + "/api/auth/oauth/" + provider + query)
	if err != nil || resp.StatusCode != 302 {
		t.Fatalf("start: %v %v", err, resp)
	}
	auth, _ := url.Parse(resp.Header.Get("Location"))
	q := auth.Query()
	if !strings.HasPrefix(auth.String(), f.URL+"/auth") || q.Get("code_challenge_method") != "S256" || q.Get("redirect_uri") != srv+"/api/auth/oauth/"+provider+"/callback" {
		t.Fatalf("authorize URL: %s", auth)
	}
	code := "code-" + subject
	f.mu.Lock()
	f.challenges[code] = q.Get("code_challenge")
	f.mu.Unlock()
	resp, err = b.Get(q.Get("redirect_uri") + "?code=" + code + "&state=" + url.QueryEscape(q.Get("state")))
	if err != nil || resp.StatusCode != 302 {
		t.Fatalf("callback: %v %v", err, resp)
	}
	return resp.Header.Get("Location")
}

func me(t *testing.T, b *http.Client, srv string) string {
	resp, err := b.Get(srv + "/api/auth/me")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var m struct{ Username string }
	json.NewDecoder(resp.Body).Decode(&m)
	return m.Username
}

func TestOIDCSignIn(t *testing.T) {
	f := newFakeIssuer(t)
	st := openTestStore(t)
	t.Cleanup(func() { st.Close() })
	cfg := Config{AllowSignup: true, OAuth: []*OAuthProvider{OIDCProvider("oidc", "SSO", f.URL, "timecodin", "shh")}}
	srv := httptest.NewServer(New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), cfg).Handler())
	t.Cleanup(srv.Close)

	// The login page learns about the provider.
	resp, _ := http.Get(srv.URL + "/api/auth/config")
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), `"providers":[{"id":"oidc","name":"SSO"}]`) {
		t.Fatalf("config: %s", body)
	}

	// First sign-in creates an account named after the provider login.
	b := browser(t)
	if dest := signIn(t, b, srv.URL, f, "sub-ana", ""); dest != "/" {
		t.Fatalf("after sign-in: %s", dest)
	}
	if got := me(t, b, srv.URL); got != "ana-lee" {
		t.Fatalf("new user: %q", got)
	}
	// Signing in again finds the same account.
	b2 := browser(t)
	signIn(t, b2, srv.URL, f, "sub-ana", "")
	if got := me(t, b2, srv.URL); got != "ana-lee" {
		t.Fatalf("second sign-in: %q", got)
	}

	// A callback without the matching state cookie is refused.
	resp, _ = browser(t).Get(srv.URL + "/api/auth/oauth/oidc/callback?code=code-sub-ana&state=forged")
	if resp.StatusCode != 302 || resp.Header.Get("Location") != "/login?error=expired" {
		t.Fatalf("forged state: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}

	// Ben has a password account and connects SSO to it.
	ben := newClient(t, srv)
	ben.must(201, "POST", "/api/auth/register", `{"username":"benny","password":"ben-password"}`)
	bb := browser(t)
	bb.Jar.SetCookies(mustURL(srv.URL), ben.c.Jar.Cookies(mustURL(srv.URL)))
	if dest := signIn(t, bb, srv.URL, f, "sub-ben", "?link=1"); dest != "/o/benny/account?linked=oidc" {
		t.Fatalf("link: %s", dest)
	}
	if !strings.Contains(ben.must(200, "GET", "/api/account/identities", ""), `"provider":"oidc"`) {
		t.Fatal("identity not listed")
	}
	// Ana's SSO account can't be connected to Ben as well.
	if dest := signIn(t, bb, srv.URL, f, "sub-ana", "?link=1"); !strings.Contains(dest, "link_error=oidc") {
		t.Fatalf("double link: %s", dest)
	}
	// Signing in with SSO now lands in Ben's account.
	b3 := browser(t)
	signIn(t, b3, srv.URL, f, "sub-ben", "")
	if got := me(t, b3, srv.URL); got != "benny" {
		t.Fatalf("linked sign-in: %q", got)
	}
	ben.must(204, "DELETE", "/api/account/identities/oidc", "")
	ben.must(404, "DELETE", "/api/account/identities/oidc", "")
}

func TestOIDCWithoutSignup(t *testing.T) {
	f := newFakeIssuer(t)
	st := openTestStore(t)
	t.Cleanup(func() { st.Close() })
	cfg := Config{OAuth: []*OAuthProvider{OIDCProvider("oidc", "SSO", f.URL, "timecodin", "shh")}}
	srv := httptest.NewServer(New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), cfg).Handler())
	t.Cleanup(srv.Close)
	if dest := signIn(t, browser(t), srv.URL, f, "sub-ana", ""); dest != "/login?error=no_account" {
		t.Fatalf("closed instance let a stranger in: %s", dest)
	}
}

func mustURL(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(fmt.Sprint(err))
	}
	return u
}

func TestGitHubSignIn(t *testing.T) {
	f := newFakeIssuer(t)
	st := openTestStore(t)
	t.Cleanup(func() { st.Close() })
	gh := GitHubProvider("timecodin", "shh")
	gh.AuthURL, gh.TokenURL, gh.UserURL = f.URL+"/auth", f.URL+"/token", f.URL+"/gh-user"
	srv := httptest.NewServer(New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{AllowSignup: true, OAuth: []*OAuthProvider{gh}}).Handler())
	t.Cleanup(srv.Close)
	b := browser(t)
	if dest := signInWith(t, b, srv.URL, f, "github", "sub-octo", ""); dest != "/" {
		t.Fatalf("github sign-in: %s", dest)
	}
	if got := me(t, b, srv.URL); got != "octo-cat" {
		t.Fatalf("github user: %q", got)
	}
}
