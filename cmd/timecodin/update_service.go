package main

import (
	"fmt"
	"path/filepath"
	"strings"
)

// serviceFrom works out what a running server uses from its command line and
// environment, the way serve does.
func serviceFrom(name string, argv, environ []string) (*service, error) {
	if len(argv) < 2 || !filepath.IsAbs(argv[0]) || argv[1] != "serve" {
		return nil, fmt.Errorf("the service %s doesn't run `timecodin serve` by its full path, so it can't be updated from here", name)
	}
	env := map[string]string{}
	for _, kv := range environ {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	value := func(flag, key, def string) string {
		v := env[key]
		if v == "" {
			v = def
		}
		for i, a := range argv {
			f, inline, has := strings.Cut(strings.TrimPrefix(a, "-"), "=")
			if !strings.HasPrefix(a, "-") || strings.TrimPrefix(f, "-") != flag {
				continue
			}
			if has {
				v = inline
			} else if i+1 < len(argv) {
				v = argv[i+1]
			}
		}
		return v
	}
	s := &service{name: name, program: argv[0], addr: value("addr", "TIMECODIN_ADDR", "127.0.0.1:8080"), db: value("db", "TIMECODIN_DB", "")}
	if s.db == "" {
		if env["HOME"] == "" {
			return nil, fmt.Errorf("can't tell where the service %s keeps its database", name)
		}
		s.db = filepath.Join(env["HOME"], ".timecodin", "timecodin.db")
	}
	if !strings.HasPrefix(s.db, "postgres") && !filepath.IsAbs(s.db) {
		return nil, fmt.Errorf("the service %s names its database without a full path", name)
	}
	return s, nil
}
