package api

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

type sentMail struct{ to, subject, body, html, unsub string }

// inbox is a Mailer that keeps what it is given.
type inbox struct {
	mu   sync.Mutex
	got  []sentMail
	fail error
}

func (b *inbox) Send(_ context.Context, m Message) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fail != nil {
		return b.fail
	}
	b.got = append(b.got, sentMail{m.To, m.Subject, m.Text, m.HTML, m.Unsubscribe})
	return nil
}

func (b *inbox) count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.got)
}

func (b *inbox) last(t *testing.T) sentMail {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.got) == 0 {
		t.Fatal("no email was sent")
	}
	return b.got[len(b.got)-1]
}

var linkToken = regexp.MustCompile(`(https?://\S+?)#token=([0-9a-f]{64})`)

func tokenIn(t *testing.T, m sentMail, path string) string {
	t.Helper()
	got := linkToken.FindStringSubmatch(m.body)
	if got == nil || !strings.HasSuffix(got[1], path) {
		t.Fatalf("no %s link in %q", path, m.body)
	}
	return got[2]
}

func mailServer(t *testing.T) (*httptest.Server, *Server, store.Store, *inbox) {
	t.Helper()
	st := openTestStore(t)
	t.Cleanup(func() { st.Close() })
	box := &inbox{}
	app := New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{AllowSignup: true, Mail: box, PublicURL: "https://time.example.com"})
	srv := httptest.NewServer(app.Handler())
	t.Cleanup(srv.Close)
	return srv, app, st, box
}

func register(t *testing.T, srv *httptest.Server, name, password string) *http.Client {
	t.Helper()
	if code, body := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/register", `{"username":"`+name+`","password":"`+password+`"}`); code != 201 {
		t.Fatalf("register %s: %d %v", name, code, body)
	}
	return signInBrowser(t, srv.URL, `{"username":"`+name+`","password":"`+password+`"}`)
}

func TestConfirmEmailThenResetPassword(t *testing.T) {
	srv, app, _, box := mailServer(t)
	ctx := context.Background()
	b := register(t, srv, "ada", "first password")

	if code, body := sendJSON(t, b, "PUT", srv.URL+"/api/account/email", `{"email":"Ada@Example.com"}`); code != 202 || body["pending"] != "ada@example.com" {
		t.Fatalf("set email: %d %v", code, body)
	}
	if box.count() != 0 {
		t.Fatal("the email went out before the outbox was worked")
	}
	app.MailOnce(ctx, time.Now())
	m := box.last(t)
	if m.to != "ada@example.com" || !strings.Contains(m.body, "https://time.example.com/verify#token=") {
		t.Fatalf("verify email: %+v", m)
	}
	tok := tokenIn(t, m, "/verify")

	// Forgetting the password does nothing until the address is confirmed.
	sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/forgot", `{"login":"ada"}`)
	app.MailOnce(ctx, time.Now())
	if box.count() != 1 {
		t.Fatal("a reset went to an address nobody confirmed")
	}

	if code, body := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/verify", `{"token":"`+tok+`"}`); code != 200 {
		t.Fatalf("verify: %d %v", code, body)
	}
	if code, _ := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/verify", `{"token":"`+tok+`"}`); code != 404 {
		t.Fatalf("a link used twice: %d", code)
	}
	_, acct := sendJSON(t, b, "GET", srv.URL+"/api/account", "")
	if e, _ := acct["email"].(map[string]any); e["email"] != "ada@example.com" || e["pending"] != nil {
		t.Fatalf("account after confirming: %v", acct)
	}

	// Unknown accounts get the same answer and no email.
	for _, login := range []string{"nobody", "nobody@example.com"} {
		if code, _ := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/forgot", `{"login":"`+login+`"}`); code != 202 {
			t.Fatalf("forgot %s: %d", login, code)
		}
	}
	app.MailOnce(ctx, time.Now())
	if box.count() != 1 {
		t.Fatal("an email went out for an account that doesn't exist")
	}

	if code, _ := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/forgot", `{"login":"ADA@example.com"}`); code != 202 {
		t.Fatalf("forgot by email: %d", code)
	}
	app.MailOnce(ctx, time.Now())
	reset := tokenIn(t, box.last(t), "/reset")
	if code, body := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/reset/peek", `{"token":"`+reset+`"}`); code != 200 || body["username"] != "ada" {
		t.Fatalf("peek: %d %v", code, body)
	}
	if code, _ := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/reset", `{"token":"`+reset+`","password":"short"}`); code != 400 {
		t.Fatalf("short password: %d", code)
	}
	if code, body := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/reset", `{"token":"`+reset+`","password":"second password"}`); code != 204 {
		t.Fatalf("reset: %d %v", code, body)
	}
	if code, _ := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/reset", `{"token":"`+reset+`","password":"third password"}`); code != 404 {
		t.Fatalf("a reset link used twice: %d", code)
	}
	if code, _ := sendJSON(t, b, "GET", srv.URL+"/api/account", ""); code != 401 {
		t.Fatalf("the old sign-in still works after a reset: %d", code)
	}
	if code, _ := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/login", `{"username":"ada","password":"first password"}`); code == 200 {
		t.Fatal("the old password still works")
	}
	signInBrowser(t, srv.URL, `{"username":"ada","password":"second password"}`)
}

