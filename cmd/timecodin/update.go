package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/davidamunga/timecodin/internal/client"
	"github.com/davidamunga/timecodin/internal/update"
	"golang.org/x/term"
)

// updateAPI is GitHub's API. The update test builds a copy with another one;
// it is not a setting, so nothing outside can point an update elsewhere.
var updateAPI = "https://api.github.com"

// service is a running server found through systemd.
type service struct {
	name    string
	program string // what it runs, and so what gets replaced
	addr    string
	db      string
	uid     uint32
	gid     uint32
}

// updateCmd replaces this program with a release, and restarts the server
// that runs it, if there is one.
func updateCmd(args []string) error {
	fs := flag.NewFlagSet("update", flag.ExitOnError)
	check := fs.Bool("check", false, "only say whether there is a newer version")
	name := fs.String("service", "timecodin", "the systemd service to restart")
	noBackup := fs.Bool("no-backup", false, "don't copy the database first (you made a backup yourself)")
	backupDir := fs.String("backup-dir", "", "folder for the database copy (default: backups, next to the database)")
	repo := fs.String("repo", updateRepo(), "GitHub repository to get releases from")
	saveToken := fs.Bool("save-token", false, "keep a GitHub token for a private repository, typed in hidden, and stop")
	want := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		want, args = args[0], args[1:]
	}
	fs.Parse(args)
	if want == "" && fs.NArg() > 0 {
		want = fs.Arg(0)
	}
	if *saveToken {
		return keepToken()
	}
	if want != "" {
		var err error
		if want, err = update.Tag(want); err != nil {
			return err
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()

	token := os.Getenv("TIMECODIN_GITHUB_TOKEN")
	if token == "" {
		b, err := os.ReadFile(tokenPath())
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		token = strings.TrimSpace(string(b))
	}
	src := update.Source{API: updateAPI, Repo: *repo, Token: token, HTTP: &http.Client{Timeout: 15 * time.Minute}}
	rel, err := src.Find(ctx, want)
	if errors.Is(err, update.ErrNotFound) {
		msg := "there is no release yet"
		if want != "" {
			msg = "there is no release " + want
		}
		if token == "" {
			msg += ", or " + *repo + " is private: save a token for it with `timecodin update -save-token`"
		} else {
			msg += ", or the token can't read " + *repo
		}
		return errors.New(msg)
	}
	if err != nil {
		return err
	}

	svc, err := findService(ctx, *name)
	if err != nil {
		return err
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	have := version
	if svc != nil {
		program = svc.program
	}
	if program, err = filepath.EvalSymlinks(program); err != nil {
		return err
	}
	if svc != nil {
		if v, err := versionOf(ctx, program); err == nil {
			have = v
		}
	}

	if *check || want == "" && !update.Newer(rel.Tag, have) {
		if update.Newer(rel.Tag, have) {
			fmt.Printf("%s is out; this is %s.\n%s\n", rel.Tag, have, rel.Page)
		} else {
			fmt.Printf("Up to date: this is %s, and the release is %s.\n", have, rel.Tag)
		}
		return nil
	}
	if "v"+have == rel.Tag {
		fmt.Printf("%s is already installed.\n", rel.Tag)
		return nil
	}
	if inDocker() {
		return errors.New("this runs in Docker: get the new image instead, and start the container again")
	}

	dir := filepath.Dir(program)
	fmt.Printf("Getting %s (this is %s)…\n", rel.Tag, have)
	next, err := src.Fetch(ctx, rel, runtime.GOOS, runtime.GOARCH, dir)
	if errors.Is(err, os.ErrPermission) {
		return fmt.Errorf("%s can't be changed by this user; run it with sudo", program)
	}
	if err != nil {
		return err
	}
	defer os.Remove(next) // gone already once it is installed
	if v, err := versionOf(ctx, next); err != nil {
		return fmt.Errorf("the download doesn't run on this machine: %w", err)
	} else if "v"+v != rel.Tag {
		return fmt.Errorf("the download says it is %s, not %s", v, rel.Tag)
	}

	if svc == nil {
		if err := update.Install(ctx, program, next, nil); err != nil {
			return err
		}
		fmt.Printf("Updated to %s. If a server runs from %s, restart it.\n", rel.Tag, program)
		return nil
	}
	if !*noBackup {
		copied, err := svc.backup(ctx, *backupDir, have)
		if err != nil {
			return fmt.Errorf("nothing was changed, because the database could not be copied first: %w", err)
		}
		fmt.Println("Copied the database to", copied)
	}
	fmt.Println("Restarting", svc.name+"…")
	if err := update.Install(ctx, program, next, svc); err != nil {
		return err
	}
	fmt.Printf("Updated to %s, and it is running. %s\n", rel.Tag, rel.Page)
	fmt.Printf("The version before is kept at %s.\n", update.Previous(program))
	return nil
}

func updateRepo() string { return envOr("TIMECODIN_UPDATE_REPO", "davidamunga/timecodin") }

func inDocker() bool {
	_, err := os.Stat("/.dockerenv")
	return err == nil
}

// updateCommand is what gets a new version for the way this server runs.
func updateCommand() string {
	switch {
	case inDocker():
		return "docker compose pull && docker compose up -d --wait"
	case os.Getenv("INVOCATION_ID") != "": // systemd sets it
		return "sudo timecodin update"
	}
	return "timecodin update"
}

func versionOf(ctx context.Context, program string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, program, "version").Output()
	if err != nil {
		return "", err
	}
	v, ok := strings.CutPrefix(strings.TrimSpace(string(out)), "timecodin ")
	if !ok {
		return "", errors.New("it doesn't say its version")
	}
	return v, nil
}

func (s *service) Restart(ctx context.Context) error {
	if out, err := exec.CommandContext(ctx, "systemctl", "restart", s.name).CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl restart %s: %s", s.name, strings.TrimSpace(string(out)))
	}
	return nil
}

