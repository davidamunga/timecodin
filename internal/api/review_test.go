package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
	"github.com/davidamunga/timecodin/internal/totp"
)

// These tests hold down what the December 2026 security review found.

// A stranger must not be able to read someone's time by putting them in an
// organization: joining needs a yes from the person themselves.
func TestJoiningAnOrgNeedsAYes(t *testing.T) {
	srv := accountServer(t)
	eve, bob, cyd := newClient(t, srv), newClient(t, srv), newClient(t, srv)
	eve.must(201, "POST", "/api/auth/register", `{"username":"eve","password":"eve-password"}`)
	bob.must(201, "POST", "/api/auth/register", `{"username":"bob","password":"bob-password"}`)
	cyd.must(201, "POST", "/api/auth/register", `{"username":"cyd","password":"cyd-password"}`)
	eve.must(201, "POST", "/api/orgs", `{"slug":"trap","name":"Trap"}`)
	eve.must(201, "POST", "/api/orgs/trap/members", `{"username":"bob"}`)

	if out := eve.must(200, "GET", "/api/orgs/trap/summaries", ""); strings.Contains(out, `"bob"`) {
		t.Fatalf("eve reads bob's time without his yes: %s", out)
	}
	bob.must(404, "GET", "/api/orgs/trap", "")
	if out := eve.must(200, "GET", "/api/orgs/trap/requests", ""); !strings.Contains(out, `"bob"`) {
		t.Fatalf("the ask isn't listed: %s", out)
	}
	eve.must(409, "POST", "/api/orgs/trap/members", `{"username":"bob"}`)

	// Only bob can answer it.
	eve.must(404, "POST", "/api/account/requests/trap/accept", `{}`)
	cyd.must(404, "POST", "/api/account/requests/trap/accept", `{}`)
	if out := bob.must(200, "GET", "/api/account/requests", ""); !strings.Contains(out, `"trap"`) || !strings.Contains(out, `"eve"`) {
		t.Fatalf("bob doesn't see who asks: %s", out)
	}
	bob.must(204, "DELETE", "/api/account/requests/trap", "")
	bob.must(404, "POST", "/api/account/requests/trap/accept", `{}`)

	// Asked again, he says yes. Withdrawn, he can't.
	eve.must(201, "POST", "/api/orgs/trap/members", `{"username":"bob"}`)
	bob.must(200, "POST", "/api/account/requests/trap/accept", `{}`)
	bob.must(200, "GET", "/api/orgs/trap", "")
	eve.must(201, "POST", "/api/orgs/trap/members", `{"username":"cyd"}`)
	eve.must(204, "DELETE", "/api/orgs/trap/requests/cyd", "")
	cyd.must(404, "POST", "/api/account/requests/trap/accept", `{}`)
}

func reviewServer(t *testing.T, cfg Config) (*httptest.Server, *Server, store.Store) {
	t.Helper()
	st := openTestStore(t)
	t.Cleanup(func() { st.Close() })
	app := New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), cfg)
	srv := httptest.NewServer(app.Handler())
	t.Cleanup(srv.Close)
	return srv, app, st
}

// The names given with -admin are admins, so nobody may sign up as one.
func TestAdminNamesCannotBeTaken(t *testing.T) {
	f := newFakeIssuer(t)
	f.users["sub-boss"] = map[string]any{"sub": "sub-boss", "preferred_username": "boss"}
	srv, _, _ := reviewServer(t, Config{AllowSignup: true, Admins: []string{"boss"},
		OAuth: []*OAuthProvider{OIDCProvider("oidc", "SSO", f.URL, "timecodin", "shh")}})
	newClient(t, srv).must(403, "POST", "/api/auth/register", `{"username":"boss","password":"boss-password"}`)
	b := browser(t)
	signIn(t, b, srv.URL, f, "sub-boss", "")
	if got := me(t, b, srv.URL); got == "boss" || got == "" {
		t.Fatalf("an outside sign-in took the admin's name: %q", got)
	}
}

