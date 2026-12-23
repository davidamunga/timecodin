package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"
)

func TestFirstVisit(t *testing.T) {
	st := openTestStore(t)
	defer st.Close()
	u, _, err := st.CreateUser(context.Background(), "ada")
	if err != nil {
		t.Fatal(err)
	}
	serve := func(first *FirstVisit) string {
		srv := httptest.NewServer(New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{FirstVisit: first}).Handler())
		t.Cleanup(srv.Close)
		return srv.URL
	}
	browser := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		return &http.Client{Jar: jar}
	}
	try := func(b *http.Client, url, token string, want int) {
		t.Helper()
		if code, body := sendJSON(t, b, "POST", url+"/api/auth/start", `{"token":"`+token+`"}`); code != want {
			t.Fatalf("token %q: %d %v, want %d", token, code, body, want)
		}
	}

	// A server with no link to give refuses every token, the empty one too.
	try(browser(), serve(nil), "", 410)
	try(browser(), serve(nil), "abc", 410)

	url, b := serve(&FirstVisit{UserID: u.ID, Token: "abc"}), browser()
	try(b, url, "", 410)
	try(b, url, "abd", 410)
	try(b, url, "abc", 200)
	if code, me := sendJSON(t, b, "GET", url+"/api/auth/me", ""); code != 200 || me["username"] != "ada" {
		t.Fatalf("not signed in: %d %v", code, me)
	}
	try(browser(), url, "abc", 410) // once only

	// The wizard asks for a password next, and there is no old one to give.
	unused := serve(&FirstVisit{UserID: u.ID, Token: "abc"})
	if code, body := sendJSON(t, b, "PUT", url+"/api/account/password", `{"new":"a new password"}`); code != 204 {
		t.Fatalf("set a password: %d %v", code, body)
	}
	try(browser(), unused, "abc", 410) // a link nobody used is worth nothing now
}
