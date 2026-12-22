package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/descope/virtualwebauthn"
)

// A phone or laptop that holds passkeys, as the tests' browser.
type device struct {
	rp   virtualwebauthn.RelyingParty
	auth virtualwebauthn.Authenticator
	cred virtualwebauthn.Credential
}

func newDevice() *device {
	return &device{
		rp:   virtualwebauthn.RelyingParty{Name: "TimeCodin", ID: "time.example.com", Origin: "https://time.example.com"},
		auth: virtualwebauthn.NewAuthenticator(),
		cred: virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2),
	}
}

func options(t *testing.T, body map[string]any) (string, string) {
	t.Helper()
	raw, err := json.Marshal(body["options"])
	if err != nil {
		t.Fatal(err)
	}
	id, _ := body["ceremony"].(string)
	if id == "" {
		t.Fatalf("no ceremony in %v", body)
	}
	return id, string(raw)
}

// addPasskey puts the device's passkey on the account b is signed in to.
func (d *device) addPasskey(t *testing.T, srv *httptest.Server, b *http.Client, name string) {
	t.Helper()
	code, body := sendJSON(t, b, "POST", srv.URL+"/api/account/passkeys/begin", `{}`)
	if code != 200 {
		t.Fatalf("begin add: %d %v", code, body)
	}
	id, opts := options(t, body)
	parsed, err := virtualwebauthn.ParseAttestationOptions(opts)
	if err != nil {
		t.Fatal(err)
	}
	resp := virtualwebauthn.CreateAttestationResponse(d.rp, d.auth, d.cred, *parsed)
	if code, body := sendJSON(t, b, "POST", srv.URL+"/api/account/passkeys", `{"ceremony":"`+id+`","name":"`+name+`","credential":`+resp+`}`); code != 201 {
		t.Fatalf("add passkey: %d %v", code, body)
	}
	d.auth.AddCredential(d.cred)
	d.auth.Options.UserHandle = []byte(parsed.UserID)
}

// answer signs a passkey request.
func (d *device) answer(t *testing.T, body map[string]any) (string, string) {
	t.Helper()
	id, opts := options(t, body)
	parsed, err := virtualwebauthn.ParseAssertionOptions(opts)
	if err != nil {
		t.Fatal(err)
	}
	return id, virtualwebauthn.CreateAssertionResponse(d.rp, d.auth, d.cred, *parsed)
}

// signIn signs in with the passkey alone, in a new browser.
func (d *device) signIn(t *testing.T, srv *httptest.Server) (int, *http.Client) {
	t.Helper()
	b := browser(t)
	code, body := sendJSON(t, b, "POST", srv.URL+"/api/auth/passkey/begin", `{}`)
	if code != 200 {
		t.Fatalf("begin sign-in: %d %v", code, body)
	}
	id, resp := d.answer(t, body)
	code, _ = sendJSON(t, b, "POST", srv.URL+"/api/auth/passkey", `{"ceremony":"`+id+`","credential":`+resp+`}`)
	return code, b
}

func TestSignInWithAPasskey(t *testing.T) {
	srv, _, _, _ := mailServer(t)
	b := register(t, srv, "ada", "a long password")
	if code, body := sendJSON(t, srv.Client(), "GET", srv.URL+"/api/auth/config", ""); code != 200 || body["passkeys"] != true {
		t.Fatalf("config: %d %v", code, body)
	}

	phone := newDevice()
	phone.addPasskey(t, srv, b, "Phone")
	code, body := sendJSON(t, b, "GET", srv.URL+"/api/account/passkeys", "")
	list, _ := body["data"].([]any)
	if code != 200 || len(list) != 1 || list[0].(map[string]any)["name"] != "Phone" {
		t.Fatalf("passkeys: %d %v", code, body)
	}

	code, nb := phone.signIn(t, srv)
	if code != 200 {
		t.Fatalf("passkey sign-in: %d", code)
	}
	if code, body := sendJSON(t, nb, "GET", srv.URL+"/api/auth/me", ""); code != 200 || body["username"] != "ada" {
		t.Fatalf("me after passkey: %d %v", code, body)
	}

	// The same answer can't be sent twice.
	c := browser(t)
	_, begin := sendJSON(t, c, "POST", srv.URL+"/api/auth/passkey/begin", `{}`)
	id, resp := phone.answer(t, begin)
	sendJSON(t, c, "POST", srv.URL+"/api/auth/passkey", `{"ceremony":"`+id+`","credential":`+resp+`}`)
	if code, _ := sendJSON(t, c, "POST", srv.URL+"/api/auth/passkey", `{"ceremony":"`+id+`","credential":`+resp+`}`); code != 401 {
		t.Fatalf("answer used twice: %d", code)
	}

	// A passkey that isn't on the account signs nobody in.
	if code, _ := newDeviceLike(phone).signIn(t, srv); code != 401 {
		t.Fatalf("unknown passkey: %d", code)
	}

	// Removed, it stops working.
	pid := int(list[0].(map[string]any)["id"].(float64))
	if code, _ := sendJSON(t, b, "DELETE", srv.URL+"/api/account/passkeys/"+strconv.Itoa(pid), ""); code != 204 {
		t.Fatalf("remove: %d", code)
	}
	if code, _ := phone.signIn(t, srv); code != 401 {
		t.Fatalf("removed passkey signed in: %d", code)
	}
}

