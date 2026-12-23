package api

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/davidamunga/timecodin/internal/store"
)

func TestSuspend(t *testing.T) {
	ctx := context.Background()
	srv, st := newServer(t, Config{AllowSignup: true, ForwardPrivate: true})
	root, bob := newClient(t, srv), newClient(t, srv)
	root.must(201, "POST", "/api/auth/register", `{"username":"root","password":"root-password"}`)
	bob.must(201, "POST", "/api/auth/register", `{"username":"bob","password":"bob-password"}`)
	id, err := st.UserIDByUsername(ctx, "bob")
	if err != nil {
		t.Fatal(err)
	}
	bob.must(200, "PUT", "/api/account/profile", `{"public":true,"leaderboard":true}`)
	key, err := st.RotateAPIKey(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	computer, _, err := st.AddComputer(ctx, id, "laptop")
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := st.CreateToken(ctx, id, "script")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.LinkIdentity(ctx, id, store.Identity{Provider: "github", Subject: "7"}); err != nil {
		t.Fatal(err)
	}

	// with sends one request with a key, and nothing else that signs in.
	with := func(key string) (int, string) {
		c := newClient(t, srv)
		return c.call("GET", "/api/v1/users/current/status_bar/today?api_key="+key, "")
	}
	keys := []string{key, computer, token}
	for _, k := range keys {
		if code, body := with(k); code != 200 {
			t.Fatalf("before: %d %s", code, body)
		}
	}
	onBoard := func() bool {
		people, err := st.BoardPeople(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(people, func(p store.Person) bool { return p.Username == "bob" })
	}
	if !onBoard() {
		t.Fatal("bob isn't on the leaderboard to begin with")
	}

	path := fmt.Sprintf("/api/admin/users/%d/suspended", id)
	bob.must(403, "PUT", path, `{"suspended":false}`)
	root.must(204, "PUT", path, `{"suspended":true}`)
	root.must(204, "PUT", path, `{"suspended":true}`) // already so: no second entry

	// The open browser is signed out, and no way in works.
	bob.must(401, "GET", "/api/auth/me", "")
	for _, k := range keys {
		if code, body := with(k); code != 403 || !strings.Contains(body, "suspended") {
			t.Fatalf("suspended key: %d %s", code, body)
		}
	}
	if body := bob.must(403, "POST", "/api/auth/login", `{"username":"bob","password":"bob-password"}`); !strings.Contains(body, "suspended") {
		t.Fatal(body)
	}
	bob.must(403, "POST", "/api/auth/login", fmt.Sprintf(`{"api_key":%q}`, key))
	// Someone who doesn't know the password isn't told.
	if body := bob.must(401, "POST", "/api/auth/login", `{"username":"bob","password":"a-wrong-one"}`); strings.Contains(body, "suspended") {
		t.Fatal(body)
	}
	// Nor is anyone else: the page is as if it never was.
	root.must(404, "GET", "/api/public/users/bob", "")
	if onBoard() {
		t.Fatal("still on the leaderboard")
	}
	// A session made in the same moment doesn't outlive it.
	tok, err := st.CreateSession(ctx, id, sessionTTL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UserBySession(ctx, tok); err != store.ErrSuspended {
		t.Fatalf("session: %v", err)
	}

	root.must(204, "PUT", path, `{"suspended":false}`)
	for _, k := range keys {
		if code, body := with(k); code != 200 {
			t.Fatalf("after: %d %s", code, body)
		}
	}
	bob.must(200, "POST", "/api/auth/login", `{"username":"bob","password":"bob-password"}`)
	root.must(200, "GET", "/api/public/users/bob", "")
	if !onBoard() {
		t.Fatal("not back on the leaderboard")
	}
	wantEvents(t, eventsOf(t, root, "/api/admin/events?kind=admin"),
		"admin|root|user.unsuspend|bob|", "admin|root|user.suspend|bob|")

	me, _ := st.UserIDByUsername(ctx, "root")
	root.must(400, "PUT", fmt.Sprintf("/api/admin/users/%d/suspended", me), `{"suspended":true}`)
	root.must(http.StatusNotFound, "PUT", "/api/admin/users/999/suspended", `{"suspended":true}`)
}
