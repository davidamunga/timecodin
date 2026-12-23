package api

import "testing"

func TestProjectPath(t *testing.T) {
	for entity, want := range map[string]string{
		"/home/kim/src/app/cmd/main.go": "cmd/main.go",
		"/home/kim/notes.md":            "notes.md",
		`C:\work\x\main.go`:             "main.go",
		"cmd/main.go":                   "cmd/main.go",
		"src/app/x.go":                  "src/app/x.go",
		"HIDDEN.go":                     "HIDDEN.go",
	} {
		if got := projectPath(entity, "app"); got != want {
			t.Errorf("%s: got %s, want %s", entity, got, want)
		}
	}
}
