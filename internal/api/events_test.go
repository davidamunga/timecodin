package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
	"github.com/davidamunga/timecodin/internal/totp"
)

type eventView struct{ Kind, Actor, Action, Target, Detail, IP string }

func eventsOf(t *testing.T, c *client, path string) []eventView {
	t.Helper()
	var v struct{ Data []eventView }
	if err := json.Unmarshal([]byte(c.must(200, "GET", path, "")), &v); err != nil {
		t.Fatal(err)
	}
	return v.Data
}

// wantEvents compares events, newest first, as "kind actor action target detail".
func wantEvents(t *testing.T, got []eventView, want ...string) {
	t.Helper()
	var have []string
	for _, e := range got {
		have = append(have, strings.Join([]string{e.Kind, e.Actor, e.Action, e.Target, e.Detail}, "|"))
	}
	if strings.Join(have, "\n") != strings.Join(want, "\n") {
		t.Fatalf("events:\n%s\n\nwant:\n%s", strings.Join(have, "\n"), strings.Join(want, "\n"))
	}
}

func TestServerActivity(t *testing.T) {
	srv, st := newServer(t, Config{AllowSignup: true})
	root, bob := newClient(t, srv), newClient(t, srv)
	root.must(201, "POST", "/api/auth/register", `{"username":"root","password":"root-password"}`)
	bob.must(201, "POST", "/api/auth/register", `{"username":"bob","password":"bob-password"}`)
	id, err := st.UserIDByUsername(context.Background(), "bob")
	if err != nil {
		t.Fatal(err)
	}
	user := fmt.Sprintf("/api/admin/users/%d", id)

	bob.must(201, "POST", "/api/account/tokens", `{"name":"my-secret-client"}`)
	bob.must(200, "POST", "/api/auth/login", `{"username":"bob","password":"bob-password"}`)
	root.must(204, "PUT", user+"/leaderboard", `{"off":true}`)
	root.must(200, "PATCH", "/api/admin/settings", `{"signup":true}`) // already so: no entry
	root.must(200, "PATCH", "/api/admin/settings", `{"signup":false}`)

	list := eventsOf(t, root, "/api/admin/events")
	wantEvents(t, list,
		"admin|root|admin.signup||off",
		"admin|root|user.board_off|bob|",
		// Bob's everyday sign-in isn't here.
		"security|bob|token.new||",
		"security|bob|account.create||",
		"security|root|account.create||")
	if list[0].IP == "" {
		t.Fatal("no address")
	}
	wantEvents(t, eventsOf(t, root, "/api/admin/events?kind=server"))
	root.must(400, "GET", "/api/admin/events?kind=own", "")
	bob.must(403, "GET", "/api/admin/events", "")

	// Bob sees what happened to his account, but not which admin, or from where.
	list = eventsOf(t, bob, "/api/account/events")
	wantEvents(t, list,
		"admin||user.board_off|bob|",
		"own|bob|signin||",
		"security|bob|token.new||",
		"security|bob|account.create||")
	if list[0].IP != "" || list[1].IP == "" {
		t.Fatalf("addresses: %+v", list)
	}

	// Deleting an account takes its events along; what admins did stays, and a
	// later account with the same number doesn't inherit it.
	root.must(204, "DELETE", user, `{"confirm":"bob"}`)
	wantEvents(t, eventsOf(t, root, "/api/admin/events"),
		"admin|root|user.delete|bob|",
		"admin|root|admin.signup||off",
		"admin|root|user.board_off|bob|",
		"security|root|account.create||")
	if left, err := st.UserEvents(context.Background(), id, 0, 10); err != nil || len(left) != 0 {
		t.Fatalf("left behind: %v %v", left, err)
	}
}

