package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

// call performs an API-key authenticated JSON request.
func call(t *testing.T, method, url, key, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	authorize(t, req, key)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func want(t *testing.T, got int, wantCode int, body string, what string) {
	t.Helper()
	if got != wantCode {
		t.Fatalf("%s: got %d want %d: %s", what, got, wantCode, body)
	}
}

func TestPersonalOrgOnSignup(t *testing.T) {
	srv, st := newServer(t, Config{AllowSignup: true})
	_, key, _ := st.CreateUser(context.Background(), "alice")

	code, body := call(t, "GET", srv.URL+"/api/orgs", key, "")
	want(t, code, 200, body, "list orgs")
	var out struct {
		Data []struct {
			Slug     string `json:"slug"`
			Personal bool   `json:"personal"`
			Role     string `json:"role"`
		} `json:"data"`
	}
	json.Unmarshal([]byte(body), &out)
	if len(out.Data) != 1 || out.Data[0].Slug != "alice" || !out.Data[0].Personal || out.Data[0].Role != "owner" {
		t.Fatalf("personal org: %s", body)
	}

	// A personal org cannot be deleted, shared, or hold teams.
	code, body = call(t, "DELETE", srv.URL+"/api/orgs/alice", key, "")
	want(t, code, 409, body, "delete personal")
	code, body = call(t, "POST", srv.URL+"/api/orgs/alice/teams", key, `{"name":"Platform"}`)
	want(t, code, 409, body, "team in personal org")
}

func TestUsernameCannotShadowOrgSlug(t *testing.T) {
	_, st := newServer(t, Config{})
	ctx := context.Background()
	owner, _, _ := st.CreateUser(ctx, "founder")
	if _, err := st.CreateOrg(ctx, owner, "acme-inc", "Acme"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.CreateUser(ctx, "acme-inc"); err != store.ErrConflict {
		t.Fatalf("username equal to an org slug should conflict, got %v", err)
	}
	if _, _, err := st.UserForLogin(ctx, "acme-inc"); err != store.ErrNotFound {
		t.Fatal("the failed signup left a user behind")
	}
}

func TestOrgRolesTeamsAndFolders(t *testing.T) {
	srv, st := newServer(t, Config{})
	ctx := context.Background()
	_, alice, _ := st.CreateUser(ctx, "alice")
	_, bob, _ := st.CreateUser(ctx, "bob")
	_, carol, _ := st.CreateUser(ctx, "carol")
	u := srv.URL + "/api/orgs/acme"

	// Create an org; non-members cannot even see it exists.
	code, body := call(t, "POST", srv.URL+"/api/orgs", alice, `{"name":"Acme","slug":"acme"}`)
	want(t, code, 201, body, "create org")
	code, _ = call(t, "POST", srv.URL+"/api/orgs", bob, `{"name":"Dup","slug":"acme"}`)
	want(t, code, 409, "", "duplicate slug")
	code, body = call(t, "GET", u, bob, "")
	want(t, code, 404, body, "non-member sees nothing")

	// Members: add, and role limits.
	code, body = call(t, "POST", u+"/members", alice, `{"username":"bob"}`)
	want(t, code, 201, body, "add bob")
	code, body = call(t, "POST", srv.URL+"/api/account/requests/acme/accept", bob, `{}`)
	want(t, code, 200, body, "bob says yes")
	code, body = call(t, "POST", u+"/members", alice, `{"username":"nobody"}`)
	want(t, code, 404, body, "unknown user")
	code, body = call(t, "POST", u+"/members", alice, `{"username":"bob"}`)
	want(t, code, 409, body, "already a member")
	code, body = call(t, "GET", u, bob, "")
	want(t, code, 200, body, "bob sees org")
	code, body = call(t, "PATCH", u, bob, `{"name":"Hacked"}`)
	want(t, code, 403, body, "member cannot edit org")
	code, body = call(t, "POST", u+"/teams", bob, `{"name":"Platform"}`)
	want(t, code, 403, body, "member cannot create team")

	// Settings validation.
	code, body = call(t, "PATCH", u, alice, `{"settings":{"timeout_minutes":0,"member_stats":"everyone"}}`)
	want(t, code, 400, body, "bad timeout")
	code, body = call(t, "PATCH", u, alice, `{"name":"Acme Inc","settings":{"timeout_minutes":30,"hide_file_names":true,"member_stats":"admins"}}`)
	want(t, code, 200, body, "valid settings")
	if !strings.Contains(body, `"timeout_minutes":30`) || !strings.Contains(body, `"hide_file_names":true`) {
		t.Fatalf("settings not saved: %s", body)
	}

	// Teams and visibility.
	code, body = call(t, "POST", u+"/teams", alice, `{"name":"Platform Team","description":"Infra"}`)
	want(t, code, 201, body, "create team")
	code, body = call(t, "GET", u+"/teams", bob, "")
	if !strings.Contains(body, "platform-team") {
		t.Fatalf("org-visible team should be listed: %s", body)
	}
	code, body = call(t, "PATCH", u+"/teams/platform-team", alice, `{"visibility":"private"}`)
	want(t, code, 200, body, "make private")
	code, body = call(t, "GET", u+"/teams", bob, "")
	if strings.Contains(body, "platform-team") {
		t.Fatalf("private team leaked to a non-member: %s", body)
	}
	code, body = call(t, "GET", u+"/teams/platform-team", bob, "")
	want(t, code, 404, body, "private team hidden")

	code, body = call(t, "POST", u+"/teams/platform-team/members", alice, `{"username":"carol"}`)
	want(t, code, 400, body, "must be in org first")
	code, body = call(t, "POST", u+"/teams/platform-team/members", alice, `{"username":"bob","role":"lead"}`)
	want(t, code, 201, body, "bob joins as lead")
	code, body = call(t, "GET", u+"/teams/platform-team", bob, "")
	want(t, code, 200, body, "lead sees team")
	code, body = call(t, "PATCH", u+"/teams/platform-team", bob, `{"description":"Infra and tooling"}`)
	want(t, code, 200, body, "lead edits team")
	code, body = call(t, "PATCH", u+"/teams/platform-team", bob, `{"visibility":"org"}`)
	want(t, code, 403, body, "lead cannot change visibility")

	// Admin powers and the owner boundary.
	code, body = call(t, "PATCH", u+"/members/bob", alice, `{"role":"admin"}`)
	want(t, code, 204, body, "promote bob")
	code, body = call(t, "POST", u+"/folders", bob, `{"name":"Client work","color":"ochre"}`)
	want(t, code, 201, body, "admin creates folder")
	code, body = call(t, "PATCH", u+"/members/alice", bob, `{"role":"member"}`)
	want(t, code, 403, body, "admin cannot demote owner")
	code, body = call(t, "DELETE", u+"/members/alice", bob, "")
	want(t, code, 403, body, "admin cannot remove owner")
	code, body = call(t, "POST", u+"/members", bob, `{"username":"carol","role":"admin"}`)
	want(t, code, 403, body, "admin cannot grant admin")
	code, body = call(t, "POST", u+"/members", bob, `{"username":"carol"}`)
	want(t, code, 201, body, "admin adds member")
	code, body = call(t, "POST", srv.URL+"/api/account/requests/acme/accept", carol, `{}`)
	want(t, code, 200, body, "carol says yes")

	// Sole owner cannot leave or step down.
	code, body = call(t, "PATCH", u+"/members/alice", alice, `{"role":"member"}`)
	want(t, code, 409, body, "last owner demote")
	code, body = call(t, "DELETE", u+"/members/alice", alice, "")
	want(t, code, 409, body, "last owner leave")

	// Folders: a project lives in one folder per org.
	code, body = call(t, "POST", u+"/folders", alice, `{"name":"Internal","color":"nope"}`)
	want(t, code, 400, body, "bad color")
	code, body = call(t, "POST", u+"/folders", alice, `{"name":"Internal","color":"moss"}`)
	want(t, code, 201, body, "second folder")
	var f1, f2 struct {
		Folder struct {
			ID int64 `json:"id"`
		} `json:"folder"`
	}
	_, b1 := call(t, "GET", u+"/folders", carol, "")
	if !strings.Contains(b1, "Client work") || !strings.Contains(b1, "Internal") {
		t.Fatalf("folders: %s", b1)
	}
	json.Unmarshal([]byte(body), &f2)
	_, cb := call(t, "POST", u+"/folders", alice, `{"name":"Archive"}`)
	json.Unmarshal([]byte(cb), &f1)
	p := func(id int64) string { return u + "/folders/" + itoa(id) + "/projects" }
	code, body = call(t, "PUT", p(f1.Folder.ID), alice, `{"projects":["api","web"]}`)
	want(t, code, 204, body, "assign projects")
	code, body = call(t, "PUT", p(f2.Folder.ID), alice, `{"projects":["web"]}`)
	want(t, code, 204, body, "move web")
	_, b1 = call(t, "GET", u+"/folders", alice, "")
	var fl struct {
		Data []struct {
			Name     string   `json:"name"`
			Projects []string `json:"projects"`
		} `json:"data"`
	}
	json.Unmarshal([]byte(b1), &fl)
	for _, f := range fl.Data {
		if f.Name == "Archive" && (len(f.Projects) != 1 || f.Projects[0] != "api") {
			t.Fatalf("web should have moved out of Archive: %+v", f)
		}
		if f.Name == "Internal" && (len(f.Projects) != 1 || f.Projects[0] != "web") {
			t.Fatalf("web should be in Internal: %+v", f)
		}
	}
	code, body = call(t, "PUT", srv.URL+"/api/orgs/alice/folders/"+itoa(f1.Folder.ID)+"/projects", alice, `{"projects":[]}`)
	want(t, code, 404, body, "folder id from another org")

	// Leaving, deleting, and cleanup of access.
	code, body = call(t, "DELETE", u+"/members/carol", carol, "")
	want(t, code, 204, body, "member leaves")
	code, body = call(t, "GET", u, carol, "")
	want(t, code, 404, body, "left member loses access")
	code, body = call(t, "DELETE", u, bob, "")
	want(t, code, 403, body, "admin cannot delete org")
	code, body = call(t, "DELETE", u, alice, "")
	want(t, code, 204, body, "owner deletes org")
	code, body = call(t, "GET", u, alice, "")
	want(t, code, 404, body, "deleted org")
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestOrgSummariesStandingsAndPrivacy(t *testing.T) {
	srv, st := newServer(t, Config{})
	ctx := context.Background()
	alice, aliceKey, _ := st.CreateUser(ctx, "alice")
	bob, bobKey, _ := st.CreateUser(ctx, "bob")
	_ = bob
	u := srv.URL + "/api/orgs/acme"
	call(t, "POST", srv.URL+"/api/orgs", aliceKey, `{"name":"Acme","slug":"acme"}`)
	call(t, "POST", u+"/members", aliceKey, `{"username":"bob"}`)
	call(t, "POST", srv.URL+"/api/account/requests/acme/accept", bobKey, `{}`)

	// Alice codes 4 minutes, bob 2 minutes, today at noon UTC.
	day := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC).Unix()
	seed := func(key string, n int, lang string) {
		var hbs []map[string]any
		for i := 0; i <= n; i++ {
			hbs = append(hbs, map[string]any{"entity": "/f", "type": "file", "time": day + int64(i*60), "project": "p", "language": lang})
		}
		b, _ := json.Marshal(hbs)
		if code, resp := do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats.bulk", key, string(b)); code != 201 {
			t.Fatalf("seed: %d %s", code, resp)
		}
	}
	seed(aliceKey, 4, "Go")
	seed(bobKey, 2, "Lua")
	_ = alice

	q := "/summaries?start=2026-12-10&end=2026-12-10&timezone=UTC"
	code, body := call(t, "GET", u+q, bobKey, "")
	want(t, code, 200, body, "org summaries")
	var out struct {
		Scope   string `json:"scope"`
		Members []struct {
			Username     string  `json:"username"`
			TotalSeconds float64 `json:"total_seconds"`
			TopLanguage  string  `json:"top_language"`
		} `json:"members"`
		Cumulative struct {
			Seconds float64 `json:"seconds"`
		} `json:"cumulative_total"`
	}
	json.Unmarshal([]byte(body), &out)
	if out.Scope != "all" || len(out.Members) != 2 || out.Members[0].Username != "alice" ||
		out.Members[0].TotalSeconds != 240 || out.Members[0].TopLanguage != "Go" ||
		out.Members[1].TotalSeconds != 120 || out.Cumulative.Seconds != 360 {
		t.Fatalf("standings: %s", body)
	}

	// Restrict member stats to admins: bob (a member) now sees only himself.
	call(t, "PATCH", u, aliceKey, `{"settings":{"timeout_minutes":15,"member_stats":"admins"}}`)
	_, body = call(t, "GET", u+q, bobKey, "")
	json.Unmarshal([]byte(body), &out)
	if out.Scope != "self" || len(out.Members) != 1 || out.Members[0].Username != "bob" || out.Cumulative.Seconds != 120 {
		t.Fatalf("privacy not enforced: %s", body)
	}
	// Admins still see everyone.
	_, body = call(t, "GET", u+q, aliceKey, "")
	json.Unmarshal([]byte(body), &out)
	if len(out.Members) != 2 {
		t.Fatalf("owner should see all: %s", body)
	}

	// A non-member gets nothing.
	_, carolKey, _ := st.CreateUser(ctx, "carol")
	if code, _ := call(t, "GET", u+q, carolKey, ""); code != 404 {
		t.Fatalf("outsider: %d", code)
	}
}
