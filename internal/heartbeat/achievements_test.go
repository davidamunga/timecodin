package heartbeat

import (
	"testing"
	"time"
)

func TestLevels(t *testing.T) {
	for _, c := range []struct{ points, level, from, next int }{
		{0, 1, 0, 100}, {99, 1, 0, 100}, {100, 2, 100, 300}, {299, 2, 100, 300}, {300, 3, 300, 600}, {4500, 10, 4500, 5500}, {4499, 9, 3600, 4500},
	} {
		if l := levelFor(float64(c.points)); l != (Level{c.level, c.points, c.from, c.next}) {
			t.Errorf("%d points: %+v", c.points, l)
		}
	}
	// A very long day earns no more than an eight-hour one.
	if a, b := dayPoints(8*3600, 4), dayPoints(16*3600, 9); a != b {
		t.Errorf("long day: %v, want %v", b, a)
	}
}

func TestAchievements(t *testing.T) {
	now := time.Date(2026, 3, 20, 18, 0, 0, 0, time.UTC)
	var spans []Span
	for d := 9; d >= 0; d-- { // ten days in a row, two hours each
		at := time.Date(2026, 3, 20-d, 9, 0, 0, 0, time.UTC).Unix()
		lang := "Go"
		if d%2 == 0 {
			lang = "SQL"
		}
		spans = append(spans, Span{Start: float64(at), Duration: 7200, Project: "secret", Language: lang})
	}
	in := ComputeInsights(spans, Options{Now: now, Loc: time.UTC})
	got := map[string]Achievement{}
	for _, a := range in.Achievements {
		got[a.Key] = a
	}
	date := func(key string, step int) string { return got[key].Steps[step].Date }
	if got["hours"].Value != 20*3600 || date("hours", 0) != "2026-03-11" || date("hours", 1) != "2026-03-15" || date("hours", 2) != "" {
		t.Errorf("hours: %+v", got["hours"])
	}
	if got["streak"].Value != 10 || date("streak", 0) != "2026-03-13" || date("streak", 1) != "2026-03-17" || date("streak", 2) != "" {
		t.Errorf("streak: %+v", got["streak"])
	}
	if got["days"].Value != 10 || date("days", 1) != "2026-03-20" {
		t.Errorf("days: %+v", got["days"])
	}
	if got["languages"].Value != 2 || got["projects"].Value != 1 || date("projects", 0) != "2026-03-15" {
		t.Errorf("languages %+v, projects %+v", got["languages"], got["projects"])
	}
	if in.Level.Points < 300 || in.Level.Level < 3 {
		t.Errorf("level: %+v", in.Level)
	}
	// Someone new has every step ahead of them.
	in = ComputeInsights(nil, Options{Now: now, Loc: time.UTC})
	if in.Level.Level != 1 || len(in.Achievements) != achCount || in.Achievements[0].Steps[0].Date != "" {
		t.Errorf("new person: %+v", in.Level)
	}
}
