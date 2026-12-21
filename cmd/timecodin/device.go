package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"golang.org/x/term"
)

// browserLogin asks the server for a sign-in code, has its owner approve it
// in the browser, and returns the key the server makes for this computer.
// The key never appears on screen or in shell history.
func browserLogin(base, name string, out io.Writer) (string, error) {
	hc := &http.Client{Timeout: 30 * time.Second}
	post := func(path string, body any, into any) (int, error) {
		b, _ := json.Marshal(body)
		resp, err := hc.Post(base+path, "application/json", bytes.NewReader(b))
		if err != nil {
			return 0, fmt.Errorf("could not reach %s: %w", base, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound && path == "/api/device/start" {
			return 0, errors.New("this server can't sign in through the browser yet. Update it, or use timecodin login -paste")
		}
		json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(into)
		return resp.StatusCode, nil
	}

	var start struct {
		DeviceCode string `json:"device_code"`
		UserCode   string `json:"user_code"`
		VerifyPath string `json:"verify_path"`
		Interval   int    `json:"interval"`
		ExpiresIn  int    `json:"expires_in"`
		Error      string `json:"error"`
	}
	code, err := post("/api/device/start", map[string]string{"name": name}, &start)
	if err != nil {
		return "", err
	}
	if code != http.StatusOK || start.DeviceCode == "" {
		return "", fmt.Errorf("the server said: %s", or(start.Error, http.StatusText(code)))
	}
	link := base + start.VerifyPath
	fmt.Fprintf(out, "Open this page, check that it shows %s, and allow this computer:\n\n  %s\n\n", start.UserCode, link)
	if term.IsTerminal(int(os.Stdout.Fd())) && openBrowser(link) == nil {
		fmt.Fprintln(out, "Opened it in your browser. Waiting for you to allow it… (Ctrl-C to stop)")
	} else {
		fmt.Fprintln(out, "Waiting for you to allow it… (Ctrl-C to stop)")
	}

	wait := time.Duration(max(start.Interval, 1)) * time.Second
	until := time.Now().Add(time.Duration(start.ExpiresIn) * time.Second)
	for time.Now().Before(until) {
		time.Sleep(wait)
		var poll struct {
			Status string `json:"status"`
			APIKey string `json:"api_key"`
			Error  string `json:"error"`
		}
		code, err := post("/api/device/poll", map[string]string{"device_code": start.DeviceCode}, &poll)
		if err != nil {
			continue // a dropped connection; keep waiting
		}
		switch poll.Status {
		case "pending":
		case "slow_down":
			wait += 5 * time.Second
		case "approved":
			if poll.APIKey == "" {
				return "", errors.New("the server approved the sign-in but sent no key")
			}
			return poll.APIKey, nil
		default:
			return "", errors.New(or(poll.Error, fmt.Sprintf("the server said %s", http.StatusText(code))))
		}
	}
	return "", errors.New("the code expired before it was allowed. Run timecodin login again")
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// openBrowser shows a page in the default browser.
func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

// computerName is how this computer shows on the account page.
func computerName() string {
	host, _ := os.Hostname()
	host = strings.TrimSuffix(strings.TrimSuffix(host, ".local"), ".lan")
	if host == "" {
		host = "A computer"
	}
	return host
}
