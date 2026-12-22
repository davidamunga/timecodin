package heartbeat

import (
	"fmt"
	"sort"
	"time"
)

// The gamified metrics. Every rule rewards steady, focused work rather than
// hours with the editor open, and every one is computed from spans, so it
// follows the same timeout rule as the totals.
const (
	// FocusMinSeconds is how long an unbroken run on one project must last to
	// count as a focus session.
	FocusMinSeconds = 25 * 60
	// blipSeconds is a glance at another project too short to break focus or
	// to count as a context switch.
	blipSeconds = 2 * 60
	// CodedDaySeconds is the least time that makes a day count for a streak.
	CodedDaySeconds = 5 * 60
	// A freeze is earned for each week of streak, and at most this many are banked.
	maxFreezes   = 2
	freezeEvery  = 7
	calmMinSecs  = 30 * 60 // a day needs this much coding to be called calm
	calmPerHour  = 1.0     // fewer switches an hour than this is calm
	rhythmWindow = 30      // days of history behind the rhythm clock
)

// Segment is an unbroken stretch on one project.
type Segment struct {
	Start   float64 `json:"start"`
	End     float64 `json:"end"`
	Project string  `json:"project"`
	Manual  bool    `json:"manual,omitempty"` // from a manual time entry
}

func (s Segment) Seconds() float64 { return s.End - s.Start }

// Segments merges contiguous spans on the same project.
func Segments(spans []Span) []Segment {
	sorted := append([]Span(nil), spans...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Start < sorted[j].Start })
	var out []Segment
	for _, sp := range sorted {
		end := sp.Start + sp.Duration
		p := sp.Project
		if p == "" {
			p = "Other"
		}
		manual := sp.Category == CategoryManual
		if n := len(out); n > 0 && out[n-1].Project == p && out[n-1].Manual == manual && sp.Start <= out[n-1].End+1e-6 {
			out[n-1].End = max(out[n-1].End, end)
			continue
		}
		out = append(out, Segment{Start: sp.Start, End: end, Project: p, Manual: manual})
	}
	return out
}

// Session is a stretch of coding with no break longer than the timeout.
type Session struct {
	Start, End float64
	Segments   []Segment
}

func (s Session) Seconds() float64 {
	var t float64
	for _, g := range s.Segments {
		t += g.Seconds()
	}
	return t
}

// Sessions groups contiguous segments, whatever their project.
func Sessions(segs []Segment) []Session {
	var out []Session
	for _, g := range segs {
		if n := len(out); n > 0 && g.Start <= out[n-1].End+1e-6 {
			out[n-1].Segments = append(out[n-1].Segments, g)
			out[n-1].End = max(out[n-1].End, g.End)
			continue
		}
		out = append(out, Session{Start: g.Start, End: g.End, Segments: []Segment{g}})
	}
	return out
}

// Focus is an unbroken run on one project of at least FocusMinSeconds.
type Focus struct {
	Start   float64 `json:"start"`
	End     float64 `json:"end"`
	Project string  `json:"project"`
}

func (f Focus) Seconds() float64 { return f.End - f.Start }

// Focus finds the session's focus runs. A short glance at another project in
// the middle of a run does not break it.
func (s Session) Focus() []Focus {
	segs := s.Segments
	var out []Focus
	for i := 0; i < len(segs); {
		if segs[i].Manual { // typed-in time is counted, but never as focus
			i++
			continue
		}
		p, start, end := segs[i].Project, segs[i].Start, segs[i].End
		j := i + 1
		for j < len(segs) {
			if segs[j].Manual {
				break
			}
			if segs[j].Project == p {
				end = segs[j].End
				j++
				continue
			}
			if segs[j].Seconds() < blipSeconds && j+1 < len(segs) && segs[j+1].Project == p {
				j++
				continue
			}
			break
		}
		if end-start >= FocusMinSeconds {
			out = append(out, Focus{Start: start, End: end, Project: p})
		}
		i = j
	}
	return out
}

// Switches counts project changes, ignoring glances too short to matter.
func (s Session) Switches() int {
	n, last := 0, ""
	for _, g := range s.Segments {
		if g.Seconds() < blipSeconds {
			continue
		}
		if last != "" && g.Project != last {
			n++
		}
		last = g.Project
	}
	return n
}

