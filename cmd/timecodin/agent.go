package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/davidamunga/timecodin/internal/agenthook"
	"github.com/davidamunga/timecodin/internal/client"
)

// hookLog keeps the last thing that went wrong, for `timecodin agent status`.
func hookLog() string {
	return filepath.Join(client.DataDir(), "agent-hook.log")
}

// hook is what an agent runs. It never fails the agent: problems are kept
// in a log file and the exit code is always 0.
func hook(args []string) error {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return errors.New("usage: timecodin hook <agent>   (reads the hook's JSON on stdin)")
	}
	agent := strings.ToLower(args[0])
	note := func(err error) {
		os.MkdirAll(filepath.Dir(hookLog()), 0o700)
		os.WriteFile(hookLog(), []byte(time.Now().Format(time.RFC3339)+" "+agent+": "+err.Error()+"\n"), 0o600)
		if os.Getenv("TIMECODIN_HOOK_DEBUG") != "" {
			fmt.Fprintln(os.Stderr, "timecodin hook:", err)
		}
	}
	var in agenthook.Input
	if err := json.NewDecoder(io.LimitReader(os.Stdin, 1<<20)).Decode(&in); err != nil {
		note(fmt.Errorf("reading hook input: %w", err))
		return nil
	}
	e, ok := agenthook.Build(agent, in, time.Now())
	if !ok {
		return nil
	}
	// Under the 3 seconds Codex allows its shortest hooks, so that what can't be
	// sent is still queued.
	client := &http.Client{Timeout: 2 * time.Second}
	if err := agenthook.Send(agenthook.LoadConfig(), e, agenthook.QueuePath(), client); err != nil {
		note(err)
		return nil
	}
	os.Remove(hookLog())
	return nil
}

const agentUsage = "usage: timecodin agent install|uninstall|status [claude-code|codex] [-settings path]"

func agentCmd(args []string) error {
	if len(args) == 0 {
		return errors.New(agentUsage)
	}
	verb, args := args[0], args[1:]
	name := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		name, args = strings.ToLower(args[0]), args[1:]
	}
	fs := flag.NewFlagSet("agent", flag.ExitOnError)
	settings := fs.String("settings", "", "the agent's settings file, when it is somewhere else")
	fs.Parse(args)
	if fs.NArg() > 0 {
		return errors.New(agentUsage)
	}
	if name == "" && *settings != "" {
		name = "claude-code"
	}
	tools, err := pickTools(agenthook.Tools(), name)
	if err != nil {
		return err
	}
	if *settings != "" {
		tools[0].Settings = *settings
	}
	switch verb {
	case "install":
		if err := installHooks(tools); err != nil {
			return err
		}
		status(tools)
		return nil
	case "uninstall":
		for _, t := range tools {
			removed, err := t.Uninstall()
			if err != nil {
				return err
			}
			if removed {
				fmt.Printf("Removed the TimeCodin hooks from %s.\n", t.Settings)
			} else {
				fmt.Printf("There were no TimeCodin hooks in %s.\n", t.Settings)
			}
		}
		return nil
	case "status":
		status(tools)
		return nil
	}
	return fmt.Errorf("unknown agent command %q\n%s", verb, agentUsage)
}

// pickTools is the agent named, or else those on this computer. Without any,
// it is Claude Code, as the hooks may be added before the agent.
func pickTools(all []agenthook.Tool, name string) ([]agenthook.Tool, error) {
	var found []agenthook.Tool
	for _, t := range all {
		if name == t.ID || name == "claude" && t.ID == "claude-code" || name == "" && t.Installed() {
			found = append(found, t)
		}
	}
	if len(found) > 0 {
		return found, nil
	}
	if name != "" {
		return nil, fmt.Errorf("unknown agent %q\n%s", name, agentUsage)
	}
	return all[:1], nil
}

func installHooks(tools []agenthook.Tool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	for _, t := range tools {
		_, statErr := os.Stat(t.Settings)
		added, err := t.Install(exe)
		if err != nil {
			return err
		}
		switch {
		case !added:
			fmt.Printf("The TimeCodin hooks are already in %s.\n", t.Settings)
		case statErr == nil:
			fmt.Printf("Added TimeCodin hooks to %s (the old file is saved as %s.bak).\n", t.Settings, filepath.Base(t.Settings))
		default:
			fmt.Printf("Added TimeCodin hooks to %s.\n", t.Settings)
		}
	}
	return nil
}

func status(tools []agenthook.Tool) {
	c := agenthook.LoadConfig()
	if c.APIURL == "" || c.APIKey == "" {
		fmt.Println("Server: not set. Run `timecodin login`.")
	} else {
		fmt.Println("Server:", c.APIURL)
	}
	for _, t := range tools {
		if !t.HasHooks() {
			fmt.Printf("%s: no hooks yet (run `timecodin agent install %s`)\n", t.Name, t.ID)
			continue
		}
		fmt.Printf("%s: hooks installed in %s\n", t.Name, t.Settings)
		if t.ID == "codex" {
			fmt.Println("  Codex runs new hooks only once you trust them: open Codex, type /hooks and trust TimeCodin's.")
		}
	}
	if b, err := os.ReadFile(agenthook.QueuePath()); err == nil {
		if n := strings.Count(string(b), "\n"); n > 0 {
			fmt.Printf("Waiting to send: %d events\n", n)
		}
	}
	if b, err := os.ReadFile(hookLog()); err == nil {
		fmt.Print("Last problem: ", string(b))
	}
}
