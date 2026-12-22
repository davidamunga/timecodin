package api

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/davidamunga/timecodin/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// reportServer is a server with email, and a user "kim" with a confirmed
// address and two hours of coding in the week of March 2, 2026, in Berlin.
func reportServer(t *testing.T, cfg Config) (*httptest.Server, *Server, store.Store, *inbox, store.User) {
	t.Helper()
	ctx := context.Background()
	st := openTestStore(t)
	t.Cleanup(func() { st.Close() })
	box := &inbox{}
	cfg.AllowSignup, cfg.Mail, cfg.PublicURL = true, box, "https://time.example.com"
	app := New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), cfg)
	srv := httptest.NewServer(app.Handler())
	t.Cleanup(srv.Close)
	u, _, err := st.CreateUser(ctx, "kim")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetPendingEmail(ctx, u.ID, "kim@example.com", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.ConfirmEmail(ctx, u.ID, "kim@example.com", time.Now()); err != nil {
		t.Fatal(err)
	}
	berlin, _ := time.LoadLocation("Europe/Berlin")
	var hbs []heartbeat.Heartbeat
	start := time.Date(2026, 3, 3, 10, 0, 0, 0, berlin)
	for i := 0; i <= 60; i++ {
		hbs = append(hbs, heartbeat.Heartbeat{Entity: "/src/api/main.go", Type: "file", Time: float64(start.Add(time.Duration(i) * 2 * time.Minute).Unix()), Project: "api", Language: "Go"})
	}
	if _, _, err := st.InsertHeartbeats(ctx, u.ID, hbs); err != nil {
		t.Fatal(err)
	}
	if err := st.SetPrefs(ctx, u.ID, store.Prefs{Timezone: "Europe/Berlin"}); err != nil {
		t.Fatal(err)
	}
	return srv, app, st, box, u
}

