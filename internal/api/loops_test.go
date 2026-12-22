package api

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

// fakeLoops answers like the Loops API, as its documentation describes it: a
// template is a draft until it is published, a draft is changed only by
// naming its revision, and an email must give every value its template uses.
type fakeLoops struct {
	t         *testing.T
	templates []*fakeTemplate
	sent      []map[string]any
	refuse    string // an answer to every email instead of sending it
}

type fakeTemplate struct {
	id, name          string
	draft, live, rev  string
	draftMsg, liveMsg map[string]string
}

var loopsVar = regexp.MustCompile(`\{data\.(\w+)(?:\[\]\.(\w+))?\}`)

func (f *fakeLoops) item(p *fakeTemplate) map[string]any {
	orNil := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	return map[string]any{"id": p.id, "name": p.name, "draftEmailMessageId": orNil(p.draft), "publishedEmailMessageId": orNil(p.live), "draftEmailMessageContentRevisionId": orNil(p.rev)}
}

func (f *fakeLoops) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	answer := func(code int, v any) { w.WriteHeader(code); json.NewEncoder(w).Encode(v) }
	bad := func(code int, msg string) { answer(code, map[string]any{"message": msg}) }
	if r.Header.Get("Authorization") != "Bearer k3y" {
		answer(401, map[string]any{"success": false, "message": "Invalid API key", "error": "Invalid API key"})
		return
	}
	var in map[string]any
	if b, _ := io.ReadAll(r.Body); len(b) > 0 {
		if err := json.Unmarshal(b, &in); err != nil {
			f.t.Errorf("not JSON: %s", b)
		}
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
	switch {
	case path == "/api-key":
		answer(200, map[string]any{"success": true, "teamName": "Acme"})
		return
	case path == "/transactional-emails" && r.Method == "GET":
		// One on each page, so following pages is tested too.
		at := 0
		fmt.Sscan(r.URL.Query().Get("cursor"), &at)
		data, next := []any{}, any(nil)
		if at < len(f.templates) {
			data = append(data, f.item(f.templates[at]))
			if at+1 < len(f.templates) {
				next = fmt.Sprint(at + 1)
			}
		}
		answer(200, map[string]any{"data": data, "pagination": map[string]any{"nextCursor": next}})
		return
	case path == "/transactional-emails":
		n := fmt.Sprint(len(f.templates))
		p := &fakeTemplate{id: "tpl" + n, name: in["name"].(string), draft: "msg" + n, rev: "rev" + n}
		f.templates = append(f.templates, p)
		answer(201, f.item(p))
		return
	case path == "/transactional":
		f.send(in, answer)
		return
	}
	for _, p := range f.templates {
		switch path {
		case "/transactional-emails/" + p.id + "/draft":
			if p.draft == "" {
				p.draft, p.rev = p.live+"b", p.live+"r"
			}
			answer(200, f.item(p))
			return
		case "/email-messages/" + p.draft:
			if in["expectedRevisionId"] != p.rev {
				bad(409, "stale revision")
				return
			}
			p.draftMsg = map[string]string{}
			for k, v := range in {
				p.draftMsg[k] = v.(string)
			}
			answer(200, map[string]any{"id": p.draft})
			return
		case "/transactional-emails/" + p.id + "/publish":
			if p.draft == "" {
				bad(409, "No draft to publish")
				return
			}
			p.live, p.liveMsg, p.draft, p.rev = p.draft, p.draftMsg, "", ""
			answer(200, f.item(p))
			return
		}
	}
	f.t.Errorf("unexpected %s %s", r.Method, r.URL)
	bad(404, "not found")
}

func (f *fakeLoops) send(in map[string]any, answer func(int, any)) {
	if f.refuse != "" {
		answer(400, json.RawMessage(f.refuse))
		return
	}
	for _, p := range f.templates {
		if p.id != in["transactionalId"] || p.liveMsg == nil {
			continue
		}
		data := in["dataVariables"].(map[string]any)
		for _, v := range loopsVar.FindAllStringSubmatch(p.liveMsg["subject"]+p.liveMsg["lmx"], -1) {
			switch got := data[v[1]].(type) {
			case string:
				if got == "" || v[2] != "" {
					f.t.Errorf("%s: %s is %q", p.name, v[0], got)
				}
			case []any:
				for _, item := range got {
					if s, _ := item.(map[string]any)[v[2]].(string); v[2] != "" && s == "" {
						f.t.Errorf("%s: an item lacks %s", p.name, v[0])
					}
				}
				if len(got) == 0 {
					f.t.Errorf("%s: %s is empty", p.name, v[0])
				}
			default:
				f.t.Errorf("%s: no %s", p.name, v[0])
			}
		}
		f.sent = append(f.sent, in)
		answer(200, map[string]any{"success": true, "emailId": "e1"})
		return
	}
	answer(404, map[string]any{"success": false, "message": "Transactional email not found.", "error": map[string]string{"path": "transactionalId"}})
}