// Without -admin the first account is the admin. Deleting it must not hand
// the server to whoever signed up second.
func TestDeletingTheFirstAccountPromotesNobody(t *testing.T) {
	srv := accountServer(t)
	root, bob := newClient(t, srv), newClient(t, srv)
	root.must(201, "POST", "/api/auth/register", `{"username":"root","password":"root-password"}`)
	bob.must(201, "POST", "/api/auth/register", `{"username":"bob","password":"bob-password"}`)
	root.must(204, "DELETE", "/api/account", `{"password":"root-password","confirm":"root"}`)
	bob.must(403, "GET", "/api/admin", "")
}

// Signing in to your own account must not buy more guesses at someone else's.
func TestOwnSignInDoesNotResetTheGuessLimit(t *testing.T) {
	srv := accountServer(t)
	newClient(t, srv).must(201, "POST", "/api/auth/register", `{"username":"bob","password":"bob-password"}`)
	eve := newClient(t, srv)
	eve.must(201, "POST", "/api/auth/register", `{"username":"eve","password":"eve-password"}`)
	guesses := 0
	for range 4 {
		for range maxFailures - 1 {
			if code, _ := eve.call("POST", "/api/auth/login", `{"username":"bob","password":"wrong-guess"}`); code == 401 {
				guesses++
			}
		}
		eve.call("POST", "/api/auth/login", `{"username":"eve","password":"eve-password"}`)
	}
	if guesses > maxFailures {
		t.Fatalf("%d guesses at bob's password, want at most %d", guesses, maxFailures)
	}
}

