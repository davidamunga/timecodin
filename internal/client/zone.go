package client

import (
	"os"
	"strings"
	"time"
)

// Zone is this computer's time zone by name, such as Africa/Nairobi, or ""
// when it can't tell. Go knows the zone's hours but not its name. The editor
// does know the name, and passes it in TIMECODIN_TIMEZONE.
func Zone() string {
	names := []string{os.Getenv("TIMECODIN_TIMEZONE"), strings.TrimPrefix(os.Getenv("TZ"), ":")}
	if link, err := os.Readlink("/etc/localtime"); err == nil {
		if _, name, ok := strings.Cut(link, "zoneinfo/"); ok {
			names = append(names, name)
		}
	}
	for _, name := range names {
		if name == "" || name == "Local" {
			continue
		}
		if _, err := time.LoadLocation(name); err == nil {
			return name
		}
	}
	return ""
}
