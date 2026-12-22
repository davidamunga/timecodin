package api

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestInvites(t *testing.T) {
	srv := accountServer(t)
	owner := newClient(t, srv)
	owner.must(201, "POST", "/api/auth/register", `{"username":"olga","password":"olga-password"}`)
	owner.must(201, "POST", "/api/orgs", `{"slug":"crew","name":"The Crew"}`)

	owner.must(400, "POST", "/api/orgs/crew/invites", `{"role":"owner"}`)
	owner.must(400, "POST", "/api/orgs/crew/invites", `{"days":90}`)
	owner.must(409, "POST", "/api/orgs/olga/invites", `{}`) // personal org
	var made struct {
		Token  string             `json:"token"`
		Invite struct{ ID int64 } `json:"invite"`
	}
	json.Unmarshal([]byte(owner.must(201, "POST", "/api/orgs/crew/invites", `{"role":"member","max_uses":1}`)), &made)
	if len(made.Token) < 32 {
		t.Fatalf("token: %q", made.Token)
	}

	// Anyone with the link can see which org it is for, signed in or not.
	if out := newClient(t, srv).must(200, "GET", "/api/invites/"+made.Token, ""); !strings.Contains(out, `"name":"The Crew"`) || !strings.Contains(out, `"usable":true`) {
		t.Fatalf("peek: %s", out)
	}
	newClient(t, srv).must(404, "GET", "/api/invites/nonsense", "")
	newClient(t, srv).must(401, "POST", "/api/invites/"+made.Token+"/accept", "{}")

	joiner := newClient(t, srv)
	joiner.must(201, "POST", "/api/auth/register", `{"username":"joan","password":"joan-password"}`)
	if out := joiner.must(200, "POST", "/api/invites/"+made.Token+"/accept", "{}"); !strings.Contains(out, `"joined":true`) {
		t.Fatalf("accept: %s", out)
	}
	if out := joiner.must(200, "GET", "/api/orgs/crew/me", ""); !strings.Contains(out, `"role":"member"`) {
		t.Fatalf("membership: %s", out)
	}
	// A one-use link is spent; accepting again as a member changes nothing.
	if out := joiner.must(200, "POST", "/api/invites/"+made.Token+"/accept", "{}"); !strings.Contains(out, `"joined":false`) {
		t.Fatalf("re-accept: %s", out)
	}
	late := newClient(t, srv)
	late.must(201, "POST", "/api/auth/register", `{"username":"lateo","password":"late-password"}`)
	late.must(410, "POST", "/api/invites/"+made.Token+"/accept", "{}")
	if out := owner.must(200, "GET", "/api/orgs/crew/invites", ""); strings.Contains(out, `"id":`) {
		t.Fatalf("spent invites should not be listed: %s", out)
	}

	// Members cannot make invites; owners can revoke them.
	joiner.must(403, "POST", "/api/orgs/crew/invites", `{}`)
	json.Unmarshal([]byte(owner.must(201, "POST", "/api/orgs/crew/invites", `{}`)), &made)
	owner.must(204, "DELETE", "/api/orgs/crew/invites/"+itoa(made.Invite.ID), "")
	late.must(404, "POST", "/api/invites/"+made.Token+"/accept", "{}")
}

func TestLeaderboardOptOut(t *testing.T) {
	srv := accountServer(t)
	a := newClient(t, srv)
	a.must(201, "POST", "/api/auth/register", `{"username":"amy","password":"amy-password"}`)
	b := newClient(t, srv)
	b.must(201, "POST", "/api/auth/register", `{"username":"bob","password":"bob-password"}`)
	a.must(201, "POST", "/api/orgs", `{"slug":"club","name":"Club"}`)
	a.must(201, "POST", "/api/orgs/club/members", `{"username":"bob"}`)
	b.must(200, "POST", "/api/account/requests/club/accept", `{}`)

	b.must(200, "PUT", "/api/orgs/club/me", `{"on_leaderboard":false}`)
	day := time.Now().Format(time.DateOnly)
	path := "/api/orgs/club/summaries?start=" + day + "&end=" + day
	if out := a.must(200, "GET", path, ""); strings.Contains(out, `"username":"bob"`) {
		t.Fatalf("bob should be hidden from amy: %s", out)
	}
	if out := b.must(200, "GET", path, ""); !strings.Contains(out, `"username":"bob"`) || !strings.Contains(out, `"hidden":true`) {
		t.Fatalf("bob should see himself, marked hidden: %s", out)
	}
	b.must(200, "PUT", "/api/orgs/club/me", `{"on_leaderboard":true}`)
	if out := a.must(200, "GET", path, ""); !strings.Contains(out, `"username":"bob"`) {
		t.Fatalf("bob should be back: %s", out)
	}
}