// Options are the user's choices that shape the metrics.
type Options struct {
	Now         time.Time
	Loc         *time.Location
	WeekendsOff bool    // weekends neither count for nor break a streak
	WeeklyGoal  float64 // seconds; 0 when no goal is set
	// ProjectGoals are weekly targets per project, in seconds.
	ProjectGoals map[string]float64
}

// ProjectGoal is this week's progress on one project's weekly target.
type ProjectGoal struct {
	Project  string  `json:"project"`
	Target   float64 `json:"target"`
	Done     float64 `json:"done"`
	LastWeek float64 `json:"last_week"`
	Reached  bool    `json:"reached"`
}

type DayTimeline struct {
	Date            string    `json:"date"`
	Seconds         float64   `json:"seconds"`
	Segments        []Segment `json:"segments"`
	Focus           int       `json:"focus"`
	Switches        int       `json:"switches"`
	SwitchesPerHour float64   `json:"switches_per_hour"`
	Calm            bool      `json:"calm"`
}

type GoalDay struct {
	Date    string  `json:"date"`
	Seconds float64 `json:"seconds"`
}

type Goal struct {
	Target  float64   `json:"target"` // seconds a week; 0 = none set
	Done    float64   `json:"done"`
	Expect  float64   `json:"expect"` // where an even pace would be by now
	Days    []GoalDay `json:"days"`   // Monday to Sunday
	WeekOf  string    `json:"week_of"`
	LastWk  float64   `json:"last_week"`
	Reached bool      `json:"reached"`
}

type Streak struct {
	Current     int      `json:"current"`
	Longest     int      `json:"longest"`
	Freezes     int      `json:"freezes"`        // banked, ready to cover a missed day
	Frozen      []string `json:"frozen"`         // days a freeze covered in the current streak
	TodayDone   bool     `json:"today_done"`     // today already counts
	NextFreeze  int      `json:"next_freeze_in"` // coded days until another is earned
	Threshold   float64  `json:"threshold"`
	WeekendsOff bool     `json:"weekends_off"`
}

type FocusStats struct {
	Today    int     `json:"today"`
	Week     int     `json:"week"` // last 7 days
	LastWeek int     `json:"last_week"`
	Longest  float64 `json:"longest"` // seconds, all time
	MinSecs  float64 `json:"min_seconds"`
}

type Record struct {
	Key   string  `json:"key"`
	Label string  `json:"label"`
	Value float64 `json:"value"`
	Unit  string  `json:"unit"` // seconds, days or count
	Date  string  `json:"date"`
	Note  string  `json:"note,omitempty"`
	New   bool    `json:"new"` // set within the last 7 days
}

type Rhythm struct {
	Hours [24]float64 `json:"hours"` // seconds per hour of day
	Peak  int         `json:"peak"`
	Label string      `json:"label"`
	Days  int         `json:"days"`
}

type Calm struct {
	Week     int `json:"week"` // calm days in the last 7
	LastWeek int `json:"last_week"`
}

type Milestone struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Date  string `json:"date"`
}

type Progress struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Value  float64 `json:"value"`
	Target float64 `json:"target"`
	Unit   string  `json:"unit"`
}

type Milestones struct {
	Earned []Milestone `json:"earned"` // newest first
	Next   []Progress  `json:"next"`
}

type Insights struct {
	Today      DayTimeline   `json:"today"`
	Week       []DayTimeline `json:"week"` // the last 7 days, today last
	Goal       Goal          `json:"goal"`
	Streak     Streak        `json:"streak"`
	Focus      FocusStats    `json:"focus"`
	Records    []Record      `json:"records"`
	Rhythm     Rhythm        `json:"rhythm"`
	Calm       Calm          `json:"calm"`
	Milestones Milestones    `json:"milestones"`
	Projects   []ProjectGoal `json:"project_goals"`

	Level        Level         `json:"level"`
	Achievements []Achievement `json:"achievements"`
}

const dayFmt = "2006-01-02"

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// monday is the start of t's week.
func monday(t time.Time) time.Time {
	d := midnight(t)
	return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
}

func weekend(t time.Time) bool { return t.Weekday() == time.Saturday || t.Weekday() == time.Sunday }

