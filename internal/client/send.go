package client

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/davidamunga/timecodin/internal/heartbeat"
)

// QueuePath holds heartbeats that could not be sent yet.
func QueuePath() string {
	return filepath.Join(DataDir(), "heartbeats.jsonl")
}

const (
	maxQueued = 50000 // about two months of steady coding
	batchSize = 100   // the server takes up to 500 in one request
)

// ErrRefused means the server turned the API key down. The heartbeats stay
// queued, so signing in again sends them.
var ErrRefused = errors.New("the server refused the API key: run `timecodin login`")

// Sender posts heartbeats to a TimeCodin server.
type Sender struct {
	Config    Config
	Queue     string // file for heartbeats waiting to be sent
	Client    *http.Client
	UserAgent string
	Machine   string
}

// Send posts hbs, along with any queued earlier, oldest first, and returns
// how many reached the server. What cannot be sent now is queued for next
// time, so an error never loses a heartbeat.
func (s Sender) Send(hbs []heartbeat.Heartbeat) (int, error) {
	pending := append(s.take(), hbs...)
	if len(pending) == 0 {
		return 0, nil
	}
	base, err := s.Config.Base()
	if err != nil {
		return 0, errors.Join(err, s.keep(pending))
	}
	sent := 0
	for len(pending) > 0 {
		n := min(batchSize, len(pending))
		if err := s.post(base+"/users/current/heartbeats.bulk", pending[:n]); err != nil {
			if kerr := s.keep(pending); kerr != nil {
				return sent, errors.Join(err, kerr)
			}
			return sent, fmt.Errorf("%w (%d heartbeats kept to send later)", err, len(pending))
		}
		sent += n
		pending = pending[n:]
	}
	return sent, nil
}

// Pending counts the heartbeats waiting in the queue.
func (s Sender) Pending() int {
	b, err := os.ReadFile(s.Queue)
	if err != nil {
		return 0
	}
	return bytes.Count(b, []byte("\n"))
}

func (s Sender) post(target string, hbs []heartbeat.Heartbeat) error {
	body, _ := json.Marshal(hbs)
	req, err := http.NewRequest(http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(s.Config.APIKey)))
	if s.UserAgent != "" {
		req.Header.Set("User-Agent", s.UserAgent)
	}
	if s.Machine != "" {
		req.Header.Set("X-Machine-Name", s.Machine)
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach the server: %w", err)
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusBadRequest:
		return nil // the server will never take these: keeping them helps no one
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return ErrRefused
	}
	return fmt.Errorf("the server said %s", resp.Status)
}

// take empties the queue and returns what was in it. Renaming the file
// first means two editors sending at once never send the same heartbeat.
func (s Sender) take() []heartbeat.Heartbeat {
	taken := fmt.Sprintf("%s.%d", s.Queue, os.Getpid())
	if os.Rename(s.Queue, taken) != nil {
		return nil
	}
	defer os.Remove(taken)
	f, err := os.Open(taken)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []heartbeat.Heartbeat
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		var h heartbeat.Heartbeat
		if json.Unmarshal(sc.Bytes(), &h) == nil && h.Entity != "" {
			out = append(out, h)
		}
	}
	return out
}

// keep appends hbs to the queue, dropping the oldest past maxQueued.
func (s Sender) keep(hbs []heartbeat.Heartbeat) error {
	if err := os.MkdirAll(filepath.Dir(s.Queue), 0o700); err != nil {
		return err
	}
	if len(hbs) > maxQueued {
		hbs = hbs[len(hbs)-maxQueued:]
	}
	f, err := os.OpenFile(s.Queue, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	for _, h := range hbs {
		b, _ := json.Marshal(h)
		w.Write(append(b, '\n'))
	}
	return w.Flush()
}

// UserAgent names this client and the editor that called it, in the shape
// the server reads: "timecodin/0.1.0 (darwin-arm64) go1.26 vscode/1.96.0
// timecodin-vscode/0.1.0". plugin is the editor part, such as
// "vscode/1.96.0 timecodin-vscode/0.1.0".
func UserAgent(version, goos, goarch, goversion, plugin string) string {
	ua := fmt.Sprintf("timecodin/%s (%s-%s) %s", version, goos, goarch, goversion)
	if plugin = strings.TrimSpace(plugin); plugin != "" {
		ua += " " + plugin
	}
	return ua
}
