package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/davidamunga/timecodin/internal/client"
	"github.com/davidamunga/timecodin/internal/heartbeat"
	"golang.org/x/term"
)

func sender(plugin string) client.Sender {
	machine, _ := os.Hostname()
	return client.Sender{
		Config:    client.LoadConfig(),
		Queue:     client.QueuePath(),
		Client:    &http.Client{Timeout: 5 * time.Second},
		UserAgent: client.UserAgent(version, runtime.GOOS, runtime.GOARCH, runtime.Version(), plugin),
		Machine:   machine,
	}
}

// login saves the server address and API key to ~/.timecodin/config, after
// checking the server takes the key.
func login(args []string) error {
	fs := flag.NewFlagSet("login", flag.ExitOnError)
	server := fs.String("server", "", "TimeCodin server address, e.g. http://localhost:8090")
	key := fs.String("key", "", "your API key. Better left out: it would stay in your shell history")
	paste := fs.Bool("paste", false, "paste an API key from the dashboard instead of allowing this computer in the browser")
	browser := fs.Bool("browser", false, "sign in through the browser even when not run from a terminal (for editor extensions)")
	name := fs.String("name", computerName(), "what to call this computer on your account page")
	fs.Parse(args)

	old := client.LoadConfig()
	in := bufio.NewReader(os.Stdin)
	ask := func(prompt, def string) string {
		if def != "" {
			fmt.Printf("%s [%s]: ", prompt, def)
		} else {
			fmt.Printf("%s: ", prompt)
		}
		line, _ := in.ReadString('\n')
		if line = strings.TrimSpace(line); line == "" {
			return def
		}
		return line
	}
	if *server == "" {
		def := strings.TrimSuffix(old.APIURL, "/api/v1")
		if def == "" {
			def = "http://localhost:8080"
		}
		*server = ask("Server address", def)
	}
	apiURL, err := client.NormalizeURL(*server)
	if err != nil {
		return err
	}
	stdinTerminal := term.IsTerminal(int(os.Stdin.Fd()))
	if *key == "" && !*paste && (stdinTerminal || *browser) {
		k, err := browserLogin(strings.TrimSuffix(apiURL, "/api/v1"), *name, os.Stdout)
		if err != nil {
			return err
		}
		*key = k
	}
	if *key == "" {
		if stdinTerminal {
			// Typed or pasted without showing on screen.
			fmt.Print("API key (from Settings in the dashboard, hidden as you paste): ")
			b, err := term.ReadPassword(int(os.Stdin.Fd()))
			fmt.Println()
			if err != nil {
				return err
			}
			*key = string(b)
		} else {
			// Piped in, as in: timecodin login -server URL < keyfile.
			line, _ := in.ReadString('\n')
			*key = strings.TrimSpace(line)
		}
	}
	c := client.Config{APIURL: apiURL, APIKey: strings.TrimSpace(*key), HideFileNames: old.HideFileNames}
	today, err := fetchToday(c)
	if err != nil {
		return err
	}
	if err := c.Save(); err != nil {
		return err
	}
	fmt.Printf("Signed in to %s. Saved in %s.\n", strings.TrimSuffix(apiURL, "/api/v1"), client.ConfigPath())
	fmt.Println("Today so far:", today.Text)
	if n, _ := sender("").Send(nil); n > 0 {
		fmt.Printf("Sent %d heartbeats that were waiting.\n", n)
	}
	return nil
}

