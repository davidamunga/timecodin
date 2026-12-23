package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestInstanceAdmin(t *testing.T) {
	srv := accountServer(t)
	root := newClient(t, srv)
	root.must(201, "POST", "/api/auth/register", `{"username":"root","password":"root-password"}`)
	bob := newClient(t, srv)
	bob.must(201, "POST", "/api/auth/register", `{"username":"bob","password":"bob-password"}`)

	// The first account is the admin; others are not.
	if !strings.Contains(root.must(200, "GET", "/api/auth/me", ""), `"admin":true`) {
		t.Fatal("first account should be admin")
	}
	bob.must(403, "GET", "/api/admin", "")
	bob.must(403, "PATCH", "/api/admin/settings", `{"signup":false}`)

	var view struct {
		Users []struct {
			ID       int64
			Username string
			Admin    bool
			You      bool
		}
		DiskBytes int64 `json:"disk_bytes"`
		Signup    bool
	}
	json.Unmarshal([]byte(root.must(200, "GET", "/api/admin", "")), &view)
	if len(view.Users) != 2 || !view.Users[0].Admin || !view.Users[0].You || view.Users[1].Admin || view.DiskBytes <= 0 || !view.Signup {
		t.Fatalf("view: %+v", view)
	}
	bobID := view.Users[1].ID

	// Signups off, at once, for everyone.
	root.must(200, "PATCH", "/api/admin/settings", `{"signup":false}`)
	newClient(t, srv).must(403, "POST", "/api/auth/register", `{"username":"eve","password":"eve-password"}`)
	if strings.Contains(newClient(t, srv).must(200, "GET", "/api/auth/config", ""), `"signup":true`) {
		t.Fatal("config still offers signup")
	}
	root.must(200, "PATCH", "/api/admin/settings", `{"signup":true}`)
	newClient(t, srv).must(201, "POST", "/api/auth/register", `{"username":"eve","password":"eve-password"}`)

	// The front page is off until an admin turns it on, and visitors are told.
	frontPage := func() bool {
		return strings.Contains(newClient(t, srv).must(200, "GET", "/api/auth/config", ""), `"front_page":true`)
	}
	bob.must(403, "PATCH", "/api/admin/settings", `{"front_page":true}`)
	if frontPage() {
		t.Fatal("front page on by itself")
	}
	if !strings.Contains(root.must(200, "PATCH", "/api/admin/settings", `{"front_page":true}`), `"signup":true`) || !frontPage() {
		t.Fatal("front page should be on, and signup as it was")
	}
	root.must(200, "PATCH", "/api/admin/settings", `{"front_page":false}`)
	if frontPage() {
		t.Fatal("front page still on")
	}

	// A reset password works, the old one doesn't, and bob is signed out.
	var reset struct{ Password string }
	json.Unmarshal([]byte(root.must(200, "POST", fmt.Sprintf("/api/admin/users/%d/password", bobID), "")), &reset)
	if len(reset.Password) != 19 {
		t.Fatalf("password: %q", reset.Password)
	}
	bob.must(401, "GET", "/api/auth/me", "")
	newClient(t, srv).must(401, "POST", "/api/auth/login", `{"username":"bob","password":"bob-password"}`)
	newClient(t, srv).must(200, "POST", "/api/auth/login", `{"username":"bob","password":"`+reset.Password+`"}`)

	// Not on yourself, and delete needs the username typed.
	root.must(400, "POST", fmt.Sprintf("/api/admin/users/%d/password", view.Users[0].ID), "")
	root.must(400, "DELETE", fmt.Sprintf("/api/admin/users/%d", bobID), `{"confirm":"bo"}`)
	root.must(204, "DELETE", fmt.Sprintf("/api/admin/users/%d/2fa", bobID), "")
	root.must(204, "DELETE", fmt.Sprintf("/api/admin/users/%d", bobID), `{"confirm":"bob"}`)
	root.must(404, "DELETE", fmt.Sprintf("/api/admin/users/%d", bobID), `{"confirm":"bob"}`)
}
