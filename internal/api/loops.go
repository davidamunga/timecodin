package api

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

// Loops (loops.so) designs each email on its own site, as a template, and
// takes only the values to fill in. Two templates cover every email TimeCodin
// sends: one for accounts, and one for the weekly report.

//go:embed loops/account.lmx
var loopsAccountLMX string

//go:embed loops/report.lmx
var loopsReportLMX string

// LoopsHost is where the API is.
const LoopsHost = "app.loops.so"

// loopsClient calls the API with a key.
type loopsClient struct {
	base, key string
	http      *http.Client
}

func newLoopsClient(host, key string) loopsClient {
	scheme := "https"
	if h, _, _ := strings.Cut(host, ":"); isLocalHost(h) {
		scheme = "http" // for tests
	}
	return loopsClient{base: scheme + "://" + host + "/api/v1", key: key, http: &http.Client{
		Timeout: 30 * time.Second,
		// The API doesn't redirect, and the key goes nowhere else.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// loopsError is Loops refusing a request.
type loopsError struct {
	Status        int
	Message, Path string
}

func (e *loopsError) Error() string { return fmt.Sprintf("Loops: %d %s", e.Status, e.Message) }

func (c loopsClient) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		var why struct {
			Message string          `json:"message"`
			Error   json.RawMessage `json:"error"`
		}
		_ = json.Unmarshal(b, &why)
		var at struct{ Path, Reason string }
		_ = json.Unmarshal(why.Error, &at) // sometimes only a string
		if why.Message == "" {
			why.Message = http.StatusText(resp.StatusCode)
		}
		if at.Reason != "" && !strings.Contains(why.Message, at.Reason) {
			why.Message += ": " + at.Reason
		}
		return &loopsError{Status: resp.StatusCode, Message: why.Message, Path: at.Path}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("Loops: unexpected answer: %w", err)
	}
	return nil
}

// loopsMailer sends through the two templates.
type loopsMailer struct {
	loopsClient
	account, report string // template IDs
}

// LoopsSetting is the -smtp value for a key and the two templates.
func LoopsSetting(host, key, account, report string) string {
	q := url.Values{"account": {account}, "report": {report}}
	return (&url.URL{Scheme: "loops", User: url.User(key), Host: host, RawQuery: q.Encode()}).String()
}

func newLoopsMailer(u *url.URL) (Mailer, error) {
	m := loopsMailer{newLoopsClient(u.Host, u.User.Username()), u.Query().Get("account"), u.Query().Get("report")}
	h := u.Hostname()
	if m.key == "" || m.account == "" || m.report == "" || (u.Host != LoopsHost && !isLocalHost(h)) {
		return nil, errors.New(`for Loops, -smtp is the line that "timecodin loops" prints`)
	}
	return m, nil
}

func (m loopsMailer) Send(ctx context.Context, e Message) error {
	id := m.account
	if e.Kind == store.MailReport {
		id = m.report
	}
	if e.Data == "" {
		return errors.New("this email was written before Loops was set up")
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(e.Data), &data); err != nil {
		return err
	}
	data["subject"] = e.Subject
	err := m.call(ctx, http.MethodPost, "/transactional", map[string]any{
		"transactionalId": id, "email": e.To, "dataVariables": noTags(data),
	}, nil)
	var no *loopsError
	if errors.As(err, &no) && no.Status == http.StatusBadRequest && no.Path == "email" {
		return &BounceError{Reason: no.Message}
	}
	return err
}

// noTags swaps < and > for look-alikes in every value. People choose the
// names of organizations and projects, and Loops puts a value into the email as
// it is, so markup in one would become part of it.
func noTags(v any) any {
	switch v := v.(type) {
	case string:
		return strings.NewReplacer("<", "‹", ">", "›").Replace(v)
	case []any:
		for i := range v {
			v[i] = noTags(v[i])
		}
	case map[string]any:
		for k := range v {
			v[k] = noTags(v[k])
		}
	}
	return v
}

// loopsTemplate is a template as TimeCodin makes it.
type loopsTemplate struct{ name, lmx string }

var loopsTemplates = [2]loopsTemplate{
	{"TimeCodin: account email", loopsAccountLMX},
	{"TimeCodin: weekly report", loopsReportLMX},
}

// LoopsSetup is what SetUpLoops is asked to do.
type LoopsSetup struct {
	Host, Key string
	From      string // the part of the sender's address before the @
	Reset     bool   // put TimeCodin's design back in templates that exist
	Say       func(format string, a ...any)
}

type loopsItem struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Published *string `json:"publishedEmailMessageId"`
	Draft     *string `json:"draftEmailMessageId"`
	Revision  *string `json:"draftEmailMessageContentRevisionId"`
}