// heartbeatCmd is what editor plugins run on each edit, save or file switch.
// The heartbeat is queued first, so nothing is lost when the server is away.
func heartbeatCmd(args []string) error {
	fs := flag.NewFlagSet("heartbeat", flag.ExitOnError)
	entity := fs.String("entity", "", "the file being edited (required unless -sync)")
	write := fs.Bool("write", false, "the file was saved")
	at := fs.Float64("time", 0, "when, in unix seconds (default now)")
	project := fs.String("project", "", "project name (default: from the git folder)")
	language := fs.String("language", "", "language (default: from the file name)")
	category := fs.String("category", "coding", "coding, debugging, building, code reviewing, ...")
	plugin := fs.String("plugin", "", `editor and plugin, e.g. "vscode/1.96.0 timecodin-vscode/0.1.0"`)
	lineno := fs.Int("lineno", 0, "cursor line, from 1")
	cursorpos := fs.Int("cursorpos", 0, "cursor column, from 1")
	lines := fs.Int("lines", 0, "lines in the file")
	sync := fs.Bool("sync", false, "only send heartbeats waiting in the queue")
	hide := fs.Bool("hide-file-names", false, "send HIDDEN.<ext> instead of the file's path (also: hide_file_names = true in ~/.timecodin/config)")
	fs.Parse(args)

	s := sender(*plugin)
	if *sync {
		_, err := s.Send(nil)
		return err
	}
	if *entity == "" {
		return errors.New("usage: timecodin heartbeat -entity <file> [-write] [-plugin editor/1.0 plugin/1.0]")
	}
	path := *entity
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	h := heartbeat.Heartbeat{
		Type:     "file",
		Category: *category,
		Time:     *at,
		Project:  *project,
		Language: *language,
		IsWrite:  *write,
	}
	if h.Time == 0 {
		h.Time = float64(time.Now().UnixMilli()) / 1000
	}
	place, placeErr := client.Locate(path)
	h.Entity, h.Branch = place.File, place.Branch
	if h.Project == "" || place.Private {
		h.Project = place.Project
	}
	if h.Language == "" {
		h.Language = client.Language(path)
	}
	if (*hide || s.Config.HideFileNames) && !place.Private {
		h.Entity = client.HiddenName(path)
	}
	for _, f := range []struct {
		v   int
		dst **int
	}{{*lineno, &h.LineNo}, {*cursorpos, &h.CursorPos}, {*lines, &h.Lines}} {
		if f.v > 0 {
			v := f.v
			*f.dst = &v
		}
	}
	_, err := s.Send([]heartbeat.Heartbeat{h})
	return errors.Join(placeErr, err)
}

type todayResult struct {
	Text         string  `json:"text"`
	TotalSeconds float64 `json:"total_seconds"`
	Pending      int     `json:"pending,omitempty"`
	Dashboard    string  `json:"dashboard,omitempty"`
}

func fetchToday(c client.Config) (todayResult, error) {
	base, err := c.Base()
	if err != nil {
		return todayResult{}, err
	}
	today := base + "/users/current/status_bar/today"
	if zone := client.Zone(); zone != "" {
		today += "?" + url.Values{"timezone": {zone}}.Encode()
	}
	req, err := http.NewRequest(http.MethodGet, today, nil)
	if err != nil {
		return todayResult{}, err
	}
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(c.APIKey)))
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return todayResult{}, fmt.Errorf("could not reach %s: %w", strings.TrimSuffix(base, "/api/v1"), err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return todayResult{}, errors.New("the server refused that API key")
	case resp.StatusCode == http.StatusNotFound:
		return todayResult{}, errors.New("that address answered, but it is not a TimeCodin server")
	case resp.StatusCode >= 300:
		return todayResult{}, fmt.Errorf("the server said %s", resp.Status)
	}
	var body struct {
		Data struct {
			GrandTotal todayResult `json:"grand_total"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return todayResult{}, errors.New("that address answered, but it is not a TimeCodin server")
	}
	return body.Data.GrandTotal, nil
}

// today prints today's coding time, for status bars.
func today(args []string) error {
	fs := flag.NewFlagSet("today", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "print JSON: text, total_seconds, pending and dashboard")
	fs.Parse(args)
	s := sender("")
	s.Send(nil) // flush the queue first, so the total is current
	t, err := fetchToday(s.Config)
	if err != nil {
		return err
	}
	t.Pending = s.Pending()
	t.Dashboard = strings.TrimSuffix(strings.TrimRight(s.Config.APIURL, "/"), "/api/v1")
	if *asJSON {
		return json.NewEncoder(os.Stdout).Encode(t)
	}
	if t.Text == "" {
		t.Text = "0 secs"
	}
	fmt.Println(t.Text)
	return nil
}
