package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func mainPID(ctx context.Context, name string) int { return property(ctx, name, "MainPID") }

// restarts is how often systemd has started the service again by itself.
func restarts(ctx context.Context, name string) int { return property(ctx, name, "NRestarts") }

func property(ctx context.Context, name, prop string) int {
	out, _ := exec.CommandContext(ctx, "systemctl", "show", "-p", prop, "--value", name).Output()
	n, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return n
}

// findService reads how the server runs from its own process, so an update
// needs no settings repeated. It returns nil when systemd has no such service.
func findService(ctx context.Context, name string) (*service, error) {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return nil, nil
	}
	out, err := exec.CommandContext(ctx, "systemctl", "show", "-p", "LoadState", "--value", name).Output()
	if err != nil || strings.TrimSpace(string(out)) != "loaded" {
		return nil, nil
	}
	pid := mainPID(ctx, name)
	if pid == 0 {
		return nil, fmt.Errorf("the service %s isn't running; start it first: systemctl start %s", name, name)
	}
	proc := filepath.Join("/proc", strconv.Itoa(pid))
	cmdline, err := os.ReadFile(filepath.Join(proc, "cmdline"))
	if err != nil {
		return nil, err
	}
	environ, err := os.ReadFile(filepath.Join(proc, "environ"))
	if errors.Is(err, os.ErrPermission) {
		return nil, fmt.Errorf("the service %s belongs to another user; run it with sudo", name)
	}
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(proc)
	if err != nil {
		return nil, err
	}
	owner := info.Sys().(*syscall.Stat_t)
	s, err := serviceFrom(name, strings.Split(string(cmdline), "\x00"), strings.Split(string(environ), "\x00"))
	if err != nil {
		return nil, err
	}
	s.uid, s.gid = owner.Uid, owner.Gid
	return s, nil
}

// backup copies the database as the server's own user. That way files SQLite
// makes beside it stay the server's, and root never writes in a folder
// someone else controls.
func (s *service) backup(ctx context.Context, dir, have string) (string, error) {
	if strings.HasPrefix(s.db, "postgres") {
		return "", errors.New("on Postgres, make a copy with pg_dump, then update with -no-backup")
	}
	if dir == "" {
		dir = filepath.Join(filepath.Dir(s.db), "backups")
	}
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	if err := roomFor(s.db); err != nil {
		return "", err
	}
	out := filepath.Join(dir, "before-update-"+time.Now().Format("2006-01-02-150405")+"-from-"+have+".db")
	cmd := exec.CommandContext(ctx, self, "backup", "-db", s.db, "-keep", "3", out)
	cmd.Dir = "/"
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	if os.Geteuid() == 0 {
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: s.uid, Gid: s.gid}}
	}
	if msg, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(string(msg)))
	}
	return out, nil
}

// roomFor refuses a copy that would leave the disk nearly full, which would
// hurt everything else on the machine too.
func roomFor(db string) error {
	info, err := os.Stat(db)
	if err != nil {
		return err
	}
	need := uint64(info.Size())
	if wal, err := os.Stat(db + "-wal"); err == nil {
		need += uint64(wal.Size())
	}
	need += 512 << 20
	var fs syscall.Statfs_t
	if err := syscall.Statfs(filepath.Dir(db), &fs); err != nil {
		return err
	}
	if free := fs.Bavail * uint64(fs.Bsize); free < need {
		return fmt.Errorf("the disk has %d MB free, and a copy that leaves some room needs %d MB", free>>20, need>>20)
	}
	return nil
}
