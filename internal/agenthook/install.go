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

// claudeEvents are the Claude Code hooks TimeCodin listens to.
var claudeEvents = []string{"UserPromptSubmit", "Stop", "SessionEnd"}

// ClaudeSettingsPath is Claude Code's user settings file.
func ClaudeSettingsPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude", "settings.json")
}

// HookCommand is the command line Claude Code runs.
func HookCommand(exe, agent string) string {
	if strings.ContainsAny(exe, " \"'") {
		exe = `"` + strings.ReplaceAll(exe, `"`, `\"`) + `"`
	}
	return exe + " hook " + agent
}

func isOurs(command string) bool { return strings.Contains(command, " hook claude-code") }

// Install adds TimeCodin's hooks to a Claude Code settings file, keeping
// everything else in it, and saves the old file next to it as .bak. It
// reports false when the hooks were already there.
func Install(path, command string) (bool, error) {
	settings, raw, err := readSettings(path)
	if err != nil {
		return false, err
	}
	hooks, _ := settings["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
	}
	changed := false
	for _, ev := range claudeEvents {
		groups, _ := hooks[ev].([]any)
		if hasOurs(groups) {
			continue
		}
		groups = append(groups, map[string]any{
			"hooks": []any{map[string]any{"type": "command", "command": command, "timeout": 10}},
		})
		hooks[ev] = groups
		changed = true
	}
	if !changed {
		return false, nil
	}
	settings["hooks"] = hooks
	return true, writeSettings(path, raw, settings)
}

// Uninstall removes TimeCodin's hooks and nothing else.
func Uninstall(path string) (bool, error) {
	settings, raw, err := readSettings(path)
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
				if c, _ := hm["command"].(string); isOurs(c) {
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
	return true, writeSettings(path, raw, settings)
}

func hasOurs(groups []any) bool {
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		list, _ := gm["hooks"].([]any)
		for _, h := range list {
			hm, _ := h.(map[string]any)
			if c, _ := hm["command"].(string); isOurs(c) {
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
