package heartbeat

import (
	"reflect"
	"testing"
)

func TestRules(t *testing.T) {
	rs := CompileRules([]Rule{
		{Kind: RuleRename, Match: "timecodin-*", Target: "timecodin"},
		{Kind: RuleRename, Match: "DevTime", Target: "timecodin"},
		{Kind: RuleIgnoreProject, Match: "scratch*"},
		{Kind: RuleIgnorePath, Match: "node_modules/**"},
		{Kind: RuleIgnorePath, Match: "*.lock"},
		{Kind: RuleIgnorePath, Match: "/tmp/"},
		{Kind: RuleRename, Match: "*", Target: "x"}, // invalid: matches everything, skipped
	})
	cases := []struct {
		project string
		shown   string
		kept    bool
	}{
		{"timecodin-main", "timecodin", true},
		{"devtime", "timecodin", true}, // case-insensitive
		{"timecodin", "timecodin", true},
		{"scratchpad", "scratchpad", false},
		{"api", "api", true},
	}
	for _, c := range cases {
		if got, ok := rs.Project(c.project); got != c.shown || ok != c.kept {
			t.Errorf("Project(%q) = %q, %v; want %q, %v", c.project, got, ok, c.shown, c.kept)
		}
	}
	paths := map[string]bool{
		"/home/a/app/node_modules/x/y.js": false,
		"node_modules/a.js":               false,
		"/home/a/app/src/node_modules.go": true,
		"/home/a/app/yarn.lock":           false,
		"/home/a/app/lock/file.go":        true,
		"/tmp/a/b.go":                     false,
		"/home/tmp/b.go":                  true,
		`C:\work\app\node_modules\a.js`:   false,
	}
	for p, keep := range paths {
		if rs.Path(p) != keep {
			t.Errorf("Path(%q) = %v, want %v", p, !keep, keep)
		}
	}
	hbs := []Heartbeat{{Project: "timecodin-main", Entity: "/a/main.go"}, {Project: "scratch", Entity: "/a/x.go"}, {Project: "api", Entity: "/a/yarn.lock"}}
	got := rs.Apply(hbs)
	if len(got) != 1 || got[0].Project != "timecodin" || hbs[0].Project != "timecodin-main" {
		t.Fatalf("Apply: %+v (input %+v)", got, hbs)
	}
	if m := (Rule{Kind: RuleRename, Match: "timecodin-*", Target: "timecodin"}).Matches([]string{"timecodin-a", "timecodin", "api", "TIMECODIN-B"}); !reflect.DeepEqual(m, []string{"timecodin-a", "TIMECODIN-B"}) {
		t.Fatalf("Matches: %v", m)
	}
	if CheckRule(Rule{Kind: RuleRename, Match: "a", Target: "A"}) == nil || CheckRule(Rule{Kind: RuleIgnorePath, Match: "**/"}) == nil {
		t.Fatal("bad rules accepted")
	}
}

func TestOverlay(t *testing.T) {
	tracked := []Span{{Start: 0, Duration: 100, Project: "a"}, {Start: 200, Duration: 100, Project: "b"}}
	manual := []Span{{Start: 50, Duration: 200, Project: "m", Category: CategoryManual}}
	got := Overlay(tracked, manual)
	want := []Span{
		{Start: 0, Duration: 50, Project: "a"},
		{Start: 50, Duration: 200, Project: "m", Category: CategoryManual},
		{Start: 250, Duration: 50, Project: "b"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Overlay:\n got %+v\nwant %+v", got, want)
	}
	var total float64
	for _, s := range got {
		total += s.Duration
	}
	if total != 300 {
		t.Fatalf("time counted twice: %v", total)
	}
}

func TestManualTimeIsNotFocus(t *testing.T) {
	spans := []Span{{Start: 0, Duration: 3600, Project: "a", Category: CategoryManual}}
	ses := Sessions(Segments(spans))
	if len(ses) != 1 || len(ses[0].Focus()) != 0 {
		t.Fatalf("manual hour counted as focus: %+v", ses)
	}
	spans = append(spans, Span{Start: 3600, Duration: 1800, Project: "a"})
	if f := Sessions(Segments(spans))[0].Focus(); len(f) != 1 || f[0].Seconds() != 1800 {
		t.Fatalf("tracked focus after manual time: %+v", f)
	}
}

func TestRulesOnFilesNamedFromTheirProject(t *testing.T) {
	rs := CompileRules([]Rule{{Kind: RuleIgnorePath, Match: "app/secret/"}, {Kind: RuleIgnorePath, Match: "vendor/"}})
	for file, keep := range map[string]bool{
		"/home/a/app/secret/x.go": false, "secret/x.go": false, "vendor/x.go": false, "src/x.go": true, `C:\a\secret\x.go`: true, "HIDDEN": true,
	} {
		if got := len(rs.Apply([]Heartbeat{{Project: "app", Entity: file}})) == 1; got != keep {
			t.Errorf("%s: kept %v, want %v", file, got, keep)
		}
	}
}
