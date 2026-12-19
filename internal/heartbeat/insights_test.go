package heartbeat

import (
	"testing"
	"time"
)

var utc = time.UTC

// at is a time on 2026-03-02 (a Monday) plus days, hours and minutes.
func at(day, h, m int) float64 {
	return float64(time.Date(2026, 3, 2+day, h, m, 0, 0, utc).Unix())
}

func span(start float64, mins float64, project string) Span {
	return Span{Start: start, Duration: mins * 60, Project: project, Language: "Go"}
}

func TestFocusIgnoresBlipsAndCountsSwitches(t *testing.T) {
	spans := []Span{
		span(at(0, 9, 0), 20, "api"),
		span(at(0, 9, 20), 1, "web"), // a glance: neither breaks focus nor switches
		span(at(0, 9, 21), 15, "api"),
		span(at(0, 9, 36), 10, "web"), // a real switch, too short for focus
		span(at(0, 9, 46), 5, "api"),
	}
	ss := Sessions(Segments(spans))
	if len(ss) != 1 {
		t.Fatalf("sessions: %d", len(ss))
	}
	f := ss[0].Focus()
	if len(f) != 1 || f[0].Project != "api" || f[0].Seconds() != 36*60 {
		t.Fatalf("focus: %+v", f)
	}
	if n := ss[0].Switches(); n != 2 {
		t.Fatalf("switches: %d", n)
	}
	// A gap (spans not touching) starts a new session.
	more := append(spans, span(at(0, 14, 0), 30, "api"))
	if n := len(Sessions(Segments(more))); n != 2 {
		t.Fatalf("sessions with a break: %d", n)
	}
}

func TestStreakFreezesAndWeekends(t *testing.T) {
	var spans []Span
	code := func(day int) { spans = append(spans, span(at(day, 10, 0), 30, "api")) }
	// Days 0-6 coded (earns a freeze), day 7 missed (covered), days 8-9 coded.
	for d := 0; d <= 6; d++ {
		code(d)
	}
	code(8)
	code(9)
	now := time.Date(2026, 3, 12, 8, 0, 0, 0, utc) // day 10, nothing yet today
	in := ComputeInsights(spans, Options{Now: now, Loc: utc})
	if in.Streak.Current != 9 || in.Streak.Freezes != 0 || len(in.Streak.Frozen) != 1 || in.Streak.Frozen[0] != "2026-03-09" {
		t.Fatalf("freeze: %+v", in.Streak)
	}
	if in.Streak.TodayDone {
		t.Fatal("today is not done yet")
	}
	// A second missed day with no freeze left ends it (day 10 missed, now day 11).
	in = ComputeInsights(spans, Options{Now: now.AddDate(0, 0, 1), Loc: utc})
	if in.Streak.Current != 0 || in.Streak.Longest != 9 {
		t.Fatalf("broken: %+v", in.Streak)
	}

	// With weekends off, a Mon-Fri week keeps going across the weekend.
	spans = nil
	for _, d := range []int{0, 1, 2, 3, 4, 7} { // Mon-Fri, then next Monday
		code(d)
	}
	in = ComputeInsights(spans, Options{Now: time.Date(2026, 3, 9, 20, 0, 0, 0, utc), Loc: utc, WeekendsOff: true})
	if in.Streak.Current != 6 || len(in.Streak.Frozen) != 0 {
		t.Fatalf("weekends off: %+v", in.Streak)
	}
	in = ComputeInsights(spans, Options{Now: time.Date(2026, 3, 9, 20, 0, 0, 0, utc), Loc: utc})
	if in.Streak.Current != 1 {
		t.Fatalf("weekends on: %+v", in.Streak)
	}
}

func TestGoalRecordsMilestonesRhythm(t *testing.T) {
	var spans []Span
	// Three weeks back of an hour a day, then a big day today at 22:00.
	for d := -21; d < 0; d++ {
		spans = append(spans, span(at(d, 10, 0), 60, "api"))
	}
	spans = append(spans, span(at(0, 21, 0), 150, "api"))
	now := time.Date(2026, 3, 2, 23, 59, 0, 0, utc) // Monday night
	in := ComputeInsights(spans, Options{Now: now, Loc: utc, WeeklyGoal: 10 * 3600})

	if in.Goal.Done != 150*60 || in.Goal.LastWk != 7*3600 || in.Goal.WeekOf != "2026-03-02" || in.Goal.Reached {
		t.Fatalf("goal: %+v", in.Goal)
	}
	if in.Goal.Expect <= 0 || in.Goal.Expect > 10*3600/7+60 {
		t.Fatalf("pace: %v", in.Goal.Expect)
	}
	rec := map[string]Record{}
	for _, r := range in.Records {
		rec[r.Key] = r
	}
	if r := rec["day"]; r.Value != 150*60 || r.Date != "2026-03-02" || !r.New {
		t.Fatalf("biggest day: %+v", r)
	}
	if r := rec["focus"]; r.Value != 150*60 || r.Note != "api" {
		t.Fatalf("longest focus: %+v", r)
	}
	if r := rec["streak"]; r.Value != 22 || r.New {
		t.Fatalf("streak record (first streak ever is not news): %+v", r)
	}
	if in.Focus.Today != 1 || in.Focus.Week != 7 || in.Focus.LastWeek != 7 {
		t.Fatalf("focus: %+v", in.Focus)
	}
	got := map[string]bool{}
	for _, m := range in.Milestones.Earned {
		got[m.Key] = true
	}
	for _, k := range []string{"hours-1", "hours-10", "streak-7", "focus-1", "focus-10", "project-10-api", "lang-10-Go"} {
		if !got[k] {
			t.Errorf("missing milestone %s in %+v", k, in.Milestones.Earned)
		}
	}
	if len(in.Milestones.Next) == 0 || in.Milestones.Next[0].Key != "hours-50" {
		t.Fatalf("next: %+v", in.Milestones.Next)
	}
	// Today's 150 minutes from 21:00 spread over three hours of the clock.
	if in.Rhythm.Hours[21] != 3600 || in.Rhythm.Hours[22] != 3600 || in.Rhythm.Peak != 10 || in.Rhythm.Label != "Daytime coder" {
		t.Fatalf("rhythm: %+v", in.Rhythm)
	}
	if len(in.Week) != 7 || in.Today.Date != "2026-03-02" || len(in.Today.Segments) != 1 {
		t.Fatalf("timeline: %+v", in.Today)
	}
	if seg := in.Today.Segments[0]; seg.Start != at(0, 21, 0) || seg.End != at(0, 23, 30) {
		t.Fatalf("today's segment: %+v", seg)
	}
	if in.Rhythm.Hours[23] != 1800 {
		t.Fatalf("rhythm 23h: %v", in.Rhythm.Hours[23])
	}
}

