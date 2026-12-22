package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/davidamunga/timecodin/internal/store"
)

// checkDigestURL accepts an https webhook address. Plain http is allowed only
// on a private instance, where it may point at a server on the LAN.
func (s *Server) checkDigestURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || len(raw) > 500 {
		return errors.New("enter the webhook address, for example https://hooks.slack.com/services/...")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && s.cfg.ForwardPrivate) {
		return errors.New("the webhook address must start with https://")
	}
	return nil
}

// hostOf shows which service a saved webhook posts to, without the secret path.
func hostOf(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Host
}

// digestHour is when, in the user's own time zone, Monday's digest goes out.
const (
	digestHour     = 9
	digestInterval = 10 * time.Minute
	digestAttempts = 3
)

// failCounter remembers failed deliveries per user for the current week, so
// a broken webhook is tried a few times, not every tick all week.
type failCounter struct {
	mu sync.Mutex
	n  map[string]int
}

func (f *failCounter) add(key string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.n == nil {
		f.n = map[string]int{}
	}
	f.n[key]++
	return f.n[key]
}

// StartDigests sends each user's weekly digest once, on Monday morning in
// their time zone (or as soon after as the server is running), until ctx ends.
func (s *Server) StartDigests(ctx context.Context) {
	go func() {
		t := time.NewTicker(digestInterval)
		defer t.Stop()
		for {
			s.DigestOnce(ctx, time.Now())
			s.ReportsOnce(ctx, time.Now())
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

// DigestOnce sends every digest that is due at now.
func (s *Server) DigestOnce(ctx context.Context, now time.Time) {
	due, err := s.store.DigestDue(ctx)
	if err != nil {
		s.log.Error("digest: list", "err", err)
		return
	}
	client := s.forwardClient()
	for _, t := range due {
		loc := zoneOf(t.Prefs.Timezone)
		local := now.In(loc)
		week := weekStart(local)
		s.goalAlert(ctx, client, t, local)
		if t.Prefs.DigestSentWeek == week.Format(time.DateOnly) || local.Before(week.Add(digestHour*time.Hour)) {
			continue
		}
		err := s.sendDigest(ctx, client, t.UserID, t.Prefs.DigestURL, loc, week)
		key := strconv.FormatInt(t.UserID, 10) + "|" + week.Format(time.DateOnly)
		if err != nil {
			s.log.Warn("digest: send", "user", t.UserID, "err", err)
			if s.digestFails.add(key) < digestAttempts {
				continue // try again next tick
			}
		}
		if err := s.store.MarkDigestSent(ctx, t.UserID, week.Format(time.DateOnly)); err != nil {
			s.log.Error("digest: mark", "user", t.UserID, "err", err)
		}
	}
}

// postDigestTest sends last week's digest now, so people can see it arrive.
func (s *Server) postDigestTest(w http.ResponseWriter, r *http.Request, u store.User) {
	prefs, err := s.store.Prefs(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "digest prefs")
		return
	}
	if prefs.DigestURL == "" {
		writeErr(w, http.StatusBadRequest, "save a webhook address first")
		return
	}
	if !s.hookTests.try(itoa64(u.ID)) {
		writeErr(w, http.StatusTooManyRequests, "That’s a lot of tests. Try again in an hour.")
		return
	}
	loc := zoneOf(prefs.Timezone)
	if err := s.sendDigest(r.Context(), s.forwardClient(), u.ID, prefs.DigestURL, loc, weekStart(time.Now().In(loc))); err != nil {
		writeErr(w, http.StatusBadGateway, "The webhook didn't accept it: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"sent": true})
}

// sendDigest posts the summary of the week before thisWeek. The body carries
// both "text" (Slack, Mattermost) and "content" (Discord).
func (s *Server) sendDigest(ctx context.Context, client *http.Client, userID int64, hook string, loc *time.Location, thisWeek time.Time) error {
	// Insights as of the last second of Sunday describe exactly that week.
	in, err := s.computeInsights(ctx, userID, loc, thisWeek.Add(-time.Second))
	if err != nil {
		return err
	}
	return postHook(ctx, client, hook, digestText(in, thisWeek.AddDate(0, 0, -7)))
}

// postHook posts a chat message. The body carries both "text" (Slack,
// Mattermost) and "content" (Discord).
func postHook(ctx context.Context, client *http.Client, hook, msg string) error {
	body, _ := json.Marshal(map[string]string{"text": msg, "content": msg})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hook, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "timecodin")
	resp, err := client.Do(req)
	if err != nil {
		var blocked errBlockedAddr
		if errors.As(err, &blocked) {
			return errors.New("that address is on a private network")
		}
		return errors.New("couldn't reach it")
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("it answered %d", resp.StatusCode)
	}
	return nil
}

// digestText is the message: plain lines that read well in any chat app.
func digestText(in heartbeat.Insights, week time.Time) string {
	var b strings.Builder
	end := week.AddDate(0, 0, 6)
	fmt.Fprintf(&b, "Your week in code, %s to %s\n", week.Format("Jan 2"), end.Format("Jan 2"))

	done, before := in.Goal.Done, in.Goal.LastWk
	if done < 60 {
		b.WriteString("No coding time last week. A fresh week starts today.\n")
		return b.String()
	}
	line := "Coded " + hm(done)
	if before > 0 {
		change := (done - before) / before * 100
		switch {
		case change >= 1:
			line += fmt.Sprintf(", up %.0f%% on the week before", change)
		case change <= -1:
			line += fmt.Sprintf(", down %.0f%% on the week before", -change)
		default:
			line += ", the same as the week before"
		}
	}
	b.WriteString(line + "\n")
	if t := in.Goal.Target; t > 0 {
		if done >= t {
			fmt.Fprintf(&b, "Weekly goal of %s: reached\n", hm(t))
		} else {
			fmt.Fprintf(&b, "Weekly goal of %s: %.0f%% of the way\n", hm(t), done/t*100)
		}
	}

	top := topProjects(in.Week)
	if len(top) > 3 {
		top = top[:3]
	}
	if len(top) > 0 {
		parts := make([]string, len(top))
		for i, p := range top {
			parts[i] = p.name + " " + hm(p.secs)
		}
		b.WriteString("Most time on " + strings.Join(parts, ", ") + "\n")
	}

	fmt.Fprintf(&b, "%d focus session%s, %d calm day%s, %d-day streak\n", in.Focus.Week, plural(in.Focus.Week), in.Calm.Week, plural(in.Calm.Week), in.Streak.Current)
	for _, g := range in.Projects {
		state := fmt.Sprintf("%.0f%%", min(100, g.Done/g.Target*100))
		if g.Reached {
			state = "reached"
		}
		fmt.Fprintf(&b, "%s goal of %s: %s\n", g.Project, hm(g.Target), state)
	}
	for _, r := range in.Records {
		if r.New {
			b.WriteString("New record: " + strings.ToLower(r.Label[:1]) + r.Label[1:] + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

type projectTime struct {
	name string
	secs float64
}

// topProjects adds up the timelines by project, most time first.
func topProjects(days []heartbeat.DayTimeline) []projectTime {
	byProject := map[string]float64{}
	for _, d := range days {
		for _, sg := range d.Segments {
			byProject[sg.Project] += sg.Seconds()
		}
	}
	var top []projectTime
	for n, sec := range byProject {
		if n == "" {
			n = "Unknown"
		}
		top = append(top, projectTime{n, sec})
	}
	sort.Slice(top, func(i, j int) bool {
		return top[i].secs > top[j].secs || (top[i].secs == top[j].secs && top[i].name < top[j].name)
	})
	return top
}

func hm(secs float64) string {
	m := int(secs/60 + 0.5)
	if m < 60 {
		return strconv.Itoa(m) + "m"
	}
	return fmt.Sprintf("%dh %dm", m/60, m%60)
}

func zoneOf(name string) *time.Location {
	if name != "" {
		if l, err := time.LoadLocation(name); err == nil {
			return l
		}
	}
	return time.UTC
}

// weekStart is the Monday midnight of t's week, in t's location.
func weekStart(t time.Time) time.Time {
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
}

// goalAlert posts a heads-up on Thursday morning when a weekly goal is
// falling behind: early enough to catch up, once a week, and only when the
// gap is real (an hour, or a tenth of the goal).
func (s *Server) goalAlert(ctx context.Context, client *http.Client, t store.DigestTarget, local time.Time) {
	if local.Weekday() != time.Thursday || local.Hour() < digestHour {
		return
	}
	week := weekStart(local).Format(time.DateOnly)
	off, sent, err := s.store.GoalAlerts(ctx, t.UserID)
	if err != nil || off || sent == week {
		return
	}
	in, err := s.computeInsights(ctx, t.UserID, local.Location(), local)
	if err != nil {
		s.log.Warn("goal alert: insights", "user", t.UserID, "err", err)
		return
	}
	if msg := alertText(in, local, t.Prefs.WeekendsOff); msg != "" {
		if err := postHook(ctx, client, t.Prefs.DigestURL, msg); err != nil {
			s.log.Warn("goal alert: send", "user", t.UserID, "err", err)
			return // try again on the next tick
		}
	}
	if err := s.store.SetGoalAlerts(ctx, t.UserID, false, week); err != nil {
		s.log.Error("goal alert: mark", "user", t.UserID, "err", err)
	}
}

// pace is how far through the week's working time now is, from 0 to 1.
// With weekends off, the week is Monday to Friday.
func pace(local time.Time, weekendsOff bool) float64 {
	wk := weekStart(local)
	days := 7
	if weekendsOff {
		days = 5
	}
	var done time.Duration
	for d := range days {
		start := wk.AddDate(0, 0, d)
		done += min(max(local.Sub(start), 0), 24*time.Hour)
	}
	return done.Hours() / float64(days*24)
}

// daysLeft counts today and the working days after it, to Sunday.
func daysLeft(local time.Time, weekendsOff bool) int {
	n := 0
	for d := local; ; d = d.AddDate(0, 0, 1) {
		if !weekendsOff || (d.Weekday() != time.Saturday && d.Weekday() != time.Sunday) {
			n++
		}
		if d.Weekday() == time.Sunday {
			break
		}
	}
	return max(n, 1)
}

func alertText(in heartbeat.Insights, local time.Time, weekendsOff bool) string {
	frac := pace(local, weekendsOff)
	left := daysLeft(local, weekendsOff)
	var lines []string
	if g := in.Goal; g.Target > 0 && !g.Reached {
		expect := g.Target * frac
		if behind := expect - g.Done; behind >= max(3600, g.Target/10) {
			togo := g.Target - g.Done
			lines = append(lines,
				fmt.Sprintf("You're %s behind pace on your weekly goal of %s.", hm(behind), hm(g.Target)),
				fmt.Sprintf("%s done so far; an even pace would be %s by now.", hm(g.Done), hm(expect)),
				fmt.Sprintf("%s to go: about %s a day for the %d days left.", hm(togo), hm(togo/float64(left)), left))
		}
	}
	var projects []string
	for _, p := range in.Projects {
		if p.Target <= 0 || p.Reached {
			continue
		}
		if behind := p.Target*frac - p.Done; behind >= max(1800, p.Target*0.15) {
			projects = append(projects, fmt.Sprintf("- %s: %s of %s, %s behind", p.Project, hm(p.Done), hm(p.Target), hm(behind)))
		}
	}
	if len(projects) > 0 {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, "Project goals behind pace:")
		lines = append(lines, projects...)
	}
	if len(lines) == 0 {
		return ""
	}
	return "TimeCodin · Thursday check-in\n\n" + strings.Join(lines, "\n") + "\n\nA different week? Lower the goal in TimeCodin and this stays quiet."
}
