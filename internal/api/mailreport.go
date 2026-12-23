package api

import (
	"context"
	"errors"
	"fmt"
	"html"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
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
		// Later than wk when they have since moved west, back into Sunday.
		if t.WeeklySent >= wk || now.Before(week.Add(digestHour*time.Hour)) {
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
	stop := base + "/unsubscribe#token=" + key
	text, page := weeklyReport(username, summary, in, base, stop)
	heading, _, _ := strings.Cut(summary, "\n")
	return s.queue(ctx, store.Mail{
		Kind:    store.MailReport,
		To:      to,
		Subject: fmt.Sprintf("Your week in code: %s", hm(in.Goal.Done)),
		Body:    text,
		HTML:    page,
		Data:    reportData(heading, in, base, stop),
		Unsub:   base + "/api/mail/unsubscribe?key=" + url.QueryEscape(key),
	})
}

// weeklyReport is the email, as plain text and as HTML. summary is the text
// version's facts; its first line is the heading of both.
func weeklyReport(username, summary string, in heartbeat.Insights, base, unsub string) (string, string) {
	text := fmt.Sprintf(`Hi %s,

%s

See the whole week: %s/

You get this on Mondays because weekly reports are on for your TimeCodin
account. To stop them, open %s
or turn them off on your account page.
`, username, summary, base, unsub)

	heading, _, _ := strings.Cut(summary, "\n")
	return text, reportPage(heading, in, base, unsub)
}

// reportPage is the HTML version. Mail apps drop web fonts, SVG and style
// sheets, so it is a table with inline styles, and the braces are typed.
func reportPage(heading string, in heartbeat.Insights, base, unsub string) string {
	const (
		sans = `font-family:'Hanken Grotesk',-apple-system,BlinkMacSystemFont,'Segoe UI',Helvetica,Arial,sans-serif`
		mono = `font-family:'Martian Mono',ui-monospace,Menlo,Consolas,monospace`
		cell = `padding:12px 0;border-top:1px solid #e4e3e0;font-size:14px;line-height:1.4;`
	)
	mins := int(in.Goal.Done/60 + 0.5)
	unit := func(u string) string {
		return `<span style="font-size:20px;letter-spacing:0;color:#66696f">&#8202;` + u + `</span>`
	}
	total := strconv.Itoa(mins%60) + unit("m")
	if mins >= 60 {
		total = fmt.Sprintf("%d%s %02d%s", mins/60, unit("h"), mins%60, unit("m"))
	}

	line := weekChange(in)

	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"></head>`)
	b.WriteString(`<body style="margin:0;padding:32px 16px;background:#f3f3f0;` + sans + `;color:#14161b">`)
	b.WriteString(`<div style="max-width:488px;margin:0 auto;background:#ffffff;border-radius:14px;padding:36px">`)
	b.WriteString(`<p style="margin:0 0 28px;` + mono + `;font-size:15px;font-weight:500;letter-spacing:-0.06em"><span style="color:#2769c6">{}</span> timecodin</p>`)
	fmt.Fprintf(&b, `<h1 style="margin:0;font-size:14px;line-height:1.5;font-weight:400;color:#66696f;text-align:center">%s</h1>`, html.EscapeString(heading))
	brace := func(c string) string {
		return `<span style="font-weight:200;color:#cbcac7" aria-hidden="true">` + c + `</span>`
	}
	fmt.Fprintf(&b, `<p style="margin:12px 0;font-size:56px;line-height:1.1;font-weight:300;letter-spacing:-0.04em;text-align:center;white-space:nowrap">%s %s %s</p>`, brace("{"), total, brace("}"))
	if line != "" {
		fmt.Fprintf(&b, `<p style="margin:0;font-size:18px;line-height:1.3;font-weight:600;text-align:center">%s</p>`, line)
	}

	b.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin-top:28px;border-collapse:collapse">`)
	for _, r := range reportRows(in) {
		fmt.Fprintf(&b, `<tr><td style="%scolor:#66696f">%s</td><td align="right" style="%sfont-weight:500">%s</td></tr>`, cell, html.EscapeString(r.name), cell, html.EscapeString(r.value))
	}
	b.WriteString(`</table>`)
	fmt.Fprintf(&b, `<p style="margin:28px 0 0;text-align:center"><a href="%s/" style="display:inline-block;background:#14161b;color:#fcfbf9;text-decoration:none;padding:11px 18px;border-radius:8px;font-size:14px;font-weight:500">See the whole week</a></p>`, html.EscapeString(base))
	b.WriteString(`</div>`)
	fmt.Fprintf(&b, `<p style="max-width:488px;margin:20px auto 0;font-size:12px;line-height:1.5;color:#66696f;text-align:center">You get this on Mondays because weekly reports are on for your TimeCodin account. <a href="%s" style="color:#66696f">Stop these emails</a>.</p>`, html.EscapeString(unsub))
	b.WriteString(`</body></html>`)
	return b.String()
}

// weekChange compares the week with the one before, or is empty when that one
// had no coding.
func weekChange(in heartbeat.Insights) string {
	if before := in.Goal.LastWk; before > 0 {
		switch change := math.Round((in.Goal.Done - before) / before * 100); {
		case change > 0:
			return fmt.Sprintf("Up %.0f%% on the week before", change)
		case change < 0:
			return fmt.Sprintf("Down %.0f%% on the week before", -change)
		default:
			return "The same as the week before"
		}
	}
	return ""
}

type reportRow struct{ name, value string }

// reportRows are the facts under the week's total.
func reportRows(in heartbeat.Insights) []reportRow {
	var rows []reportRow
	row := func(name, value string) { rows = append(rows, reportRow{name, value}) }
	var best heartbeat.GoalDay
	for _, d := range in.Goal.Days {
		if d.Seconds > best.Seconds {
			best = d
		}
	}
	if day, err := time.Parse("2006-01-02", best.Date); err == nil {
		row("Best day", day.Format("Monday")+", "+hm(best.Seconds))
	}
	if top := topProjects(in.Week); len(top) > 0 {
		row("Top project", top[0].name+", "+hm(top[0].secs))
	}
	row("Focus sessions", strconv.Itoa(in.Focus.Week))
	row("Streak", fmt.Sprintf("%d day%s", in.Streak.Current, plural(in.Streak.Current)))
	if t := in.Goal.Target; t > 0 {
		state := fmt.Sprintf("%.0f%% of %s", in.Goal.Done/t*100, hm(t))
		if in.Goal.Done >= t {
			state = hm(t) + ", reached"
		}
		row("Weekly goal", state)
	}
	for _, g := range in.Projects {
		state := fmt.Sprintf("%.0f%% of %s", min(100, g.Done/g.Target*100), hm(g.Target))
		if g.Reached {
			state = hm(g.Target) + ", reached"
		}
		row(g.Project+" goal", state)
	}
	for _, r := range in.Records {
		if r.New {
			row("New record", r.Label)
		}
	}
	return rows
}

// reportData is the report for a template to fill in.
func reportData(heading string, in heartbeat.Insights, base, unsub string) string {
	change := weekChange(in)
	if change == "" {
		change = "No coding time the week before"
	}
	var rows []map[string]string
	for _, r := range reportRows(in) {
		rows = append(rows, map[string]string{"name": r.name, "value": r.value})
	}
	return mailData(map[string]any{
		"heading": heading, "total": hm(in.Goal.Done), "change": change, "rows": rows, "link": base + "/", "unsubscribe": unsub,
	})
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