func startLoops(t *testing.T) (*fakeLoops, string) {
	f := &fakeLoops{t: t}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, strings.TrimPrefix(srv.URL, "http://")
}

func setUpLoops(t *testing.T, host string, reset bool) string {
	t.Helper()
	setting, err := SetUpLoops(context.Background(), LoopsSetup{Host: host, Key: "k3y", From: "hello", Reset: reset, Say: t.Logf})
	if err != nil {
		t.Fatal(err)
	}
	return setting
}

// Every email TimeCodin sends goes through the two templates, with a value
// for everything they show.
func TestEmailsThroughLoops(t *testing.T) {
	ctx := context.Background()
	f, host := startLoops(t)
	f.templates = []*fakeTemplate{{id: "theirs", name: "Welcome", live: "m"}}
	m, err := NewMailer(setUpLoops(t, host, false), "", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.templates) != 3 || f.templates[1].liveMsg["fromEmail"] != "hello" {
		t.Fatalf("templates: %+v", f.templates)
	}

	srv, app, _, _ := mailServer(t)
	app.cfg.Mail = m
	b := register(t, srv, "ada", "first password")
	last := func(subject string) map[string]any {
		t.Helper()
		app.MailOnce(ctx, time.Now())
		if len(f.sent) == 0 {
			t.Fatal("nothing was sent")
		}
		data := f.sent[len(f.sent)-1]["dataVariables"].(map[string]any)
		if data["subject"] != subject {
			t.Fatalf("subject %q, want %q", data["subject"], subject)
		}
		return data
	}
	sendJSON(t, b, "PUT", srv.URL+"/api/account/email", `{"email":"ada@example.com"}`)
	link := last("Confirm your email for TimeCodin")["link"].(string)
	_, tok, _ := strings.Cut(link, "/verify#token=")
	if code, _ := sendJSON(t, b, "POST", srv.URL+"/api/auth/verify", `{"token":"`+tok+`"}`); code != 200 {
		t.Fatalf("the link in the button: %d", code)
	}
	sendJSON(t, srv.Client(), "POST", srv.URL+"/api/auth/forgot", `{"login":"ada"}`)
	if l := last("Reset your TimeCodin password")["link"].(string); !strings.Contains(l, "/reset#token=") {
		t.Fatalf("reset link: %q", l)
	}
	// People choose organization names, so markup in one must not work.
	sendJSON(t, b, "POST", srv.URL+"/api/orgs", `{"name":"<a href=x>Acme</a>","slug":"acme"}`)
	sendJSON(t, b, "POST", srv.URL+"/api/orgs/acme/invites", `{"email":"bob@example.com"}`)
	data := last("ada invited you to ‹a href=x›Acme‹/a› on TimeCodin")
	if s := fmt.Sprint(data); strings.ContainsAny(s, "<>") {
		t.Errorf("markup went out: %s", s)
	}
}