func TestTimelineClipsAtMidnight(t *testing.T) {
	spans := []Span{span(at(0, 23, 0), 120, "api")}
	in := ComputeInsights(spans, Options{Now: time.Date(2026, 3, 3, 12, 0, 0, 0, utc), Loc: utc})
	y, td := in.Week[5], in.Today
	if len(y.Segments) != 1 || y.Segments[0].End != at(1, 0, 0) || y.Seconds != 3600 {
		t.Fatalf("yesterday: %+v", y)
	}
	if len(td.Segments) != 1 || td.Segments[0].Start != at(1, 0, 0) || td.Seconds != 3600 {
		t.Fatalf("today: %+v", td)
	}
}

func TestInsightsEmpty(t *testing.T) {
	in := ComputeInsights(nil, Options{Now: time.Now(), Loc: utc})
	if in.Streak.Current != 0 || len(in.Week) != 7 || in.Records == nil || len(in.Milestones.Next) != 1 {
		t.Fatalf("empty: %+v", in)
	}
}

func TestStreakRecordIsNewOnlyWhenOvertaking(t *testing.T) {
	var spans []Span
	code := func(day int) { spans = append(spans, span(at(day, 10, 0), 30, "api")) }
	// One early day (so there is two weeks of history), a 5-day streak, two
	// misses to break it, then 6 days and counting.
	code(-10)
	for d := 0; d < 5; d++ {
		code(d)
	}
	for d := 7; d < 13; d++ {
		code(d)
	}
	rec := func(now time.Time) Record {
		for _, r := range ComputeInsights(spans, Options{Now: now, Loc: utc}).Records {
			if r.Key == "streak" {
				return r
			}
		}
		return Record{}
	}
	if r := rec(time.Date(2026, 3, 14, 20, 0, 0, 0, utc)); !r.New || r.Value != 6 {
		t.Fatalf("overtaking 5 with 6: %+v", r)
	}
	for d := 13; d < 30; d++ {
		code(d)
	}
	if r := rec(time.Date(2026, 3, 31, 20, 0, 0, 0, utc)); r.New || r.Value != 23 {
		t.Fatalf("long past the old best: %+v", r)
	}
}

func TestFileTree(t *testing.T) {
	files := map[string]float64{
		"src/app/main.go": 100, "src/app/util.go": 50, "web\\index.ts": 30, "README.md": 5,
		"src/app/a.go": 1, "src/app/b.go": 1, "src/app/c.go": 1,
	}
	root := FileTree(files, 3)
	if root.Seconds != 188 || len(root.Children) != 3 {
		t.Fatalf("root: %+v", root)
	}
	src := root.Children[0]
	if src.Name != "src/app" || src.Path != "src/app" || src.Seconds != 153 {
		t.Fatalf("collapsed chain: %+v", src)
	}
	if len(src.Children) != 3 || src.Children[2].Name != "other" || src.Children[2].Rest != 3 || src.Children[2].Seconds != 3 {
		t.Fatalf("folded small files: %+v", src.Children)
	}
	if root.Children[1].Name != "web" || root.Children[1].Children[0].Name != "index.ts" {
		t.Fatalf("backslash path: %+v", root.Children[1])
	}
}

func TestHoursLabel(t *testing.T) {
	for h, want := range map[float64]string{1: "1 hour", 50: "50 hours", 2500: "2,500 hours", 10000: "10,000 hours"} {
		if got := hoursLabel(h); got != want {
			t.Errorf("hoursLabel(%v) = %q, want %q", h, got, want)
		}
	}
}

func TestProjectGoals(t *testing.T) {
	// Wednesday 12:00; the week began Monday.
	now := at(2, 12, 0)
	spans := []Span{
		span(at(0, 9, 0), 120, "api"),
		span(at(1, 9, 0), 60, "web"),
		span(at(-3, 9, 0), 90, "api"),   // last week, before this point in the week
		span(at(-1, 23, 30), 60, "api"), // Sunday night into Monday: 30 min each side
	}
	in := ComputeInsights(spans, Options{Now: time.Unix(int64(now), 0).UTC(), Loc: utc, ProjectGoals: map[string]float64{"api": 3 * 3600, "web": 3600}})
	if len(in.Projects) != 2 {
		t.Fatalf("project goals: %+v", in.Projects)
	}
	api, web := in.Projects[0], in.Projects[1]
	if api.Project != "api" || api.Done != 150*60 || api.LastWeek != 120*60 || api.Reached {
		t.Fatalf("api: %+v", api)
	}
	if web.Done != 3600 || !web.Reached {
		t.Fatalf("web: %+v", web)
	}
}