// SetUpLoops makes the two templates in the account a key belongs to, and
// returns the -smtp value that uses them. Templates that are already there and
// published are left alone, so a changed design stays.
func SetUpLoops(ctx context.Context, o LoopsSetup) (string, error) {
	c := newLoopsClient(o.Host, o.Key)
	var team struct {
		TeamName string `json:"teamName"`
	}
	if err := c.call(ctx, http.MethodGet, "/api-key", nil, &team); err != nil {
		return "", err
	}
	o.Say("Loops account: %s", team.TeamName)

	have := map[string]loopsItem{}
	for cursor, page := "", 0; page < 100; page++ {
		var list struct {
			Data       []loopsItem `json:"data"`
			Pagination struct {
				NextCursor *string `json:"nextCursor"`
			} `json:"pagination"`
		}
		if err := c.call(ctx, http.MethodGet, "/transactional-emails?perPage=50&cursor="+url.QueryEscape(cursor), nil, &list); err != nil {
			return "", err
		}
		for _, t := range list.Data {
			if _, ok := have[t.Name]; !ok {
				have[t.Name] = t
			}
		}
		if list.Pagination.NextCursor == nil || *list.Pagination.NextCursor == "" {
			break
		}
		cursor = *list.Pagination.NextCursor
	}

	var ids [2]string
	for i, want := range loopsTemplates {
		t, ok := have[want.name]
		if ok && t.Published != nil && !o.Reset {
			o.Say("Already there: %s", want.name)
			ids[i] = t.ID
			continue
		}
		var err error
		if ids[i], err = c.putTemplate(ctx, want, t.ID, o.From); err != nil {
			return "", fmt.Errorf("%s: %w", want.name, err)
		}
		o.Say("Ready: %s", want.name)
	}
	return LoopsSetting(o.Host, o.Key, ids[0], ids[1]), nil
}

// putTemplate writes and publishes a template, making it first when id is "".
func (c loopsClient) putTemplate(ctx context.Context, want loopsTemplate, id, from string) (string, error) {
	path, body := "/transactional-emails", any(map[string]string{"name": want.name})
	if id != "" {
		path, body = path+"/"+url.PathEscape(id)+"/draft", nil
	}
	var t loopsItem
	if err := c.call(ctx, http.MethodPost, path, body, &t); err != nil {
		return "", err
	}
	if t.ID == "" || t.Draft == nil || t.Revision == nil {
		return "", errors.New("Loops gave no draft to write to")
	}
	if err := c.call(ctx, http.MethodPost, "/email-messages/"+url.PathEscape(*t.Draft), map[string]string{
		"expectedRevisionId": *t.Revision,
		"subject":            "{data.subject}",
		"fromName":           "TimeCodin",
		"fromEmail":          from,
		"emailFormat":        "styled",
		"lmx":                want.lmx,
	}, nil); err != nil {
		return "", err
	}
	return t.ID, c.call(ctx, http.MethodPost, "/transactional-emails/"+url.PathEscape(t.ID)+"/publish", nil, nil)
}

// SendTest sends a sample account email, to see that mail arrives.
func SendTest(ctx context.Context, m Mailer, to, link string) error {
	l := letter{
		Intro: []string{"This is a test from TimeCodin.", "If you can read it, email works."},
		Label: "Open TimeCodin",
		Link:  link,
		Outro: []string{"There is nothing you need to do."},
	}
	return m.Send(ctx, Message{Kind: store.MailAccount, To: to, Subject: "TimeCodin can send email", Text: l.text(), Data: l.data()})
}