const (
	startWait = 45 * time.Second // for a big database to be brought up to date
	steadyFor = 5 * time.Second  // it must then keep running this long
)

// Healthy waits for the server to answer, and to stay up a little while, so
// one that starts and then falls over doesn't pass.
func (s *service) Healthy(ctx context.Context) error {
	c := &http.Client{Timeout: 3 * time.Second}
	ok := func() bool {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+publicAddr(s.addr)+"/healthz", nil)
		if err != nil {
			return false
		}
		resp, err := c.Do(req)
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return resp.StatusCode == http.StatusOK
	}
	pause := func(d time.Duration) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d):
			return nil
		}
	}
	before := restarts(ctx, s.name) // systemd may still count those of the last version
	for end := time.Now().Add(startWait); !ok(); {
		if time.Now().After(end) {
			return fmt.Errorf("it didn't answer on %s within %s; see: journalctl -u %s", s.addr, startWait, s.name)
		}
		if restarts(ctx, s.name) >= before+2 {
			return fmt.Errorf("it keeps stopping; see: journalctl -u %s", s.name)
		}
		if err := pause(500 * time.Millisecond); err != nil {
			return err
		}
	}
	pid := mainPID(ctx, s.name)
	if err := pause(steadyFor); err != nil {
		return err
	}
	if !ok() || mainPID(ctx, s.name) != pid {
		return fmt.Errorf("it started and then stopped; see: journalctl -u %s", s.name)
	}
	return nil
}

// tokenPath is where -save-token keeps the token: one place for the server's
// administrator, another for each person.
func tokenPath() string {
	if os.Geteuid() == 0 {
		return "/etc/timecodin/github-token"
	}
	return filepath.Join(client.DataDir(), "github-token")
}

func keepToken() error {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return errors.New("run this in a terminal, so the token can be typed in hidden")
	}
	fmt.Print("GitHub token that can read the repository (hidden as you paste): ")
	b, err := term.ReadPassword(fd)
	fmt.Println()
	if err != nil {
		return err
	}
	token := strings.TrimSpace(string(b))
	if token == "" {
		return errors.New("nothing was typed; nothing was saved")
	}
	path := tokenPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// Written beside and moved into place, so it is private from the start.
	f, err := os.CreateTemp(filepath.Dir(path), ".token-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(token + "\n")
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	fmt.Println("Saved in", path)
	return nil
}
