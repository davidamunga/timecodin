package api

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

// The weekly report by email: the same summary as the webhook digest, sent on
// Monday morning in each person's own time zone to their confirmed address.
// It is on unless they turn it off, and each one carries a link, and the
// List-Unsubscribe header, that turns it off without signing in.

func (s *Server) mailReportRoutes(mux *http.ServeMux) {
	mux.HandleFunc("PUT /api/account/email/reports", s.signedIn(s.putMailReports))
	mux.HandleFunc("POST /api/account/email/reports/test", s.signedIn(s.postReportTest))
	mux.HandleFunc("DELETE /api/account/email/bounce", s.signedIn(s.deleteBounce))
	mux.HandleFunc("POST /api/mail/unsubscribe", s.postUnsubscribe)
}

// errNoWeek answers a test report when there is nothing to report.
var errNoWeek = errors.New("no coding time last week")

// ReportsOnce queues every weekly report that is due at now.
func (s *Server) ReportsOnce(ctx context.Context, now time.Time) {
	if s.cfg.Mail == nil {
		return
	}
	targets, err := s.store.ReportTargets(ctx)
	if err != nil {
		s.log.Error("reports: list", "err", err)
		return
	}
	for _, t := range targets {
		loc := zoneOf(t.Timezone)
		week := weekStart(now.In(loc))
		wk := week.Format(time.DateOnly)
		if t.WeeklySent == wk || now.Before(week.Add(digestHour*time.Hour)) {
			continue
		}
		if err := s.queueWeeklyReport(ctx, t.UserID, t.Username, t.Email, loc, week); err != nil && !errors.Is(err, errNoWeek) {
			s.log.Warn("reports: queue", "user", t.UserID, "err", err)
			continue // try again next tick
		}
		// A quiet week is marked too: no email about nothing.
		if err := s.store.MarkWeeklySent(ctx, t.UserID, wk); err != nil {
			s.log.Error("reports: mark", "user", t.UserID, "err", err)
		}
	}
}

// queueWeeklyReport puts the report on the week before thisWeek in the
// outbox, or returns errNoWeek when that week had no coding time.
func (s *Server) queueWeeklyReport(ctx context.Context, uid int64, username, to string, loc *time.Location, thisWeek time.Time) error {
	in, err := s.computeInsights(ctx, uid, loc, thisWeek.Add(-time.Second))
	if err != nil {
		return err
	}
	if in.Goal.Done < 60 {
		return errNoWeek
	}
	key, err := s.store.UnsubscribeKey(ctx, uid)
	if err != nil {
		return err
	}
	base := strings.TrimRight(s.cfg.PublicURL, "/")
	week := thisWeek.AddDate(0, 0, -7)
	summary := digestText(in, week)
	text, page := weeklyReport(username, summary, base, base+"/unsubscribe#token="+key)
	return s.queue(ctx, store.Mail{
		Kind:    store.MailReport,
		To:      to,
		Subject: fmt.Sprintf("Your week in code: %s", hm(in.Goal.Done)),
		Body:    text,
		HTML:    page,
		Unsub:   base + "/api/mail/unsubscribe?key=" + url.QueryEscape(key),
	})
}