// Many addresses guessing at one account are slowed too.
func TestGuessesAreCountedPerAccount(t *testing.T) {
	srv, _ := newServer(t, Config{AllowSignup: true, ProxyHeader: "X-Real-IP"})
	send := func(ip, path, body string) int {
		req, _ := http.NewRequest("POST", srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Real-IP", ip)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	send("198.51.100.1", "/api/auth/register", `{"username":"bob","password":"bob-password"}`)
	last := 0
	for i := range 60 {
		last = send(fmt.Sprintf("203.0.113.%d", i+1), "/api/auth/login", `{"username":"bob","password":"wrong-guess"}`)
	}
	if last != 429 {
		t.Fatalf("60 addresses guessed at one account without a limit: %d", last)
	}
	// One IPv6 customer holds a whole /64: it counts as one address.
	for i := range maxFailures + 1 {
		last = send(fmt.Sprintf("2001:db8::%x", i+1), "/api/auth/login", `{"username":"nobody","password":"wrong-guess"}`)
	}
	if last != 429 {
		t.Fatalf("changing the end of an IPv6 address avoids the limit: %d", last)
	}
}

// Knowing the password must not allow unlimited tries at the code.
func TestCodeGuessesAreLimited(t *testing.T) {
	srv := accountServer(t)
	c := newClient(t, srv)
	c.must(201, "POST", "/api/auth/register", `{"username":"bob","password":"bob-password"}`)
	var setup struct{ Secret string }
	json.Unmarshal([]byte(c.must(200, "POST", "/api/account/2fa/setup", `{"password":"bob-password"}`)), &setup)
	code, _ := totp.CodeAt(setup.Secret, totp.StepAt(time.Now()))
	c.must(200, "POST", "/api/account/2fa/enable", `{"code":"`+code+`"}`)
	eve := newClient(t, srv)
	tried := 0
	for range 30 {
		code, out := eve.call("POST", "/api/auth/login", `{"username":"bob","password":"bob-password"}`)
		if code != 200 {
			break
		}
		var ch struct{ Challenge string }
		json.Unmarshal([]byte(out), &ch)
		if code, _ := eve.call("POST", "/api/auth/2fa", `{"challenge":"`+ch.Challenge+`","code":"zzzz-zzzz-zz"}`); code == 401 {
			tried++
		}
	}
	if tried > 10 {
		t.Fatalf("%d code guesses went through", tried)
	}
}

// One item in an import is held in memory, so its size has to be limited.
func TestImportRefusesHugeItems(t *testing.T) {
	srv := accountServer(t)
	c := newClient(t, srv)
	c.must(201, "POST", "/api/auth/register", `{"username":"bob","password":"bob-password"}`)
	big := strings.Repeat("x", 12<<20)
	c.must(400, "POST", "/api/account/import", `{"heartbeats":[{"entity":"`+big+`","type":"file","time":1700000000}]}`)
	c.must(400, "POST", "/api/account/import", `{"other":"`+big+`","heartbeats":[]}`)
	// A long day in many small items is fine.
	var b strings.Builder
	b.WriteString(`{"user":{"a":[1,{"b":2}]},"days":[{"date":"2023-11-14","heartbeats":[`)
	for i := range 40_000 {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"entity":"/src/%s/%d.go","type":"file","time":%d}`, strings.Repeat("d", 200), i, 1700000000+i)
	}
	b.WriteString(`]}]}`)
	if out := c.must(200, "POST", "/api/account/import", b.String()); !strings.Contains(out, `"stored":40000`) {
		t.Fatalf("import: %s", out)
	}
}

func TestOversizedHeartbeatsAreRefused(t *testing.T) {
	srv, st := newServer(t, Config{})
	_, key, _ := st.CreateUser(context.Background(), "bob")
	u := srv.URL + "/api/v1/users/current/heartbeats"
	for name, body := range map[string]string{
		"long entity":  `{"entity":"` + strings.Repeat("x", 100_000) + `","type":"file","time":1700000000}`,
		"long project": `{"entity":"/a.go","project":"` + strings.Repeat("x", 100_000) + `","type":"file","time":1700000000}`,
		"far future":   `{"entity":"/a.go","type":"file","time":99999999999}`,
	} {
		if code, out := do(t, "POST", u, key, body); code != 400 {
			t.Errorf("%s: %d %s", name, code, out)
		}
	}
}

// Made-up HTTP methods must not each add an entry to the metrics.
func TestMadeUpMethodsAreCountedTogether(t *testing.T) {
	srv, app, _ := reviewServer(t, Config{})
	for i := range 50 {
		req, _ := http.NewRequest(fmt.Sprintf("X%d", i), srv.URL+"/healthz", nil)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	app.metrics.mu.Lock()
	defer app.metrics.mu.Unlock()
	if n := len(app.metrics.requests); n > 5 {
		t.Fatalf("%d entries from made-up methods", n)
	}
}

// The recent confirmation is checked again when the provider sends the
// browser back, since the cookie that says "link" is the browser's own.
func TestLinkingChecksTheConfirmationAtTheEnd(t *testing.T) {
	f := newFakeIssuer(t)
	srv, _, _ := reviewServer(t, Config{AllowSignup: true, OAuth: []*OAuthProvider{OIDCProvider("oidc", "SSO", f.URL, "timecodin", "shh")}})
	bob := newClient(t, srv)
	bob.must(201, "POST", "/api/auth/register", `{"username":"bobby","password":"bob-password"}`)
	b := browser(t)
	b.Jar.SetCookies(mustURL(srv.URL), bob.c.Jar.Cookies(mustURL(srv.URL)))
	later(t, time.Hour)
	// Start an ordinary sign-in, then turn it into a link by editing the cookie.
	resp, err := b.Get(srv.URL + "/api/auth/oauth/oidc")
	if err != nil {
		t.Fatal(err)
	}
	q := mustURL(resp.Header.Get("Location")).Query()
	f.mu.Lock()
	f.challenges["code-sub-ben"] = q.Get("code_challenge")
	f.mu.Unlock()
	cb := mustURL(srv.URL + "/api/auth/oauth/oidc/callback")
	for _, c := range b.Jar.Cookies(cb) {
		if c.Name == oauthCookie {
			p := strings.Split(c.Value, ".")
			p[3] = "1"
			b.Jar.SetCookies(cb, []*http.Cookie{{Name: oauthCookie, Value: strings.Join(p, "."), Path: "/api/auth/oauth"}})
		}
	}
	resp, err = b.Get(cb.String() + "?code=code-sub-ben&state=" + q.Get("state"))
	if err != nil {
		t.Fatal(err)
	}
	if loc := resp.Header.Get("Location"); strings.Contains(loc, "linked=") {
		t.Fatalf("a stale session connected a new way to sign in: %s", loc)
	}
}

func TestAdminsCannotMakeAdmins(t *testing.T) {
	srv, st := newServer(t, Config{})
	ctx := context.Background()
	ada, _, _ := st.CreateUser(ctx, "ada")
	bob, bobKey, _ := st.CreateUser(ctx, "bob")
	cyd, _, _ := st.CreateUser(ctx, "cyd")
	org, _ := st.CreateOrg(ctx, ada, "crew", "Crew")
	st.AddMember(ctx, org.ID, bob.ID, store.RoleAdmin)
	st.AddMember(ctx, org.ID, cyd.ID, store.RoleMember)
	if code, out := call(t, "PATCH", srv.URL+"/api/orgs/crew/members/cyd", bobKey, `{"role":"admin"}`); code != 403 {
		t.Fatalf("an admin made an admin: %d %s", code, out)
	}
}

// "Admins need two steps" covers every admin action, not only the routes
// that ask for the admin role.
func TestTwoStepPolicyCoversAllAdminActions(t *testing.T) {
	srv, st := newServer(t, Config{})
	ctx := context.Background()
	ada, _, _ := st.CreateUser(ctx, "ada")
	bob, bobKey, _ := st.CreateUser(ctx, "bob")
	cyd, _, _ := st.CreateUser(ctx, "cyd")
	org, _ := st.CreateOrg(ctx, ada, "crew", "Crew")
	st.AddMember(ctx, org.ID, bob.ID, store.RoleAdmin)
	st.AddMember(ctx, org.ID, cyd.ID, store.RoleMember)
	st.CreateTeam(ctx, org.ID, "web", "Web", "")
	set := store.DefaultOrgSettings()
	set.AdminsNeed2FA = true
	st.UpdateOrg(ctx, org.ID, nil, &set)
	u := srv.URL + "/api/orgs/crew"
	for _, c := range [][3]string{
		{"DELETE", "/members/cyd", ""},
		{"PATCH", "/teams/web", `{"description":"x"}`},
		{"POST", "/teams/web/members", `{"username":"cyd"}`},
	} {
		if code, out := call(t, c[0], u+c[1], bobKey, c[2]); code != 403 || !strings.Contains(out, "need_2fa") {
			t.Errorf("%s %s: %d %s", c[0], c[1], code, out)
		}
	}
	// Leaving is always allowed.
	if code, out := call(t, "DELETE", u+"/members/bob", bobKey, ""); code != 204 {
		t.Fatalf("leave: %d %s", code, out)
	}
}

func TestForwardingRefusesSpecialAddresses(t *testing.T) {
	_, app, _ := reviewServer(t, Config{})
	for _, a := range []string{"100.64.0.1", "0.1.2.3", "[64:ff9b::7f00:1]", "[::ffff:127.0.0.1]", "192.0.0.1", "198.18.0.1", "[2002:7f00:1::]"} {
		_, err := app.forwardClient().Get("http://" + a + ":9/")
		if err == nil || !strings.Contains(err.Error(), "blocked address") {
			t.Errorf("%s: %v", a, err)
		}
	}
}

// Passkey sign-ins started from one address must not use up the room for all.
func TestPasskeyStartsAreLimited(t *testing.T) {
	srv, _ := newServer(t, Config{PublicURL: "https://time.example.com"})
	last := 0
	for range 100 {
		resp, _ := postJSON(t, srv.Client(), srv.URL+"/api/auth/passkey/begin", `{}`)
		last = resp.StatusCode
	}
	if last != 429 {
		t.Fatalf("100 passkey requests from one address: %d", last)
	}
}

func TestOneAccountCannotMakeEndlessOrgs(t *testing.T) {
	srv := accountServer(t)
	c := newClient(t, srv)
	c.must(201, "POST", "/api/auth/register", `{"username":"bob","password":"bob-password"}`)
	last := 0
	for i := range 60 {
		last, _ = c.call("POST", "/api/orgs", fmt.Sprintf(`{"slug":"org-%d","name":"Org"}`, i))
	}
	if last == 201 {
		t.Fatal("60 organizations from one account")
	}
}

func TestInviteTokensStayOutOfTheLog(t *testing.T) {
	var log strings.Builder
	st := openTestStore(t)
	t.Cleanup(func() { st.Close() })
	h := New(st, slog.New(slog.NewTextHandler(&log, nil)), Config{}).Handler()
	for _, p := range []string{"/api/invites/SECRET", "/join/SECRET"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", p, nil))
	}
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/api/invites/SECRET/accept", nil))
	if strings.Contains(log.String(), "SECRET") {
		t.Fatalf("log holds an invite token: %s", log.String())
	}
}

// An account can't fill the server, and neither can all of them together.
func TestStorageLimits(t *testing.T) {
	srv, _, st := reviewServer(t, Config{MaxStored: 3})
	_, key, _ := st.CreateUser(context.Background(), "ana")
	_, other, _ := st.CreateUser(context.Background(), "ben")
	bulk := srv.URL + "/api/v1/users/current/heartbeats.bulk"
	beat := func(n int) string {
		return fmt.Sprintf(`[{"entity":"/a.go","type":"file","time":%d}]`, 1766000000+n)
	}
	for i := range 3 {
		if code, out := do(t, "POST", bulk, key, beat(i)); code != 201 {
			t.Fatalf("heartbeat %d: %d %s", i, code, out)
		}
	}
	if code, _ := do(t, "POST", bulk, key, beat(9)); code != 507 {
		t.Fatalf("past the limit: %d, want 507", code)
	}
	if code, _ := do(t, "POST", bulk, other, beat(9)); code != 201 {
		t.Fatalf("someone else was stopped too: %d", code)
	}

	full, _, st2 := reviewServer(t, Config{MaxDatabaseBytes: 1})
	_, key, _ = st2.CreateUser(context.Background(), "ana")
	if code, _ := do(t, "POST", full.URL+"/api/v1/users/current/heartbeats.bulk", key, beat(1)); code != 507 {
		t.Fatalf("full server: %d, want 507", code)
	}
}

// Someone who loses their role can't come back through a link they made.
func TestLosingARoleEndsItsInvites(t *testing.T) {
	srv, _, st := reviewServer(t, Config{AllowSignup: true})
	ctx := context.Background()
	c := map[string]*client{}
	for _, n := range []string{"ada", "bob", "cyd"} {
		c[n] = newClient(t, srv)
		c[n].must(201, "POST", "/api/auth/register", `{"username":"`+n+`","password":"`+n+`-password"}`)
	}
	c["ada"].must(201, "POST", "/api/orgs", `{"slug":"crew","name":"Crew"}`)
	org, _ := st.OrgBySlug(ctx, "crew")
	bob, _ := st.UserIDByUsername(ctx, "bob")
	if err := st.AddMember(ctx, org.ID, bob, store.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	var made struct{ Token string }
	json.Unmarshal([]byte(c["bob"].must(201, "POST", "/api/orgs/crew/invites", `{}`)), &made)
	c["bob"].must(201, "POST", "/api/orgs/crew/members", `{"username":"cyd"}`)
	c["ada"].must(204, "DELETE", "/api/orgs/crew/members/bob", "")
	c["bob"].must(404, "POST", "/api/invites/"+made.Token+"/accept", `{}`)
	c["cyd"].must(404, "POST", "/api/account/requests/crew/accept", `{}`)
}
