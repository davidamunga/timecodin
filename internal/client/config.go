// Package client is the editor side of TimeCodin: its own config file, how
// a project is named, and a queue that sends heartbeats to the server and
// keeps them on disk while the server cannot be reached. Editor plugins run
// `timecodin heartbeat`, which uses this package.
package client

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// DataDir is where TimeCodin keeps its local files: ~/.timecodin.
func DataDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".timecodin")
}

// ConfigPath is TimeCodin's own config file. TIMECODIN_CONFIG overrides it.
func ConfigPath() string {
	if p := os.Getenv("TIMECODIN_CONFIG"); p != "" {
		return p
	}
	return filepath.Join(DataDir(), "config")
}

// Config is where to send data, the server's API address and an API key,
// and whether to keep file names to this computer.
type Config struct {
	APIURL, APIKey string
	// HideFileNames sends "HIDDEN.go" in place of each file's path. The
	// project, language and branch are still sent.
	HideFileNames bool
}

// LoadConfig reads ConfigPath, then TIMECODIN_API_URL and TIMECODIN_API_KEY,
// which win. A missing file is not an error: the result is just empty.
func LoadConfig() Config {
	var c Config
	if b, err := os.ReadFile(ConfigPath()); err == nil {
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
			case "hide_file_names":
				c.HideFileNames = strings.TrimSpace(v) == "true"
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

// Save writes the config file, readable only by you.
func (c Config) Save() error {
	p := ConfigPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	body := fmt.Sprintf("[settings]\napi_url = %s\napi_key = %s\n", c.APIURL, c.APIKey)
	if c.HideFileNames {
		body += "hide_file_names = true\n"
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, []byte(body), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Base is the API address without a trailing slash, checked to be a URL.
func (c Config) Base() (string, error) {
	if c.APIURL == "" || c.APIKey == "" {
		return "", errors.New("not signed in: run `timecodin login`")
	}
	u, err := url.Parse(c.APIURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("api_url %q is not a URL", c.APIURL)
	}
	return strings.TrimRight(c.APIURL, "/"), nil
}

// NormalizeURL turns what someone types at `timecodin login`, such as
// "localhost:8090" or "https://time.example.com", into the API address.
func NormalizeURL(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New("no server address")
	}
	if !strings.Contains(s, "://") {
		scheme := "https://"
		if h := strings.SplitN(s, ":", 2)[0]; h == "localhost" || h == "127.0.0.1" || strings.HasSuffix(h, ".localhost") {
			scheme = "http://"
		}
		s = scheme + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("%q is not a server address", s)
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(u.Path, "/api/v1") {
		u.Path += "/api/v1"
	}
	u.RawQuery, u.Fragment = "", ""
	return u.String(), nil
}

// HiddenName is what is sent in place of a file's path when file names are
// hidden: the word HIDDEN with the file's extension, so languages still show.
func HiddenName(path string) string {
	return "HIDDEN" + filepath.Ext(path)
}