func TestWeeklyReportByEmail(t *testing.T) {
	ctx := context.Background()
	srv, app, st, box, u := reportServer(t, Config{})
	berlin, _ := time.LoadLocation("Europe/Berlin")

	// Monday March 9, before 09:00 in Berlin: nothing yet.
	app.ReportsOnce(ctx, time.Date(2026, 3, 9, 8, 30, 0, 0, berlin))
	app.MailOnce(ctx, time.Now())
	if box.count() != 0 {
		t.Fatal("sent before Monday morning")
	}
	app.ReportsOnce(ctx, time.Date(2026, 3, 9, 9, 10, 0, 0, berlin))
	app.MailOnce(ctx, time.Now())
	m := box.last(t)
	if m.to != "kim@example.com" || m.subject != "Your week in code: 2h 0m" {
		t.Fatalf("report: %+v", m)
	}
	for _, want := range []string{"Hi kim,", "Your week in code, Mar 2 to Mar 8", "Most time on api 2h 0m", "https://time.example.com/unsubscribe#token="} {
		if !strings.Contains(m.body, want) {
			t.Errorf("text lacks %q:\n%s", want, m.body)
		}
	}
	if !strings.Contains(m.html, "<h1") || !strings.Contains(m.html, "Stop these emails") {
		t.Errorf("no HTML version: %q", m.html)
	}
	for _, want := range []string{"Tuesday, 2h 0m", "api, 2h 0m", "Mar 2 to Mar 8"} {
		if !strings.Contains(m.html, want) {
			t.Errorf("HTML lacks %q", want)
		}
	}
	if !strings.HasPrefix(m.unsub, "https://time.example.com/api/mail/unsubscribe?key=") {
		t.Fatalf("unsubscribe header: %q", m.unsub)
	}

	// Once a week.
	app.ReportsOnce(ctx, time.Date(2026, 3, 10, 12, 0, 0, 0, berlin))
	app.MailOnce(ctx, time.Now())
	if box.count() != 1 {
		t.Fatalf("sent twice in a week: %d", box.count())
	}
	// A week with no coding sends nothing.
	app.ReportsOnce(ctx, time.Date(2026, 3, 16, 9, 10, 0, 0, berlin))
	app.MailOnce(ctx, time.Now())
	if box.count() != 1 {
		t.Fatal("a report about a week with no coding")
	}

	// A mail app's one-click unsubscribe: a form post to the header's address.
	link, _ := url.Parse(m.unsub)
	resp, err := http.Post(srv.URL+link.RequestURI(), "application/x-www-form-urlencoded", strings.NewReader("List-Unsubscribe=One-Click"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("one-click unsubscribe: %d", resp.StatusCode)
	}
	if p, _ := st.MailPrefs(ctx, u.ID); p.Weekly {
		t.Fatal("still subscribed")
	}
	if targets, _ := st.ReportTargets(ctx); len(targets) != 0 {
		t.Fatalf("still a target: %+v", targets)
	}
	if code, _ := sendJSON(t, srv.Client(), "POST", srv.URL+"/api/mail/unsubscribe", `{"key":"not-a-key"}`); code != 404 {
		t.Fatalf("a made-up key: %d", code)
	}
}

func TestDailyLimitPutsAccountMailFirst(t *testing.T) {
	ctx := context.Background()
	_, app, st, box, _ := reportServer(t, Config{MailDailyLimit: 10})
	for range 12 {
		st.QueueMail(ctx, store.Mail{Kind: store.MailReport, To: "r@example.com", Subject: "report", Body: "b"})
	}
	st.QueueMail(ctx, store.Mail{To: "a@example.com", Subject: "reset", Body: "b"})
	app.MailOnce(ctx, time.Now())
	// The reset goes first; reports stop at 9 sent, leaving a tenth of the
	// limit for account mail.
	if box.count() != 9 || box.got[0].subject != "reset" {
		t.Fatalf("sent %d, first %q", box.count(), box.got[0].subject)
	}
	st.QueueMail(ctx, store.Mail{To: "a@example.com", Subject: "reset 2", Body: "b"})
	st.QueueMail(ctx, store.Mail{To: "a@example.com", Subject: "reset 3", Body: "b"})
	app.MailOnce(ctx, time.Now())
	if box.count() != 10 || box.got[9].subject != "reset 2" {
		t.Fatalf("account mail didn't use the kept room, or went past the limit: %d", box.count())
	}
	// A day later there is room again: account mail first, then the 4
	// reports left.
	app.MailOnce(ctx, time.Now().Add(25*time.Hour))
	if box.count() != 15 || box.got[10].subject != "reset 3" {
		t.Fatalf("after a day: %d, %q", box.count(), box.got[10].subject)
	}
	// Reports that waited more than three days are dropped.
	st.QueueMail(ctx, store.Mail{Kind: store.MailReport, To: "r@example.com", Subject: "old", Body: "b"})
	app.MailOnce(ctx, time.Now().Add(4*24*time.Hour))
	for _, m := range box.got[15:] {
		if m.subject == "old" {
			t.Fatal("sent a report that waited four days")
		}
	}
}

func TestBouncedAddressStopsGettingMail(t *testing.T) {
	ctx := context.Background()
	srv, app, st, box, u := reportServer(t, Config{})
	box.fail = &BounceError{Reason: "550 no such user"}
	st.QueueMail(ctx, store.Mail{To: "kim@example.com", Subject: "one", Body: "b"})
	app.MailOnce(ctx, time.Now())
	if r, _, _ := st.Bounce(ctx, "KIM@example.com"); r != "550 no such user" {
		t.Fatalf("bounce not recorded: %q", r)
	}
	if due, _ := st.DueMail(ctx, time.Now().Add(7*time.Hour), 10); len(due) != 0 {
		t.Fatal("a bounce was retried")
	}
	// Nothing more goes to it, reports included.
	box.fail = nil
	st.QueueMail(ctx, store.Mail{To: "kim@example.com", Subject: "two", Body: "b"})
	app.MailOnce(ctx, time.Now())
	if box.count() != 0 {
		t.Fatal("sent to a bounced address")
	}
	if targets, _ := st.ReportTargets(ctx); len(targets) != 0 {
		t.Fatal("a bounced address still gets reports")
	}

	// The account page says so, and "Try again" clears it.
	hash, _ := bcrypt.GenerateFromPassword([]byte("kim password"), bcrypt.MinCost)
	if err := st.SetPassword(ctx, u.ID, string(hash)); err != nil {
		t.Fatal(err)
	}
	b := signInBrowser(t, srv.URL, `{"username":"kim","password":"kim password"}`)
	if _, acct := sendJSON(t, b, "GET", srv.URL+"/api/account", ""); acct["bounced"] != "550 no such user" || acct["weekly_report"] != true {
		t.Fatalf("account: %v", acct)
	}
	if code, _ := sendJSON(t, b, "DELETE", srv.URL+"/api/account/email/bounce", ""); code != 204 {
		t.Fatalf("try again: %d", code)
	}
	if r, _, _ := st.Bounce(ctx, "kim@example.com"); r != "" {
		t.Fatal("bounce not cleared")
	}
	if code, _ := sendJSON(t, b, "PUT", srv.URL+"/api/account/email/reports", `{"weekly":false}`); code != 200 {
		t.Fatalf("turn off: %d", code)
	}
	if _, acct := sendJSON(t, b, "GET", srv.URL+"/api/account", ""); acct["weekly_report"] != false {
		t.Fatalf("still on: %v", acct)
	}
}

func TestSMTPReportHeadersAndBounce(t *testing.T) {
	addr, got := fakeSMTP(t)
	m, err := NewMailer("smtp://"+addr, "reports@example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	err = m.Send(context.Background(), Message{To: "ada@example.com", Subject: "Your week", Text: "plain", HTML: "<p>rich</p>", Unsubscribe: "https://time.example.com/api/mail/unsubscribe?key=abc"})
	if err != nil {
		t.Fatal(err)
	}
	msg := <-got
	for _, want := range []string{"List-Unsubscribe: <https://time.example.com/api/mail/unsubscribe?key=abc>", "List-Unsubscribe-Post: List-Unsubscribe=One-Click", "multipart/alternative", "Content-Type: text/plain", "Content-Type: text/html", "<p>rich</p>"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message lacks %q:\n%s", want, msg)
		}
	}
	if err := m.Send(context.Background(), Message{To: "a@example.com", Subject: "x", Text: "y", Unsubscribe: "https://x\r\nBcc: z"}); err == nil {
		t.Error("a line break in the unsubscribe address was sent")
	}

	// A server that refuses the address with a 5xx is a bounce.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		say := func(s string) { io.WriteString(c, s+"\r\n") }
		say("220 fake")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			switch cmd := strings.ToUpper(strings.TrimSpace(line)); {
			case strings.HasPrefix(cmd, "EHLO"):
				say("250 fake")
			case strings.HasPrefix(cmd, "RCPT"):
				say("550 5.1.1 no such user")
			case cmd == "QUIT":
				say("221 bye")
				return
			default:
				say("250 ok")
			}
		}
	}()
	m2, _ := NewMailer("smtp://"+l.Addr().String(), "reports@example.com", nil)
	err = m2.Send(context.Background(), Message{To: "gone@example.com", Subject: "x", Text: "y"})
	if b, ok := err.(*BounceError); !ok || !strings.Contains(b.Reason, "550") {
		t.Fatalf("want a bounce, got %v", err)
	}
}