// newDeviceLike is a different device claiming the same account.
func newDeviceLike(d *device) *device {
	o := newDevice()
	o.auth.AddCredential(o.cred)
	o.auth.Options.UserHandle = d.auth.Options.UserHandle
	return o
}

func TestAPasskeyConfirmsItsYou(t *testing.T) {
	srv, _, _, _ := mailServer(t)
	b := register(t, srv, "ada", "a long password")
	phone := newDevice()
	phone.addPasskey(t, srv, b, "Phone")
	bob := register(t, srv, "bob", "another long password")
	laptop := newDevice()
	laptop.addPasskey(t, srv, bob, "Laptop")

	later(t, 11*time.Minute)
	if code, body := sendJSON(t, b, "GET", srv.URL+"/api/auth/confirm", ""); code != 200 || body["passkey"] != true || body["fresh"] != false {
		t.Fatalf("confirm ways: %d %v", code, body)
	}
	if code, body := sendJSON(t, b, "POST", srv.URL+"/api/account/tokens", `{"name":"grafana"}`); code != 403 || body["confirm"] != true {
		t.Fatalf("stale change: %d %v", code, body)
	}
	code, body := sendJSON(t, b, "POST", srv.URL+"/api/auth/confirm/passkey/begin", `{}`)
	if code != 200 {
		t.Fatalf("begin confirm: %d %v", code, body)
	}
	id, resp := phone.answer(t, body)
	if code, body := sendJSON(t, b, "POST", srv.URL+"/api/auth/confirm/passkey", `{"ceremony":"`+id+`","credential":`+resp+`}`); code != 204 {
		t.Fatalf("confirm: %d %v", code, body)
	}
	if code, body := sendJSON(t, b, "POST", srv.URL+"/api/account/tokens", `{"name":"grafana"}`); code != 201 {
		t.Fatalf("after confirm: %d %v", code, body)
	}

	// Someone else's passkey can't confirm for ada.
	later(t, 22*time.Minute)
	_, body = sendJSON(t, b, "POST", srv.URL+"/api/auth/confirm/passkey/begin", `{}`)
	id, resp = laptop.answer(t, body)
	if code, _ := sendJSON(t, b, "POST", srv.URL+"/api/auth/confirm/passkey", `{"ceremony":"`+id+`","credential":`+resp+`}`); code != 401 {
		t.Fatalf("bob's passkey confirmed ada: %d", code)
	}
}

func TestSeeAndEndSignIns(t *testing.T) {
	srv, _, _, _ := mailServer(t)
	home := register(t, srv, "ada", "a long password")
	work := signInBrowser(t, srv.URL, `{"username":"ada","password":"a long password"}`)

	code, body := sendJSON(t, work, "GET", srv.URL+"/api/account/sessions", "")
	list, _ := body["data"].([]any)
	if code != 200 || len(list) < 2 {
		t.Fatalf("sessions: %d %v", code, body)
	}
	var other string
	for _, s := range list {
		m := s.(map[string]any)
		if m["current"] == true {
			other = m["id"].(string)
		}
		if m["agent"] == "" || m["ip"] == "" {
			t.Fatalf("a sign-in without its device: %v", m)
		}
	}
	if other == "" {
		t.Fatalf("no current sign-in in %v", list)
	}
	if code, _ := sendJSON(t, home, "DELETE", srv.URL+"/api/account/sessions/"+other, ""); code != 204 {
		t.Fatalf("end: %d", code)
	}
	if code, _ := sendJSON(t, work, "GET", srv.URL+"/api/auth/me", ""); code != 401 {
		t.Fatalf("ended sign-in still works: %d", code)
	}
	if code, _ := sendJSON(t, home, "GET", srv.URL+"/api/auth/me", ""); code != 200 {
		t.Fatalf("this browser was signed out: %d", code)
	}
	// Bob can't end Ada's sign-ins.
	bob := register(t, srv, "bob", "another long password")
	_, body = sendJSON(t, home, "GET", srv.URL+"/api/account/sessions", "")
	mine := body["data"].([]any)[0].(map[string]any)["id"].(string)
	if code, _ := sendJSON(t, bob, "DELETE", srv.URL+"/api/account/sessions/"+mine, ""); code != 404 {
		t.Fatalf("bob ended ada's sign-in: %d", code)
	}
}