func TestReportThroughLoops(t *testing.T) {
	ctx := context.Background()
	f, host := startLoops(t)
	m, err := NewMailer(setUpLoops(t, host, false), "", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	_, app, _, _, _ := reportServer(t, Config{})
	app.cfg.Mail = m
	berlin, _ := time.LoadLocation("Europe/Berlin")
	app.ReportsOnce(ctx, time.Date(2026, 3, 9, 9, 10, 0, 0, berlin))
	app.MailOnce(ctx, time.Now())
	if len(f.sent) != 1 || f.sent[0]["transactionalId"] != f.templates[1].id {
		t.Fatalf("sent: %+v", f.sent)
	}
	data := f.sent[0]["dataVariables"].(map[string]any)
	if data["total"] != "2h 0m" || data["change"] != "No coding time the week before" || !strings.Contains(data["unsubscribe"].(string), "/unsubscribe#token=") {
		t.Fatalf("report: %+v", data)
	}
	if !strings.Contains(fmt.Sprint(data["rows"]), "Top project") {
		t.Fatalf("rows: %v", data["rows"])
	}
}

// Setting up again changes nothing, unless asked to put the design back.
func TestLoopsSetupAgain(t *testing.T) {
	f, host := startLoops(t)
	first := setUpLoops(t, host, false)
	f.templates[0].liveMsg["lmx"] = "<Paragraph>mine</Paragraph>"
	if again := setUpLoops(t, host, false); again != first || len(f.templates) != 2 {
		t.Fatalf("again: %q, then %q", first, again)
	}
	if f.templates[0].liveMsg["lmx"] != "<Paragraph>mine</Paragraph>" {
		t.Fatal("a changed design was replaced")
	}
	if setUpLoops(t, host, true); f.templates[0].liveMsg["lmx"] != loopsAccountLMX {
		t.Fatal("-reset left the changed design")
	}
	// A template made but never published, as after a failed try, is finished.
	f.templates[1].live, f.templates[1].draft, f.templates[1].rev = "", "d", "r"
	if setUpLoops(t, host, false); f.templates[1].live == "" || len(f.templates) != 2 {
		t.Fatal("an unfinished template was not published")
	}
	_, err := SetUpLoops(context.Background(), LoopsSetup{Host: host, Key: "wrong", From: "hello", Say: t.Logf})
	if err == nil || !strings.Contains(err.Error(), "Invalid API key") || strings.Contains(err.Error(), "wrong") {
		t.Fatalf("a wrong key: %v", err)
	}
}

func TestLoopsRefusals(t *testing.T) {
	f, host := startLoops(t)
	m, _ := NewMailer(setUpLoops(t, host, false), "", slog.New(slog.DiscardHandler))
	send := func() error { return SendTest(context.Background(), m, "ada@example.com", "https://time.example.com") }
	if err := send(); err != nil {
		t.Fatal(err)
	}
	var bounce *BounceError
	f.refuse = `{"success":false,"message":"Email not sendable","error":{"path":"email","reason":"blocked"}}`
	if err := send(); !errors.As(err, &bounce) || !strings.Contains(bounce.Reason, "blocked") {
		t.Fatalf("a refused address: %v", err)
	}
	f.refuse = `{"success":false,"message":"Missing required data variable(s): x","error":{"path":"dataVariables"}}`
	if err := send(); err == nil || errors.As(err, &bounce) {
		t.Fatalf("our mistake counts as a bounce: %v", err)
	}
	if err := m.Send(context.Background(), Message{To: "a@example.com", Text: "old"}); err == nil {
		t.Fatal("an email without its parts was sent")
	}
	for _, raw := range []string{"loops://k@app.loops.so", "loops://app.loops.so?account=a&report=b", "loops://k@evil.test?account=a&report=b"} {
		if _, err := NewMailer(raw, "", nil); err == nil || strings.Contains(err.Error(), "k@") {
			t.Errorf("%s: %v", raw, err)
		}
	}
}

// Loops refuses a template with a tag or attribute it doesn't know, or drops
// it. These are the ones its documentation lists.
func TestLoopsTemplatesAreValid(t *testing.T) {
	pad := " paddingTop paddingRight paddingBottom paddingLeft blockColor blockBorderRadius"
	known := map[string]string{
		"Style":      "backgroundColor backgroundXPadding backgroundYPadding bodyColor bodyXPadding bodyYPadding bodyFontFamily bodyFontCategory borderRadius textBaseColor textBaseFontSize textBaseLineHeight textLinkColor",
		"Paragraph":  "fontSize lineHeight align" + pad,
		"H1":         "fontSize lineHeight align" + pad,
		"Button":     "href align bgColor textColor borderRadius innerXPadding innerYPadding fontSize" + pad,
		"Divider":    "align width borderWidth color" + pad,
		"Columns":    "gap widths verticalAlignment stackOnMobile" + pad,
		"ColumnItem": "", "For": "variable", "Strong": "textColor", "Underline": "textColor", "Text": "textColor", "Link": "href",
	}
	for _, tpl := range loopsTemplates {
		d := xml.NewDecoder(strings.NewReader("<doc>" + tpl.lmx + "</doc>"))
		for {
			tok, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("%s: %v", tpl.name, err)
			}
			el, ok := tok.(xml.StartElement)
			if !ok || el.Name.Local == "doc" {
				continue
			}
			attrs, ok := known[el.Name.Local]
			if !ok {
				t.Errorf("%s: <%s>", tpl.name, el.Name.Local)
			}
			for _, a := range el.Attr {
				if !strings.Contains(" "+attrs+" ", " "+a.Name.Local+" ") {
					t.Errorf("%s: <%s %s>", tpl.name, el.Name.Local, a.Name.Local)
				}
			}
		}
		if rest := loopsVar.ReplaceAllString(tpl.lmx, ""); strings.ContainsAny(strings.NewReplacer("{data.intro}", "").Replace(rest), "{}") {
			t.Errorf("%s: a brace that isn't a variable", tpl.name)
		}
	}
}