// weeklyReport is the email, as plain text and as HTML. summary's first line
// is its heading; the rest are the week's facts.
func weeklyReport(username, summary, base, unsub string) (string, string) {
	lines := strings.Split(summary, "\n")
	text := fmt.Sprintf(`Hi %s,

%s

See the whole week: %s/

You get this on Mondays because weekly reports are on for your TimeCodin
account. To stop them, open %s
or turn them off on your account page.
`, username, summary, base, unsub)

	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><body style="margin:0;padding:24px;background:#f6f5f2;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Helvetica,Arial,sans-serif;color:#1d1c1a">`)
	b.WriteString(`<div style="max-width:520px;margin:0 auto;background:#fffefb;border:1px solid #e4e1da;border-radius:12px;padding:28px">`)
	fmt.Fprintf(&b, `<p style="margin:0 0 4px;font-size:13px;color:#6b675f">Hi %s,</p>`, html.EscapeString(username))
	fmt.Fprintf(&b, `<h1 style="margin:0 0 18px;font-size:20px;line-height:1.3">%s</h1>`, html.EscapeString(lines[0]))
	for _, l := range lines[1:] {
		fmt.Fprintf(&b, `<p style="margin:0 0 10px;font-size:15px;line-height:1.5">%s</p>`, html.EscapeString(l))
	}
	fmt.Fprintf(&b, `<p style="margin:22px 0 0"><a href="%s/" style="display:inline-block;background:#1d1c1a;color:#fffefb;text-decoration:none;padding:10px 16px;border-radius:8px;font-size:14px">See the whole week</a></p>`, html.EscapeString(base))
	b.WriteString(`</div>`)
	fmt.Fprintf(&b, `<p style="max-width:520px;margin:16px auto 0;font-size:12px;line-height:1.5;color:#6b675f">You get this on Mondays because weekly reports are on for your TimeCodin account. <a href="%s" style="color:#6b675f">Stop these emails</a>.</p>`, html.EscapeString(unsub))
	b.WriteString(`</body></html>`)
	return text, b.String()
}

func (s *Server) putMailReports(w http.ResponseWriter, r *http.Request, u store.User) {
	var req struct {
		Weekly *bool `json:"weekly"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.Weekly == nil {
		writeErr(w, http.StatusBadRequest, "say whether weekly reports are on")
		return
	}
	if err := s.store.SetWeeklyReport(r.Context(), u.ID, *req.Weekly); err != nil {
		s.fail(w, err, "mail prefs")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"weekly": *req.Weekly})
}

// postReportTest sends last week's report now, so people can see one.
func (s *Server) postReportTest(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.cfg.Mail == nil {
		writeErr(w, http.StatusConflict, errNoMail)
		return
	}
	ctx := r.Context()
	e, err := s.store.UserEmail(ctx, u.ID)
	if err != nil {
		s.fail(w, err, "report test")
		return
	}
	if e.Email == "" {
		writeErr(w, http.StatusBadRequest, "Confirm an email address first.")
		return
	}
	if !s.mayEmail("to:"+e.Email, fmt.Sprint("user:", u.ID)) {
		writeErr(w, http.StatusTooManyRequests, "That’s a lot of emails. Try again in an hour.")
		return
	}
	prefs, err := s.store.Prefs(ctx, u.ID)
	if err != nil {
		s.fail(w, err, "report test")
		return
	}
	loc := zoneOf(prefs.Timezone)
	err = s.queueWeeklyReport(ctx, u.ID, u.Username, e.Email, loc, weekStart(time.Now().In(loc)))
	if errors.Is(err, errNoWeek) {
		writeErr(w, http.StatusBadRequest, "There was no coding time last week, so there’s nothing to report yet.")
		return
	}
	if err != nil {
		s.fail(w, err, "report test")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"queued": true})
}

// deleteBounce lets someone whose address bounced try it again, after
// fixing their mailbox.
func (s *Server) deleteBounce(w http.ResponseWriter, r *http.Request, u store.User) {
	e, err := s.store.UserEmail(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "bounce")
		return
	}
	if e.Email != "" {
		if err := s.store.ClearBounce(r.Context(), e.Email); err != nil {
			s.fail(w, err, "bounce")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// postUnsubscribe turns reports off with the key from an email, without
// signing in. Mail apps post here when someone presses Unsubscribe (RFC
// 8058, with the key in the address); the unsubscribe page sends it as
// JSON. Only POST changes anything, so link checkers that open every link
// in an email can't unsubscribe people.
func (s *Server) postUnsubscribe(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	if key == "" && strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		var req struct {
			Key string `json:"key"`
		}
		if !readJSON(w, r, &req) {
			return
		}
		key = req.Key
	}
	ok, err := s.store.Unsubscribe(r.Context(), key)
	if err != nil {
		s.fail(w, err, "unsubscribe")
		return
	}
	if !ok {
		writeErr(w, http.StatusNotFound, "This link isn’t valid. Turn reports off on your account page instead.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"unsubscribed": true})
}