func TestSecurityChangesAreEmailed(t *testing.T) {
	srv, app, _, box := mailServer(t)
	ctx := context.Background()
	b := register(t, srv, "ada", "a long password")

	// Without a confirmed address, nothing is sent.
	sendJSON(t, b, "POST", srv.URL+"/api/account/tokens", `{"name":"before"}`)
	app.MailOnce(ctx, time.Now())
	if box.count() != 0 {
		t.Fatal("mail went to an address nobody confirmed")
	}

	sendJSON(t, b, "PUT", srv.URL+"/api/account/email", `{"email":"ada@example.com"}`)
	app.MailOnce(ctx, time.Now())
	tok := tokenIn(t, box.last(t), "/verify")
	if code, _ := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/verify", `{"token":"`+tok+`"}`); code != 200 {
		t.Fatal("verify")
	}

	cases := []struct{ method, path, body, subject string }{
		{"POST", "/api/account/tokens", `{"name":"grafana"}`, "new read-only token"},
		{"PUT", "/api/account/password", `{"current":"a long password","new":"a newer long password"}`, "password changed"},
	}
	for _, c := range cases {
		if code, body := sendJSON(t, b, c.method, srv.URL+c.path, c.body); code >= 300 {
			t.Fatalf("%s %s: %d %v", c.method, c.path, code, body)
		}
		app.MailOnce(ctx, time.Now())
		m := box.last(t)
		if m.to != "ada@example.com" || !strings.Contains(m.subject, c.subject) || !strings.Contains(m.body, "https://time.example.com/forgot") {
			t.Fatalf("%s: %+v", c.path, m)
		}
	}

	phone := newDevice()
	phone.addPasskey(t, srv, b, "Phone")
	app.MailOnce(ctx, time.Now())
	if m := box.last(t); !strings.Contains(m.subject, "passkey added") || !strings.Contains(m.body, `"Phone"`) {
		t.Fatalf("passkey mail: %+v", m)
	}

	// A new address: the old one hears of it.
	sendJSON(t, b, "PUT", srv.URL+"/api/account/email", `{"email":"ada@new.example.com"}`)
	app.MailOnce(ctx, time.Now())
	tok = tokenIn(t, box.last(t), "/verify")
	sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/verify", `{"token":"`+tok+`"}`)
	app.MailOnce(ctx, time.Now())
	if m := box.last(t); m.to != "ada@example.com" || !strings.Contains(m.subject, "email changed") {
		t.Fatalf("old address not told: %+v", m)
	}
}

func TestOrgsCanAskAdminsForTwoSteps(t *testing.T) {
	srv, _, _, _ := mailServer(t)
	ada := register(t, srv, "ada", "a long password")
	bob := register(t, srv, "bob", "another long password")
	if code, body := sendJSON(t, ada, "POST", srv.URL+"/api/orgs", `{"slug":"crew","name":"Crew"}`); code != 201 {
		t.Fatalf("org: %d %v", code, body)
	}
	if code, body := sendJSON(t, ada, "POST", srv.URL+"/api/orgs/crew/members", `{"username":"bob","role":"admin"}`); code != 201 {
		t.Fatalf("add bob: %d %v", code, body)
	}
	if code, body := sendJSON(t, bob, "POST", srv.URL+"/api/account/requests/crew/accept", `{}`); code != 200 {
		t.Fatalf("bob says yes: %d %v", code, body)
	}
	on := `{"settings":{"timeout_minutes":15,"member_stats":"everyone","admins_need_2fa":true}}`

	// Ada can't turn it on before she meets it herself.
	if code, _ := sendJSON(t, ada, "PATCH", srv.URL+"/api/orgs/crew", on); code != 409 {
		t.Fatalf("turned on without two steps: %d", code)
	}
	newDevice().addPasskey(t, srv, ada, "Phone")
	if code, body := sendJSON(t, ada, "PATCH", srv.URL+"/api/orgs/crew", on); code != 200 {
		t.Fatalf("turn on: %d %v", code, body)
	}

	// Bob is an admin without a second step: admin pages wait, the rest work.
	if code, body := sendJSON(t, bob, "POST", srv.URL+"/api/orgs/crew/teams", `{"slug":"web","name":"Web"}`); code != 403 || body["need_2fa"] != true {
		t.Fatalf("bob's admin change: %d %v", code, body)
	}
	if code, _ := sendJSON(t, bob, "GET", srv.URL+"/api/orgs/crew/members", ""); code != 200 {
		t.Fatalf("bob's member page: %d", code)
	}
	newDevice().addPasskey(t, srv, bob, "Laptop")
	if code, body := sendJSON(t, bob, "POST", srv.URL+"/api/orgs/crew/teams", `{"slug":"web","name":"Web"}`); code != 201 {
		t.Fatalf("bob with a passkey: %d %v", code, body)
	}
}