// dayStat is what one local day adds up to.
type dayStat struct {
	seconds  float64
	focus    int
	switches int
	sessSecs float64
	longest  float64 // longest session that started this day
	bestFoc  float64
	focProj  string
	sessProj string
	projects map[string]float64
	langs    map[string]float64
}

// ComputeInsights works out every gamified metric from a user's spans. Pass
// all of their history: streaks, records and milestones look back to the start.
func ComputeInsights(spans []Span, opt Options) Insights {
	loc := opt.Loc
	now := opt.Now.In(loc)
	today := midnight(now)
	todayKey := today.Format(dayFmt)

	stats := map[string]*dayStat{}
	stat := func(key string) *dayStat {
		d := stats[key]
		if d == nil {
			d = &dayStat{projects: map[string]float64{}, langs: map[string]float64{}}
			stats[key] = d
		}
		return d
	}
	for key, day := range SplitByDay(spans, loc) {
		d := stat(key)
		for _, sp := range day {
			d.seconds += sp.Duration
			d.projects[orOther(sp.Project)] += sp.Duration
			d.langs[orOther(sp.Language)] += sp.Duration
		}
	}

	segs := Segments(spans)
	sessions := Sessions(segs)
	var longestFocus Focus
	for _, s := range sessions {
		d := stat(unixFloat(s.Start, loc).Format(dayFmt))
		secs := s.Seconds()
		d.switches += s.Switches()
		d.sessSecs += secs
		if secs > d.longest {
			d.longest, d.sessProj = secs, topProject(s)
		}
		for _, f := range s.Focus() {
			d.focus++
			if f.Seconds() > d.bestFoc {
				d.bestFoc, d.focProj = f.Seconds(), f.Project
			}
			if f.Seconds() > longestFocus.Seconds() {
				longestFocus = f
			}
		}
	}

	var in Insights
	in.Streak.Threshold = CodedDaySeconds
	in.Streak.WeekendsOff = opt.WeekendsOff
	in.Streak.Frozen = []string{}
	in.Focus.MinSecs = FocusMinSeconds
	in.Records = []Record{}
	in.Level = levelFor(0)
	in.Achievements = newAchievements()
	in.Milestones = Milestones{Earned: []Milestone{}, Next: []Progress{}}

	// The last 7 days, with their timelines.
	for i := 6; i >= 0; i-- {
		day := today.AddDate(0, 0, -i)
		in.Week = append(in.Week, timeline(day, segs, stats[day.Format(dayFmt)], now))
	}
	in.Today = in.Week[6]
	for _, d := range in.Week {
		in.Focus.Week += d.Focus
		if d.Calm {
			in.Calm.Week++
		}
	}
	in.Focus.Today = in.Today.Focus
	in.Focus.Longest = longestFocus.Seconds()
	for i := 7; i < 14; i++ {
		if d := stats[today.AddDate(0, 0, -i).Format(dayFmt)]; d != nil {
			in.Focus.LastWeek += d.focus
			if calm(d) {
				in.Calm.LastWeek++
			}
		}
	}

	// The weekly goal.
	wk := monday(today)
	in.Goal = Goal{Target: opt.WeeklyGoal, WeekOf: wk.Format(dayFmt), Days: []GoalDay{}}
	for i := range 7 {
		day := wk.AddDate(0, 0, i)
		g := GoalDay{Date: day.Format(dayFmt)}
		if d := stats[g.Date]; d != nil && !day.After(today) {
			g.Seconds = d.seconds
			in.Goal.Done += d.seconds
		}
		in.Goal.Days = append(in.Goal.Days, g)
		if d := stats[wk.AddDate(0, 0, i-7).Format(dayFmt)]; d != nil {
			in.Goal.LastWk += d.seconds
		}
	}
	in.Goal.Expect = opt.WeeklyGoal * min(1, now.Sub(wk).Hours()/(7*24))
	in.Goal.Reached = opt.WeeklyGoal > 0 && in.Goal.Done >= opt.WeeklyGoal
	in.Projects = projectGoals(spans, opt.ProjectGoals, wk, now)

	in.Rhythm = rhythm(spans, now, loc)

	if len(spans) == 0 {
		in.Milestones.Next = append(in.Milestones.Next, Progress{Key: "hours-1", Label: "First hour", Target: 3600, Unit: "seconds"})
		return in
	}

	// Walk every day from the first one: streaks, records, milestones.
	first := midnight(unixFloat(spans[0].Start, loc))
	for _, sp := range spans {
		if t := midnight(unixFloat(sp.Start, loc)); t.Before(first) {
			first = t
		}
	}
	history := int(today.Sub(first).Hours()/24) + 1

	var (
		streak, bank, sinceFreeze int
		frozen                    []string
		longestStreak             int
		longestStreakEnd          string
		priorBest                 int // longest streak that has already ended
		daysCoded, langs, projs   int
		points                    float64
		cumTotal                  float64
		cumFocus                  int
		cumProj                   = map[string]float64{}
		cumLang                   = map[string]float64{}
		earned                    []Milestone
		bestDay, bestSess         Record
		mostFocus                 Record
		week                      float64
		bestWeek                  Record
	)
	bestDay = Record{Key: "day", Label: "Biggest day", Unit: "seconds"}
	bestSess = Record{Key: "session", Label: "Longest session", Unit: "seconds"}
	mostFocus = Record{Key: "focus-day", Label: "Most focus sessions in a day", Unit: "count"}
	bestWeek = Record{Key: "week", Label: "Best week", Unit: "seconds"}
	hit := func(key, label, date string) { earned = append(earned, Milestone{key, label, date}) }

	for day := first; !day.After(today); day = day.AddDate(0, 0, 1) {
		key := day.Format(dayFmt)
		d := stats[key]
		secs := 0.0
		if d != nil {
			secs = d.seconds
		}

		// Streak.
		switch {
		case secs >= CodedDaySeconds:
			streak++
			daysCoded++
			sinceFreeze++
			if sinceFreeze >= freezeEvery {
				sinceFreeze = 0
				bank = min(maxFreezes, bank+1)
			}
		case key == todayKey:
			// Today is not over: it can still count.
		case opt.WeekendsOff && weekend(day):
			// A weekend off neither counts nor breaks.
		case bank > 0 && streak > 0:
			bank--
			frozen = append(frozen, key)
		default:
			priorBest = max(priorBest, streak)
			streak, sinceFreeze, frozen = 0, 0, nil
		}
		if streak > longestStreak {
			longestStreak, longestStreakEnd = streak, key
		}
		in.Achievements[achStreak].reach(float64(longestStreak), key)
		in.Achievements[achDays].reach(float64(daysCoded), key)
		for _, n := range []int{7, 30, 100, 365} {
			if streak == n && (secs >= CodedDaySeconds) {
				hit("streak-"+itoa(n), itoa(n)+"-day streak", key)
			}
		}

		if d == nil {
			if day.Weekday() == time.Sunday {
				week = 0
			}
			continue
		}

		// Records.
		if secs > bestDay.Value {
			bestDay.Value, bestDay.Date = secs, key
		}
		if d.longest > bestSess.Value {
			bestSess.Value, bestSess.Date, bestSess.Note = d.longest, key, d.sessProj
		}
		if float64(d.focus) > mostFocus.Value {
			mostFocus.Value, mostFocus.Date = float64(d.focus), key
		}
		week += secs
		if week > bestWeek.Value {
			bestWeek.Value, bestWeek.Date = week, monday(day).Format(dayFmt)
		}
		if day.Weekday() == time.Sunday {
			week = 0
		}

		// Milestones.
		before := cumTotal
		cumTotal += secs
		for _, h := range totalHours {
			if before < h*3600 && cumTotal >= h*3600 {
				hit("hours-"+ftoa(h), hoursLabel(h)+" coded", key)
			}
		}
		for p, s := range d.projects {
			if p == "Other" {
				continue
			}
			b := cumProj[p]
			cumProj[p] += s
			if b < 10*3600 && cumProj[p] >= 10*3600 {
				projs++
			}
			for _, h := range projectHours {
				if b < h*3600 && cumProj[p] >= h*3600 {
					hit("project-"+ftoa(h)+"-"+p, hoursLabel(h)+" on "+p, key)
				}
			}
		}
		for l, s := range d.langs {
			if l == "Other" {
				continue
			}
			b := cumLang[l]
			cumLang[l] += s
			if b < 3600 && cumLang[l] >= 3600 {
				langs++
			}
			for _, h := range languageHours {
				if b < h*3600 && cumLang[l] >= h*3600 {
					hit("lang-"+ftoa(h)+"-"+l, hoursLabel(h)+" of "+l, key)
				}
			}
		}
		bf := cumFocus
		cumFocus += d.focus
		points += dayPoints(secs, d.focus)
		in.Achievements[achHours].reach(cumTotal, key)
		in.Achievements[achFocus].reach(float64(cumFocus), key)
		in.Achievements[achLanguages].reach(float64(langs), key)
		in.Achievements[achProjects].reach(float64(projs), key)
		for _, n := range focusCounts {
			if bf < n && cumFocus >= n {
				label := itoa(n) + " focus sessions"
				if n == 1 {
					label = "First focus session"
				}
				hit("focus-"+itoa(n), label, key)
			}
		}
	}

	in.Level = levelFor(points)
	in.Streak.Current = streak
	in.Streak.Longest = longestStreak
	in.Streak.Freezes = bank
	if frozen != nil {
		in.Streak.Frozen = frozen
	}
	in.Streak.TodayDone = stats[todayKey] != nil && stats[todayKey].seconds >= CodedDaySeconds
	in.Streak.NextFreeze = freezeEvery - sinceFreeze
	if bank >= maxFreezes {
		in.Streak.NextFreeze = 0
	}

	longestRec := Record{Key: "streak", Label: "Longest streak", Value: float64(longestStreak), Unit: "days", Date: longestStreakEnd}
	focusRec := Record{Key: "focus", Label: "Longest focus session", Value: longestFocus.Seconds(), Unit: "seconds", Note: longestFocus.Project}
	if longestFocus.End > 0 {
		focusRec.Date = unixFloat(longestFocus.Start, loc).Format(dayFmt)
	}
	recent := today.AddDate(0, 0, -6).Format(dayFmt)
	for _, r := range []Record{bestDay, bestWeek, bestSess, focusRec, longestRec, mostFocus} {
		if r.Value <= 0 {
			continue
		}
		// Only a record that beat an earlier history is news.
		r.New = history >= 14 && r.Date >= recent
		if r.Key == "streak" {
			// An ongoing streak ends "today" every day; it is news only in the
			// week it overtakes the best one before it.
			r.New = history >= 14 && priorBest > 0 && streak == longestStreak && streak-priorBest <= 7
		}
		in.Records = append(in.Records, r)
	}

	sort.SliceStable(earned, func(i, j int) bool { return earned[i].Date > earned[j].Date })
	if earned != nil {
		in.Milestones.Earned = earned
	}
	in.Milestones.Next = nextMilestones(cumTotal, cumProj, streak, cumFocus)
	return in
}

