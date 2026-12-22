package heartbeat

import "math"

// Levels and achievements reward showing up, not long hours: a day counts
// for at most eight, and every day coded and focus session adds to it. None
// of them names a project, so they can be shown to others.

const (
	pointsPerHour  = 10
	pointsPerDay   = 10
	pointsPerFocus = 5
	hoursPerDay    = 8 // the most hours of one day that earn points
	focusPerDay    = 4 // the most focus sessions of one day that do
)

// Level is where someone stands: how many points they have, and how many
// this level started at and the next one starts at.
type Level struct {
	Level  int `json:"level"`
	Points int `json:"points"`
	From   int `json:"from"`
	Next   int `json:"next"`
}

// levelStart is how many points level n starts at. Each level takes 100
// more than the one before: 100, 300, 600, 1000, ...
func levelStart(n int) int { return 50 * n * (n - 1) }

func levelFor(points float64) Level {
	p := int(points + 1e-6)
	n := max(1, int((1+math.Sqrt(1+float64(p)/12.5))/2))
	for levelStart(n+1) <= p {
		n++
	}
	for n > 1 && levelStart(n) > p {
		n--
	}
	return Level{Level: n, Points: p, From: levelStart(n), Next: levelStart(n + 1)}
}

func dayPoints(seconds float64, focus int) float64 {
	pts := min(seconds/3600, hoursPerDay)*pointsPerHour + float64(min(focus, focusPerDay)*pointsPerFocus)
	if seconds >= CodedDaySeconds {
		pts += pointsPerDay
	}
	return pts
}

// Achievement is one thing to get better at, in steps.
type Achievement struct {
	Key   string            `json:"key"`
	Label string            `json:"label"`
	About string            `json:"about"`
	Unit  string            `json:"unit"` // seconds, days or count
	Value float64           `json:"value"`
	Steps []AchievementStep `json:"steps"`
}

// AchievementStep is reached on Date, or not yet when Date is empty.
type AchievementStep struct {
	Target float64 `json:"target"`
	Date   string  `json:"date,omitempty"`
}

// achievements in the order they are shown. The value of each only grows.
const (
	achHours = iota
	achStreak
	achDays
	achFocus
	achLanguages
	achProjects
	achCount
)

func newAchievements() []Achievement {
	list := make([]Achievement, achCount)
	set := func(i int, key, label, about, unit string, scale float64, targets ...float64) {
		a := Achievement{Key: key, Label: label, About: about, Unit: unit}
		for _, t := range targets {
			a.Steps = append(a.Steps, AchievementStep{Target: t * scale})
		}
		list[i] = a
	}
	set(achHours, "hours", "Time coded", "All the time tracked so far", "seconds", 3600, 1, 10, 50, 100, 250, 500, 1000, 2500, 5000)
	set(achStreak, "streak", "Longest streak", "Days in a row, allowing for freezes and weekends off", "days", 1, 3, 7, 14, 30, 60, 100, 365)
	set(achDays, "days", "Days coded", "Days with at least "+itoa(int(CodedDaySeconds/60))+" minutes", "days", 1, 1, 10, 50, 100, 250, 500, 1000)
	set(achFocus, "focus", "Focus sessions", "Long stretches on one project", "count", 1, 1, 10, 50, 100, 250, 500, 1000)
	set(achLanguages, "languages", "Languages", "Languages you spent an hour or more in", "count", 1, 1, 3, 5, 10, 15)
	set(achProjects, "projects", "Projects", "Projects you spent ten hours or more on", "count", 1, 1, 3, 5, 10, 25)
	return list
}

// reach raises an achievement to value on a day, dating the steps it passes.
func (a *Achievement) reach(value float64, date string) {
	if value <= a.Value {
		return
	}
	a.Value = value
	for i := range a.Steps {
		if a.Steps[i].Date == "" && value >= a.Steps[i].Target {
			a.Steps[i].Date = date
		}
	}
}