func TestEmailLinksExpireAndOnlyTheNewestWorks(t *testing.T) {
	srv, app, st, box := mailServer(t)
	ctx := context.Background()
	b := register(t, srv, "ada", "first password")
	sendJSON(t, b, "PUT", srv.URL+"/api/account/email", `{"email":"one@example.com"}`)
	app.MailOnce(ctx, time.Now())
	first := tokenIn(t, box.last(t), "/verify")
	sendJSON(t, b, "PUT", srv.URL+"/api/account/email", `{"email":"two@example.com"}`)
	app.MailOnce(ctx, time.Now())
	second := tokenIn(t, box.last(t), "/verify")
	if code, _ := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/verify", `{"token":"`+first+`"}`); code != 404 {
		t.Fatalf("an older link: %d", code)
	}
	if code, body := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/verify", `{"token":"`+second+`"}`); code != 200 || body["email"] != "two@example.com" {
		t.Fatalf("the newest link: %d %v", code, body)
	}

	ada, _, _ := st.UserForLogin(ctx, "ada")
	tok, err := st.CreateEmailToken(ctx, ada.ID, store.PurposeReset, "two@example.com", -time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/reset", `{"token":"`+tok+`","password":"second password"}`); code != 404 {
		t.Fatalf("an expired reset link: %d", code)
	}
}

func TestOneEmailOneAccountAndLimits(t *testing.T) {
	srv, app, _, box := mailServer(t)
	ctx := context.Background()
	ada := register(t, srv, "ada", "ada password")
	bob := register(t, srv, "bob", "bob password")
	sendJSON(t, ada, "PUT", srv.URL+"/api/account/email", `{"email":"shared@example.com"}`)
	app.MailOnce(ctx, time.Now())
	sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/verify", `{"token":"`+tokenIn(t, box.last(t), "/verify")+`"}`)

	if code, _ := sendJSON(t, bob, "PUT", srv.URL+"/api/account/email", `{"email":"shared@example.com"}`); code != 202 {
		t.Fatalf("bob asks for ada's address: %d (must not tell him it's taken)", code)
	}
	app.MailOnce(ctx, time.Now())
	if code, _ := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/verify", `{"token":"`+tokenIn(t, box.last(t), "/verify")+`"}`); code != 409 {
		t.Fatalf("confirming an address another account has: %d", code)
	}

	for _, bad := range []string{"not an email", "Ada <a@example.com>", "a@localhost", ""} {
		if code, _ := sendJSON(t, bob, "PUT", srv.URL+"/api/account/email", `{"email":"`+bad+`"}`); code != 400 {
			t.Fatalf("email %q: %d", bad, code)
		}
	}

	// bob has used 2 of his 5 emails this hour after this one.
	if code, _ := sendJSON(t, bob, "PUT", srv.URL+"/api/account/email", `{"email":"bob@example.com"}`); code != 202 {
		t.Fatalf("bob's own address: %d", code)
	}
	for i := range 3 {
		if code, _ := sendJSON(t, bob, "POST", srv.URL+"/api/account/email/resend", ""); code != 202 {
			t.Fatalf("resend %d: %d", i, code)
		}
	}
	if code, _ := sendJSON(t, bob, "POST", srv.URL+"/api/account/email/resend", ""); code != 429 {
		t.Fatalf("the sixth email in an hour: %d", code)
	}
}

func TestChangingTheEmailAsksAgain(t *testing.T) {
	srv, _, _, _ := mailServer(t)
	b := register(t, srv, "ada", "ada password")
	later(t, 11*time.Minute)
	if code, body := sendJSON(t, b, "PUT", srv.URL+"/api/account/email", `{"email":"ada@example.com"}`); code != 403 || body["confirm"] != true {
		t.Fatalf("changing the email on a stale sign-in: %d %v", code, body)
	}
	if code, body := sendJSON(t, b, "DELETE", srv.URL+"/api/account/email", ""); code != 403 || body["confirm"] != true {
		t.Fatalf("removing the email on a stale sign-in: %d %v", code, body)
	}
}

func TestWithoutAMailServer(t *testing.T) {
	srv, _ := newServer(t, Config{AllowSignup: true})
	b := register(t, srv, "ada", "ada password")
	if code, _ := sendJSON(t, b, "PUT", srv.URL+"/api/account/email", `{"email":"ada@example.com"}`); code != 409 {
		t.Fatalf("set email without a mail server: %d", code)
	}
	if code, _ := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/forgot", `{"login":"ada"}`); code != 409 {
		t.Fatalf("forgot without a mail server: %d", code)
	}
	if _, cfg := sendJSON(t, srv.Client(), "GET", srv.URL+"/api/auth/config", ""); cfg["email"] != false {
		t.Fatalf("config: %v", cfg)
	}
}