var (
	totalHours    = []float64{1, 10, 50, 100, 250, 500, 1000, 2500, 5000, 10000}
	projectHours  = []float64{10, 50, 100, 250, 500, 1000}
	languageHours = []float64{10, 100, 500, 1000}
	focusCounts   = []int{1, 10, 50, 100, 250, 500, 1000}
	streakDays    = []int{7, 30, 100, 365}
)

func nextMilestones(total float64, proj map[string]float64, streak, focus int) []Progress {
	var out []Progress
	for _, h := range totalHours {
		if total < h*3600 {
			out = append(out, Progress{"hours-" + ftoa(h), hoursLabel(h) + " coded", total, h * 3600, "seconds"})
			break
		}
	}
	top, topSecs := "", 0.0
	for p, s := range proj {
		if s > topSecs || (s == topSecs && p < top) {
			top, topSecs = p, s
		}
	}
	if top != "" {
		for _, h := range projectHours {
			if topSecs < h*3600 {
				out = append(out, Progress{"project-" + ftoa(h) + "-" + top, hoursLabel(h) + " on " + top, topSecs, h * 3600, "seconds"})
				break
			}
		}
	}
	for _, n := range streakDays {
		if streak < n {
			out = append(out, Progress{"streak-" + itoa(n), itoa(n) + "-day streak", float64(streak), float64(n), "days"})
			break
		}
	}
	for _, n := range focusCounts {
		if focus < n {
			label := itoa(n) + " focus sessions"
			if n == 1 {
				label = "First focus session"
			}
			out = append(out, Progress{"focus-" + itoa(n), label, float64(focus), float64(n), "count"})
			break
		}
	}
	return out
}

