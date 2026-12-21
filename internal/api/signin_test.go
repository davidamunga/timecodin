package api

import (
	"encoding/base64"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/davidamunga/timecodin/internal/store"
)

// Tests hold a user's API key. Editor routes take it as is; the dashboard's
// routes need a browser sign-in, so sign in with the key once per key and
// send the cookie, as the dashboard would.
var testSessions sync.Map // key → session cookie value

func editorRoute(path string) bool {
	for _, p := range []string{"/api/", "/api/v1/", "/api/compat/wakatime/v1/"} {
		rest, ok := strings.CutPrefix(path, p)
		if ok && (strings.HasPrefix(rest, "users/") || rest == "leaders") {
			return true
		}
	}
	return false
}

func authorize(t *testing.T, req *http.Request, key string) {
	t.Helper()
	if key == "" {
		return
	}
	if editorRoute(req.URL.Path) || strings.HasPrefix(key, store.TokenPrefix) {
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(key)))
		return
	}
	if c, ok := testSessions.Load(key); ok {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: c.(string)})
		return
	}
	login, _ := http.NewRequest("POST", req.URL.Scheme+"://"+req.URL.Host+"/api/auth/login", strings.NewReader(`{"api_key":"`+key+`"}`))
	login.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(login)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookie {
			testSessions.Store(key, c.Value)
			req.AddCookie(c)
			return
		}
	}
	// No session (a wrong key, or 2FA on): send the key and let the
	// server say no.
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(key)))
}
