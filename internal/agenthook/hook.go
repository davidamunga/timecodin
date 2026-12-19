// Package agenthook turns a coding agent's hook calls into timecodin agent
// events. Agents run `timecodin hook <agent>` and pass a JSON object on stdin;
// the fields Claude Code sends are understood, and similar shapes from other
// agents work too. Prompt text is never read or sent: only times, the
// project, the branch, tool counts and token counts.
package agenthook

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Input is the part of a hook's stdin that TimeCodin reads.
type Input struct {
	SessionID      string   `json:"session_id"`
	ConversationID string   `json:"conversation_id"`
	HookEventName  string   `json:"hook_event_name"`
	Cwd            string   `json:"cwd"`
	WorkspaceRoots []string `json:"workspace_roots"`
	TranscriptPath string   `json:"transcript_path"`
	Model          string   `json:"model"`
}

// Usage is token use for one model, as the server expects it.
type Usage struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheWrite int64 `json:"cache_write"`
	CacheRead  int64 `json:"cache_read"`
}

// Event is what is sent to the server. Tools and Usage are session totals.
type Event struct {
	Agent   string           `json:"agent"`
	Session string           `json:"session"`
	Event   string           `json:"event"`
	Time    float64          `json:"time"`
	Project string           `json:"project,omitempty"`
	Branch  string           `json:"branch,omitempty"`
	Tools   *int64           `json:"tools,omitempty"`
	Usage   map[string]Usage `json:"usage,omitempty"`
}

// kinds maps hook event names, from Claude Code and others, to TimeCodin's.
var kinds = map[string]string{
	"userpromptsubmit": "prompt", "beforesubmitprompt": "prompt", "prompt": "prompt",
	"stop": "stop", "subagentstop": "", "afteragentresponse": "stop",
	"sessionend": "end", "end": "end",
	"posttooluse": "tool", "pretooluse": "", "tool": "tool",
}

// Build turns hook input into an event, or returns ok false for a hook
// TimeCodin does not track.
func Build(agent string, in Input, now time.Time) (Event, bool) {
	kind, known := kinds[strings.ToLower(in.HookEventName)]
	if !known || kind == "" {
		return Event{}, false
	}
	session := in.SessionID
	if session == "" {
		session = in.ConversationID
	}
	if session == "" {
		return Event{}, false
	}
	dir := in.Cwd
	if dir == "" && len(in.WorkspaceRoots) > 0 {
		dir = in.WorkspaceRoots[0]
	}
	e := Event{Agent: agent, Session: session, Event: kind, Time: float64(now.UnixMilli()) / 1000}
	if dir != "" {
		e.Project, e.Branch = Project(dir)
	}
	if in.TranscriptPath != "" && kind != "tool" {
		if tools, usage, err := ReadTranscript(in.TranscriptPath); err == nil {
			e.Tools, e.Usage = &tools, usage
		}
	}
	return e, true
}

// Project names the project the way WakaTime's plugins do: a
// .wakatime-project file in the repository root, else the root folder's
// name. It also reads the branch from git's HEAD, without running git.
func Project(dir string) (project, branch string) {
	root, gitDir := "", ""
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		p := filepath.Join(d, ".git")
		if fi, err := os.Stat(p); err == nil {
			root, gitDir = d, p
			if !fi.IsDir() {
				// A worktree or submodule: ".git" names the real git dir.
				if b, err := os.ReadFile(p); err == nil {
					if g, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: "); ok {
						if !filepath.IsAbs(g) {
							g = filepath.Join(d, g)
						}
						gitDir = g
						// .../repo/.git/worktrees/name: the project is "repo".
						if i := strings.Index(g, string(filepath.Separator)+".git"+string(filepath.Separator)+"worktrees"); i > 0 {
							root = g[:i]
						}
					}
				}
			}
			break
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	if root == "" {
		return filepath.Base(filepath.Clean(dir)), ""
	}
	project = filepath.Base(root)
	if b, err := os.ReadFile(filepath.Join(root, ".wakatime-project")); err == nil {
		if line := strings.TrimSpace(strings.SplitN(string(b), "\n", 2)[0]); line != "" {
			project = line
		}
	}
	if b, err := os.ReadFile(filepath.Join(gitDir, "HEAD")); err == nil {
		branch, _ = strings.CutPrefix(strings.TrimSpace(string(b)), "ref: refs/heads/")
		if len(branch) == 40 && !strings.Contains(branch, "/") {
			branch = "" // a detached HEAD: a commit, not a branch
		}
	}
	return project, branch
}