func timeline(day time.Time, segs []Segment, d *dayStat, now time.Time) DayTimeline {
	t := DayTimeline{Date: day.Format(dayFmt), Segments: []Segment{}}
	lo := float64(day.Unix())
	hi := float64(day.AddDate(0, 0, 1).Unix())
	for _, g := range segs {
		if g.End <= lo || g.Start >= hi {
			continue
		}
		g.Start, g.End = max(g.Start, lo), min(g.End, hi)
		t.Segments = append(t.Segments, g)
	}
	if d != nil {
		t.Seconds, t.Focus, t.Switches = d.seconds, d.focus, d.switches
		if d.sessSecs > 0 {
			t.SwitchesPerHour = float64(d.switches) / (d.sessSecs / 3600)
		}
		t.Calm = calm(d)
	}
	return t
}

func calm(d *dayStat) bool {
	return d.sessSecs >= calmMinSecs && float64(d.switches)/(d.sessSecs/3600) < calmPerHour
}

// rhythm spreads the last 30 days of spans over the hours of the day.
func rhythm(spans []Span, now time.Time, loc *time.Location) Rhythm {
	r := Rhythm{Days: rhythmWindow}
	from := float64(midnight(now).AddDate(0, 0, -(rhythmWindow - 1)).Unix())
	for _, sp := range spans {
		start, end := max(sp.Start, from), sp.Start+sp.Duration
		for start < end {
			t := unixFloat(start, loc)
			next := float64(time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, loc).Unix())
			cut := min(end, next)
			r.Hours[t.Hour()] += cut - start
			start = cut
		}
	}
	for h, v := range r.Hours {
		if v > r.Hours[r.Peak] {
			r.Peak = h
		}
	}
	switch p := r.Peak; {
	case r.Hours[p] == 0:
		r.Label = ""
	case p >= 5 && p < 10:
		r.Label = "Early bird"
	case p >= 10 && p < 17:
		r.Label = "Daytime coder"
	case p >= 17 && p < 22:
		r.Label = "Evening coder"
	default:
		r.Label = "Night owl"
	}
	return r
}

