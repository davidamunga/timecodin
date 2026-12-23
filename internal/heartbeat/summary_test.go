package heartbeat

import (
	"testing"
	"time"
)

func TestSplitByDayCrossesMidnight(t *testing.T) {
	loc := time.FixedZone("EAT", 3*3600)
	// 23:50 -> 00:10 local = 20 minutes, 10 on each side of midnight.
	start := time.Date(2026, 12, 12, 23, 50, 0, 0, loc)
	spans := []Span{{Start: float64(start.Unix()), Duration: 20 * 60, Project: "p"}}
	got := SplitByDay(spans, loc)
	if len(got) != 2 {
		t.Fatalf("days: %v", got)
	}
	if d := got["2026-12-12"][0].Duration; d != 600 {
		t.Fatalf("first day %v", d)
	}
	if d := got["2026-12-13"][0].Duration; d != 600 {
		t.Fatalf("second day %v", d)
	}
}

func TestSummarizeBreakdownsAndOther(t *testing.T) {
	s := Summarize("2026-12-13", []Span{
		{Duration: 300, Project: "a", Language: "Go", Editor: "vscode"},
		{Duration: 100, Project: "b", Language: "Go"},
		{Duration: 100, Project: "a", Language: "TypeScript", Editor: "vscode"},
	})
	if s.TotalSeconds != 500 || s.Projects[0].Name != "a" || s.Projects[0].TotalSeconds != 400 {
		t.Fatalf("projects: %+v", s.Projects)
	}
	if s.Languages[0].Name != "Go" || s.Languages[0].Percent != 80 {
		t.Fatalf("languages: %+v", s.Languages)
	}
	if s.Editors[1].Name != "Other" {
		t.Fatalf("empty editor should group as Other: %+v", s.Editors)
	}
}

func TestSummariesIncludesEmptyDays(t *testing.T) {
	loc := time.UTC
	day := time.Date(2026, 12, 10, 0, 0, 0, 0, loc)
	got := Summaries(nil, day, day.AddDate(0, 0, 2), loc)
	if len(got) != 3 || got[0].Date != "2026-12-10" || got[2].Date != "2026-12-12" {
		t.Fatalf("%+v", got)
	}
}

func TestCountLines(t *testing.T) {
	day := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	n := func(v int) *int { return &v }
	at := func(h int) float64 { return float64(day.Add(time.Duration(h) * time.Hour).Unix()) }
	hbs := []Heartbeat{
		{Time: at(9), Project: "a", AILineChange: n(10), HumanLineChg: n(5)},
		{Time: at(10), Project: "b", HumanLineChg: n(7)},
		{Time: at(11), Project: "a"},                       // no counts reported
		{Time: at(12), Project: "a", AILineChange: n(-3)},  // negative ignored
		{Time: at(30), Project: "a", AILineChange: n(4)},   // next day
		{Time: at(-5), Project: "a", AILineChange: n(100)}, // before range
	}
	got := CountLines(hbs, day, day.AddDate(0, 0, 1), time.UTC)
	if got.AI != 14 || got.Human != 12 {
		t.Fatalf("totals: %+v", got)
	}
	if len(got.Days) != 2 || got.Days[0].AI != 10 || got.Days[1].AI != 4 {
		t.Fatalf("days: %+v", got.Days)
	}
	if got.Projects[0].Name != "a" || got.Projects[0].AI != 14 || got.Projects[1].Human != 7 {
		t.Fatalf("projects: %+v", got.Projects)
	}
}

func TestMachinesSayTheirSystem(t *testing.T) {
	s := Summarize("2026-01-02", []Span{
		{Duration: 100, Machine: "laptop", OS: "Linux"},
		{Duration: 300, Machine: "laptop", OS: "Mac"},
		{Duration: 50, Machine: "old"},
		{Duration: 10, OS: "Windows"},
	})
	got := map[string]string{}
	for _, m := range s.Machines {
		got[m.Name] = m.System
	}
	if got["laptop"] != "Mac" || got["old"] != "" || got["Other"] != "" {
		t.Errorf("systems: %v", got)
	}
}