// ReadTranscript totals a Claude Code transcript: tool calls, and tokens by
// model. A message is written once per content block, each with the usage
// so far, so the last usage seen for a message id wins.
func ReadTranscript(path string) (int64, map[string]Usage, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, nil, err
	}
	defer f.Close()
	type line struct {
		Type    string `json:"type"`
		Message struct {
			ID      string `json:"id"`
			Model   string `json:"model"`
			Content []struct {
				Type string `json:"type"`
				ID   string `json:"id"`
			} `json:"content"`
			Usage *struct {
				Input      int64 `json:"input_tokens"`
				Output     int64 `json:"output_tokens"`
				CacheWrite int64 `json:"cache_creation_input_tokens"`
				CacheRead  int64 `json:"cache_read_input_tokens"`
			} `json:"usage"`
		} `json:"message"`
	}
	type msg struct {
		model string
		u     Usage
	}
	msgs := map[string]msg{}
	tools := map[string]bool{}
	r := bufio.NewReaderSize(f, 1<<16)
	for {
		b, err := r.ReadBytes('\n')
		if len(b) > 0 && bytes.Contains(b, []byte(`"assistant"`)) {
			var l line
			if json.Unmarshal(b, &l) == nil && l.Type == "assistant" {
				for _, c := range l.Message.Content {
					if c.Type == "tool_use" && c.ID != "" {
						tools[c.ID] = true
					}
				}
				if u := l.Message.Usage; u != nil && l.Message.ID != "" && l.Message.Model != "" && !strings.HasPrefix(l.Message.Model, "<") {
					msgs[l.Message.ID] = msg{l.Message.Model, Usage{u.Input, u.Output, u.CacheWrite, u.CacheRead}}
				}
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, nil, err
		}
	}
	usage := map[string]Usage{}
	for _, m := range msgs {
		p := usage[m.model]
		usage[m.model] = Usage{p.Input + m.u.Input, p.Output + m.u.Output, p.CacheWrite + m.u.CacheWrite, p.CacheRead + m.u.CacheRead}
	}
	return int64(len(tools)), usage, nil
}

// Config is where to send events: the server's api_url and the API key.
type Config struct{ APIURL, APIKey string }

// LoadConfig reads ~/.wakatime.cfg (or $WAKATIME_HOME/.wakatime.cfg), the
// file the editor plugins already use, then TIMECODIN_API_URL and
// TIMECODIN_API_KEY, which win.
func LoadConfig() Config {
	var c Config
	home := os.Getenv("WAKATIME_HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	if b, err := os.ReadFile(filepath.Join(home, ".wakatime.cfg")); err == nil {
		section := ""
		for _, l := range strings.Split(string(b), "\n") {
			l = strings.TrimSpace(l)
			if strings.HasPrefix(l, "[") {
				section = strings.Trim(l, "[] ")
				continue
			}
			k, v, ok := strings.Cut(l, "=")
			if !ok || section != "settings" {
				continue
			}
			switch strings.TrimSpace(k) {
			case "api_url":
				c.APIURL = strings.TrimSpace(v)
			case "api_key":
				c.APIKey = strings.TrimSpace(v)
			}
		}
	}
	if v := os.Getenv("TIMECODIN_API_URL"); v != "" {
		c.APIURL = v
	}
	if v := os.Getenv("TIMECODIN_API_KEY"); v != "" {
		c.APIKey = v
	}
	return c
}

// endpoint is where agent events go, or an error when there is no TimeCodin
// server to send to. WakaTime's own servers do not take agent events.
func (c Config) endpoint() (string, error) {
	if c.APIURL == "" || c.APIKey == "" {
		return "", errors.New("no api_url and api_key in ~/.wakatime.cfg (or TIMECODIN_API_URL and TIMECODIN_API_KEY)")
	}
	u, err := url.Parse(c.APIURL)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("api_url %q is not a URL", c.APIURL)
	}
	if h := u.Hostname(); h == "wakatime.com" || strings.HasSuffix(h, ".wakatime.com") {
		return "", errors.New("api_url points at WakaTime, not a TimeCodin server")
	}
	return strings.TrimRight(c.APIURL, "/") + "/users/current/agent-events", nil
}

// QueuePath holds events that could not be sent, to send next time.
func QueuePath() string {
	return filepath.Join(DataDir(), "agent-queue.jsonl")
}

const maxQueued = 2000

// Send posts the event, along with any queued earlier, oldest first. When
// the server cannot be reached they all wait in the queue for next time.
func Send(c Config, e Event, queue string, client *http.Client) error {
	target, err := c.endpoint()
	if err != nil {
		return err
	}
	// Take the queue, so two hooks at once do not both send it.
	var pending []Event
	taken := fmt.Sprintf("%s.%d", queue, os.Getpid())
	if os.Rename(queue, taken) == nil {
		if b, err := os.ReadFile(taken); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				var q Event
				if json.Unmarshal([]byte(l), &q) == nil && q.Session != "" {
					pending = append(pending, q)
				}
			}
		}
		os.Remove(taken)
	}
	pending = append(pending, e)
	if len(pending) > maxQueued {
		pending = pending[len(pending)-maxQueued:]
	}
	body, _ := json.Marshal(pending)
	req, _ := http.NewRequest(http.MethodPost, target, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(c.APIKey)))
	req.Header.Set("User-Agent", "timecodin-hook/"+e.Agent)
	resp, err := client.Do(req)
	if err == nil {
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		switch {
		case resp.StatusCode < 300 || resp.StatusCode == http.StatusBadRequest:
			return nil // stored, or never will be: no point keeping it
		case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
			return fmt.Errorf("the server refused the API key (%s)", resp.Status)
		}
		err = fmt.Errorf("server said %s", resp.Status)
	}
	if qerr := appendQueue(queue, pending); qerr != nil {
		return errors.Join(err, qerr)
	}
	return fmt.Errorf("%w; queued %d events for next time", err, len(pending))
}

func appendQueue(queue string, events []Event) error {
	if err := os.MkdirAll(filepath.Dir(queue), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(queue, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	for _, e := range events {
		b, _ := json.Marshal(e)
		w.Write(append(b, '\n'))
	}
	return w.Flush()
}

// DataDir is where TimeCodin keeps its local files: ~/.timecodin.
func DataDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".timecodin")
}
