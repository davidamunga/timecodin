// Package heartbeat holds the core domain model: heartbeats sent by editor
// plugins, and the duration engine that turns them into tracked time.
package heartbeat

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Heartbeat is a single activity signal. The JSON shape follows the WakaTime
// heartbeat payload so wakatime-cli and the existing editor plugins work.
type Heartbeat struct {
	ID           int64   `json:"id,omitempty"`
	Entity       string  `json:"entity"`
	Type         string  `json:"type"`
	Category     string  `json:"category,omitempty"`
	Time         float64 `json:"time"` // unix epoch seconds, fractional
	Project      string  `json:"project,omitempty"`
	Branch       string  `json:"branch,omitempty"`
	Language     string  `json:"language,omitempty"`
	Dependencies Deps    `json:"dependencies,omitempty"`
	Lines        *int    `json:"lines,omitempty"`
	LineNo       *int    `json:"lineno,omitempty"`
	CursorPos    *int    `json:"cursorpos,omitempty"`
	IsWrite      bool    `json:"is_write,omitempty"`
	Machine      string  `json:"machine,omitempty"`
	UserAgent    string  `json:"user_agent,omitempty"`
	Editor       string  `json:"editor,omitempty"`
	OS           string  `json:"operating_system,omitempty"`
	AILineChange *int    `json:"ai_line_changes,omitempty"`
	HumanLineChg *int    `json:"human_line_changes,omitempty"`
}

// Deps accepts both a comma separated string (API docs) and a JSON array
// (what wakatime-cli actually sends).
type Deps []string

func (d *Deps) UnmarshalJSON(b []byte) error {
	var arr []string
	if err := json.Unmarshal(b, &arr); err == nil {
		*d = arr
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return errors.New("dependencies must be a string or array of strings")
	}
	*d = nil
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			*d = append(*d, p)
		}
	}
	return nil
}

var validTypes = map[string]bool{"file": true, "app": true, "domain": true, "url": true}

// Limits, in bytes, on what one heartbeat may hold. Real ones stay far below.
const (
	maxEntity    = 4096 // the longest path most systems allow
	maxName      = 512
	maxLabel     = 200
	maxDeps      = 200
	MaxUserAgent = 512
	MaxMachine   = 255

	earliest = 946684800 // 1 January 2000
)

// Cut shortens s to at most n bytes, without splitting a character.
func Cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}

// Validate checks the fields every heartbeat must have, and their sizes.
func (h *Heartbeat) Validate() error {
	if strings.TrimSpace(h.Entity) == "" {
		return errors.New("entity is required")
	}
	if h.Type == "" {
		h.Type = "file"
	}
	if !validTypes[h.Type] {
		return errors.New("type must be one of file, app, domain, url")
	}
	if h.Time <= 0 {
		return errors.New("time is required")
	}
	if h.Time < earliest || h.Time > float64(time.Now().Unix())+86400 {
		return errors.New("time is too far in the past or future")
	}
	for _, f := range []struct {
		name, v string
		max     int
	}{{"entity", h.Entity, maxEntity}, {"project", h.Project, maxName}, {"branch", h.Branch, maxName}, {"language", h.Language, maxLabel},
		{"category", h.Category, maxLabel}, {"editor", h.Editor, maxLabel}, {"operating_system", h.OS, maxLabel}} {
		if len(f.v) > f.max {
			return errors.New(f.name + " is too long")
		}
	}
	h.UserAgent, h.Machine = Cut(h.UserAgent, MaxUserAgent), Cut(h.Machine, MaxMachine)
	if len(h.Dependencies) > maxDeps {
		h.Dependencies = h.Dependencies[:maxDeps]
	}
	for i, d := range h.Dependencies {
		h.Dependencies[i] = Cut(d, maxLabel)
	}
	if h.Category == "" {
		h.Category = "coding"
	}
	return nil
}

// ParseUserAgent extracts editor and OS from a wakatime-cli user agent such as
// "wakatime/v1.102.1 (darwin-23.4.0-arm64) go1.22.2 vscode/1.89.0 vscode-wakatime/24.4.1".
func ParseUserAgent(ua string) (editor, os string) {
	if i := strings.Index(ua, "("); i >= 0 {
		if j := strings.Index(ua[i:], ")"); j > 0 {
			os = strings.SplitN(ua[i+1:i+j], "-", 2)[0]
		}
	}
	fields := strings.Fields(ua)
	for i, f := range fields {
		if strings.HasPrefix(f, "go") && i+1 < len(fields) && len(f) > 2 && f[2] >= '0' && f[2] <= '9' {
			editor = strings.SplitN(fields[i+1], "/", 2)[0]
			break
		}
	}
	return editor, os
}