func TestInviteByEmail(t *testing.T) {
	srv, app, _, box := mailServer(t)
	ctx := context.Background()
	b := register(t, srv, "ada", "ada password")
	if code, body := sendJSON(t, b, "POST", srv.URL+"/api/orgs", `{"name":"Acme\r\nBcc: x@evil.test","slug":"acme"}`); code != 201 {
		t.Fatalf("create org: %d %v", code, body)
	}
	code, body := sendJSON(t, b, "POST", srv.URL+"/api/orgs/acme/invites", `{"email":"bob@example.com","max_uses":50}`)
	if code != 201 || body["emailed"] != true {
		t.Fatalf("invite by email: %d %v", code, body)
	}
	if inv, _ := body["invite"].(map[string]any); inv["max_uses"] != float64(1) {
		t.Fatalf("an emailed invite works more than once: %v", body)
	}
	app.MailOnce(ctx, time.Now())
	m := box.last(t)
	if m.to != "bob@example.com" || !strings.Contains(m.body, "https://time.example.com/join/"+body["token"].(string)) || strings.ContainsAny(m.subject, "\r\n") {
		t.Fatalf("invite email: %+v", m)
	}
}

func TestMailRetriesThenGivesUp(t *testing.T) {
	srv, app, st, box := mailServer(t)
	ctx := context.Background()
	_ = srv
	box.fail = errors.New("connection refused")
	if err := st.QueueMail(ctx, store.Mail{To: "a@example.com", Subject: "hi", Body: "body"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	app.MailOnce(ctx, now)
	if due, _ := st.DueMail(ctx, now.Add(30*time.Second), 10); len(due) != 0 {
		t.Fatal("retried straight away")
	}
	for i := 1; i < mailAttempts; i++ {
		now = now.Add(7 * time.Hour)
		app.MailOnce(ctx, now)
	}
	if due, _ := st.DueMail(ctx, now.Add(24*time.Hour), 10); len(due) != 0 {
		t.Fatalf("still trying after %d attempts: %+v", mailAttempts, due)
	}
	box.fail = nil
	st.QueueMail(ctx, store.Mail{To: "b@example.com", Subject: "hi", Body: "body"})
	app.MailOnce(ctx, now)
	if box.count() != 1 || box.last(t).to != "b@example.com" {
		t.Fatal("the next message did not go out")
	}
	if due, _ := st.DueMail(ctx, now.Add(time.Hour), 10); len(due) != 0 {
		t.Fatal("a sent message is due again")
	}
	if got := []time.Duration{mailBackoff(1), mailBackoff(2), mailBackoff(5), mailBackoff(20)}; got[0] != time.Minute || got[1] != 4*time.Minute || got[3] != 6*time.Hour {
		t.Fatalf("backoff: %v", got)
	}
}

// fakeSMTP accepts one message on a local port and hands back what it got.
func fakeSMTP(t *testing.T) (string, <-chan string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	got := make(chan string, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		say := func(s string) { io.WriteString(c, s+"\r\n") }
		say("220 fake")
		var log strings.Builder
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			cmd := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(cmd, "EHLO"):
				say("250-fake\r\n250 8BITMIME")
			case cmd == "DATA":
				say("354 go on")
				for {
					l, err := r.ReadString('\n')
					if err != nil || l == ".\r\n" {
						break
					}
					log.WriteString(l)
				}
				say("250 queued")
			case cmd == "QUIT":
				say("221 bye")
				got <- log.String()
				return
			default:
				log.WriteString(line)
				say("250 ok")
			}
		}
	}()
	return l.Addr().String(), got
}

func TestSMTPMailer(t *testing.T) {
	addr, got := fakeSMTP(t)
	m, err := NewMailer("smtp://"+addr, "timecodin@example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Send(context.Background(), Message{To: "ada@example.com", Subject: "Bcc: x\r\nhi", Text: "body"}); err == nil {
		t.Fatal("a line break in the subject was sent")
	}
	if err := m.Send(context.Background(), Message{To: "ada@example.com", Subject: "Confirm your email — TimeCodin", Text: "Hi ada,\n\nhttps://time.example.com/verify#token=abc\n"}); err != nil {
		t.Fatal(err)
	}
	msg := <-got
	for _, want := range []string{"MAIL FROM:<timecodin@example.com>", "RCPT TO:<ada@example.com>", `From: "TimeCodin" <timecodin@example.com>`, "To: ada@example.com", "Subject: =?utf-8?q?", "Content-Transfer-Encoding: quoted-printable", "verify#token=3Dabc"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message lacks %q:\n%s", want, msg)
		}
	}
	for _, bad := range []string{"", "http://x", "smtp://", "smtp://host"} {
		if _, err := NewMailer(bad, "timecodin@example.com", nil); err == nil && bad != "smtp://host" {
			t.Errorf("-smtp %q was accepted", bad)
		}
	}
	if _, err := NewMailer("smtp://host", "not an address", nil); err == nil {
		t.Error("a bad -mail-from was accepted")
	}
}
