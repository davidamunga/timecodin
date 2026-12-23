package agenthook

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Tool is a coding agent that `timecodin agent install` can set up. They keep
// their hooks in a JSON file of the same shape.
type Tool struct {
	ID, Name string
	Settings string         // the file with the hooks
	Events   map[string]int // the hooks to listen to, with their time limit in seconds
}

// Installed reports whether the agent has a folder on this computer.
func (t Tool) Installed() bool {
	fi, err := os.Stat(filepath.Dir(t.Settings))
	return err == nil && fi.IsDir()
}

// Tools lists the agents TimeCodin can set up.
func Tools() []Tool {
	home, _ := os.UserHomeDir()
	codex := os.Getenv("CODEX_HOME")
	if codex == "" {
		codex = filepath.Join(home, ".codex")
	}
	return []Tool{
		{"claude-code", "Claude Code", filepath.Join(home, ".claude", "settings.json"),
			map[string]int{"UserPromptSubmit": 10, "Stop": 10, "SessionEnd": 10}},
		// Codex stops the last two after 3 seconds.
		{"codex", "Codex", filepath.Join(codex, "hooks.json"),
			map[string]int{"UserPromptSubmit": 10, "Stop": 10, "Interrupt": 3, "SessionEnd": 3}},
	}
}

// HookCommand is the command line the agent runs.
func HookCommand(exe, agent string) string {
	if strings.ContainsAny(exe, " \"'") {
		exe = `"` + strings.ReplaceAll(exe, `"`, `\"`) + `"`
	}
	return exe + " hook " + agent
}

func (t Tool) isOurs(command string) bool { return strings.Contains(command, " hook "+t.ID) }

// HasHooks reports whether any of TimeCodin's hooks are in the settings file.
func (t Tool) HasHooks() bool {
	settings, _, err := readSettings(t.Settings)
	if err != nil {
		return false
	}
	hooks, _ := settings["hooks"].(map[string]any)
	for ev := range t.Events {
		if groups, _ := hooks[ev].([]any); t.hasOurs(groups) {
			return true
		}
	}
	return false
}

// Install adds TimeCodin's hooks to the agent's settings file, keeping
// everything else in it, and saves the old file next to it as .bak. It
// reports false when the hooks were already there.
func (t Tool) Install(exe string) (bool, error) {
	settings, raw, err := readSettings(t.Settings)
	if err != nil {
		return false, err
	}
	hooks, _ := settings["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
	}
	changed := false
	for ev, limit := range t.Events {
		groups, _ := hooks[ev].([]any)
		if t.hasOurs(groups) {
			continue
		}
		groups = append(groups, map[string]any{
			"hooks": []any{map[string]any{"type": "command", "command": HookCommand(exe, t.ID), "timeout": limit}},
		})
		hooks[ev] = groups
		changed = true
	}
	if !changed {
		return false, nil
	}
	settings["hooks"] = hooks
	return true, writeSettings(t.Settings, raw, settings)
}

// Uninstall removes TimeCodin's hooks and nothing else.
func (t Tool) Uninstall() (bool, error) {
	settings, raw, err := readSettings(t.Settings)
	if err != nil {
		return false, err
	}
	hooks, _ := settings["hooks"].(map[string]any)
	changed := false
	for ev, v := range hooks {
		groups, _ := v.([]any)
		var keep []any
		for _, g := range groups {
			gm, _ := g.(map[string]any)
			list, _ := gm["hooks"].([]any)
			var rest []any
			for _, h := range list {
				hm, _ := h.(map[string]any)
				if c, _ := hm["command"].(string); t.isOurs(c) {
					changed = true
					continue
				}
				rest = append(rest, h)
			}
			if len(rest) > 0 {
				gm["hooks"] = rest
				keep = append(keep, gm)
			} else if len(list) == 0 {
				keep = append(keep, g)
			}
		}
		if len(keep) == 0 {
			delete(hooks, ev)
		} else {
			hooks[ev] = keep
		}
	}
	if !changed {
		return false, nil
	}
	if len(hooks) == 0 {
		delete(settings, "hooks")
	}
	return true, writeSettings(t.Settings, raw, settings)
}

func (t Tool) hasOurs(groups []any) bool {
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		list, _ := gm["hooks"].([]any)
		for _, h := range list {
			hm, _ := h.(map[string]any)
			if c, _ := hm["command"].(string); t.isOurs(c) {
				return true
			}
		}
	}
	return false
}

func readSettings(path string) (map[string]any, []byte, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{}, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	settings := map[string]any{}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &settings); err != nil {
			return nil, nil, fmt.Errorf("%s is not valid JSON, so it was left alone: %w", path, err)
		}
	}
	return settings, raw, nil
}

func writeSettings(path string, old []byte, settings map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if old != nil {
		if err := os.WriteFile(path+".bak", old, 0o600); err != nil {
			return err
		}
	}
	b, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
