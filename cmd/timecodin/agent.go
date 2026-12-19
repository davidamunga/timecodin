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
)

// hookLog keeps the last thing that went wrong, for `timecodin agent status`.
func hookLog() string {
	return filepath.Join(agenthook.DataDir(), "agent-hook.log")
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
	client := &http.Client{Timeout: 3 * time.Second}
	if err := agenthook.Send(agenthook.LoadConfig(), e, agenthook.QueuePath(), client); err != nil {
		note(err)
		return nil
	}
	os.Remove(hookLog())
	return nil
}

func agentCmd(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: timecodin agent install|uninstall|status [-settings path]")
	}
	fs := flag.NewFlagSet("agent", flag.ExitOnError)
	settings := fs.String("settings", agenthook.ClaudeSettingsPath(), "Claude Code settings file")
	fs.Parse(args[1:])
	switch args[0] {
	case "install":
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		if exe, err = filepath.EvalSymlinks(exe); err != nil {
			return err
		}
		added, err := agenthook.Install(*settings, agenthook.HookCommand(exe, "claude-code"))
		if err != nil {
			return err
		}
		if added {
			fmt.Printf("Added TimeCodin hooks to %s (the old file is saved as settings.json.bak).\n", *settings)
		} else {
			fmt.Printf("The TimeCodin hooks are already in %s.\n", *settings)
		}
		status(*settings)
		return nil
	case "uninstall":
		removed, err := agenthook.Uninstall(*settings)
		if err != nil {
			return err
		}
		if removed {
			fmt.Printf("Removed the TimeCodin hooks from %s.\n", *settings)
		} else {
			fmt.Printf("There were no TimeCodin hooks in %s.\n", *settings)
		}
		return nil
	case "status":
		status(*settings)
		return nil
	}
	return fmt.Errorf("unknown agent command %q", args[0])
}

func status(settings string) {
	c := agenthook.LoadConfig()
	if c.APIURL == "" || c.APIKey == "" {
		fmt.Println("Server: not set. Put api_url and api_key in ~/.wakatime.cfg, or set TIMECODIN_API_URL and TIMECODIN_API_KEY.")
	} else {
		fmt.Println("Server:", c.APIURL)
	}
	if b, err := os.ReadFile(settings); err == nil && strings.Contains(string(b), " hook claude-code") {
		fmt.Println("Claude Code: hooks installed in", settings)
	} else {
		fmt.Println("Claude Code: no hooks yet (run `timecodin agent install`)")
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