func topProject(s Session) string {
	m := map[string]float64{}
	for _, g := range s.Segments {
		m[g.Project] += g.Seconds()
	}
	best, bestSecs := "", -1.0
	for p, v := range m {
		if v > bestSecs || (v == bestSecs && p < best) {
			best, bestSecs = p, v
		}
	}
	return best
}

func orOther(s string) string {
	if s == "" {
		return "Other"
	}
	return s
}

func hoursLabel(h float64) string {
	if h == 1 {
		return "1 hour"
	}
	n := int(h)
	if n >= 1000 {
		return fmt.Sprintf("%d,%03d hours", n/1000, n%1000)
	}
	return itoa(n) + " hours"
}

func ftoa(f float64) string { return itoa(int(f)) }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// projectGoals measures each goal over this week (Monday to now) and the
// same stretch of last week, clipping spans at the week edges.
func projectGoals(spans []Span, goals map[string]float64, wk, now time.Time) []ProjectGoal {
	out := []ProjectGoal{}
	if len(goals) == 0 {
		return out
	}
	lo, hi := float64(wk.Unix()), float64(now.Unix())
	prev := float64(wk.AddDate(0, 0, -7).Unix())
	done, last := map[string]float64{}, map[string]float64{}
	for _, sp := range spans {
		if _, ok := goals[sp.Project]; !ok {
			continue
		}
		end := sp.Start + sp.Duration
		done[sp.Project] += max(0, min(end, hi)-max(sp.Start, lo))
		last[sp.Project] += max(0, min(end, lo)-max(sp.Start, prev))
	}
	for p, target := range goals {
		out = append(out, ProjectGoal{Project: p, Target: target, Done: done[p], LastWeek: last[p], Reached: done[p] >= target})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Project < out[j].Project })
	return out
}