// Someone guessing passwords is mentioned, once, however long they go on.
func TestGuessingIsNoted(t *testing.T) {
	srv, _ := newServer(t, Config{AllowSignup: true})
	root := newClient(t, srv)
	root.must(201, "POST", "/api/auth/register", `{"username":"root","password":"root-password"}`)
	for range 4 {
		newClient(t, srv).must(401, "POST", "/api/auth/login", `{"username":"root","password":"wrong"}`)
	}
	wantEvents(t, eventsOf(t, root, "/api/admin/events"), "security|root|account.create||")
	for range 3 {
		newClient(t, srv).must(401, "POST", "/api/auth/login", `{"username":"root","password":"wrong"}`)
	}
	for range 3 { // names nobody has aren't worth a line
		newClient(t, srv).must(401, "POST", "/api/auth/login", `{"username":"nobody","password":"wrong"}`)
	}
	for range 5 {
		newClient(t, srv).must(429, "POST", "/api/auth/login", `{"username":"root","password":"wrong"}`)
	}
	wantEvents(t, eventsOf(t, root, "/api/admin/events"),
		"security||address.blocked||",
		"security||signin.password_wrong|root|5",
		"security|root|account.create||")
	// The address belongs to no account, so only the server's log has it.
	wantEvents(t, eventsOf(t, root, "/api/account/events"),
		"security||signin.password_wrong|root|5",
		"security|root|account.create||")
}

func TestActivityPages(t *testing.T) {
	srv, st := newServer(t, Config{AllowSignup: true})
	root := newClient(t, srv)
	root.must(201, "POST", "/api/auth/register", `{"username":"root","password":"root-password"}`)
	for range eventPage + 5 {
		if err := st.AddEvent(context.Background(), store.Event{Kind: store.EventServer, Action: "server.backup"}); err != nil {
			t.Fatal(err)
		}
	}
	var page struct {
		Data []struct{ ID int64 }
		More bool
	}
	json.Unmarshal([]byte(root.must(200, "GET", "/api/admin/events", "")), &page)
	if len(page.Data) != eventPage || !page.More {
		t.Fatalf("first page: %d, more %v", len(page.Data), page.More)
	}
	json.Unmarshal([]byte(root.must(200, "GET", fmt.Sprintf("/api/admin/events?before=%d", page.Data[eventPage-1].ID), "")), &page)
	if len(page.Data) != 6 || page.More {
		t.Fatalf("second page: %d, more %v", len(page.Data), page.More)
	}
}

func TestAdminsNeedTwoSteps(t *testing.T) {
	srv, st := newServer(t, Config{AllowSignup: true})
	root := newClient(t, srv)
	root.must(201, "POST", "/api/auth/register", `{"username":"root","password":"root-password"}`)

	// Nobody can shut themselves out.
	root.must(409, "PATCH", "/api/admin/settings", `{"admin_two_factor":true}`)

	var setup struct{ Secret string }
	json.Unmarshal([]byte(root.must(200, "POST", "/api/account/2fa/setup", `{"password":"root-password"}`)), &setup)
	code, _ := totp.CodeAt(setup.Secret, totp.StepAt(time.Now()))
	root.must(200, "POST", "/api/account/2fa/enable", fmt.Sprintf(`{"code":%q}`, code))
	root.must(200, "PATCH", "/api/admin/settings", `{"admin_two_factor":true}`)
	root.must(200, "GET", "/api/admin", "")

	id, _ := st.UserIDByUsername(context.Background(), "root")
	if err := st.DeleteTwoFactor(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if out := root.must(403, "GET", "/api/admin", ""); !strings.Contains(out, `"need_2fa":true`) {
		t.Fatal(out)
	}
	root.must(403, "GET", "/api/admin/events", "")
	root.must(403, "PATCH", "/api/admin/settings", `{"admin_two_factor":false}`)
	if out := root.must(200, "GET", "/api/auth/me", ""); !strings.Contains(out, `"needs_two_factor":true`) {
		t.Fatal(out)
	}
}

func TestUpdatesAreNoted(t *testing.T) {
	_, app, st := reviewServer(t, Config{Version: "0.8.0"})
	ctx := context.Background()
	for _, v := range []string{"0.8.0", "0.8.0", "0.9.0", "0.9.0", "dev"} {
		app.cfg.Version = v
		if err := app.NoteVersion(ctx); err != nil {
			t.Fatal(err)
		}
	}
	list, err := st.ServerEvents(ctx, store.EventServer, 0, 10)
	if err != nil || len(list) != 1 || list[0].Detail != "0.8.0 → 0.9.0" {
		t.Fatalf("%+v %v", list, err)
	}
}
