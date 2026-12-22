package main

import (
	"regexp"
	"runtime/debug"
	"strings"
)

// release is set when a release is built (see scripts/release.sh), like "v0.2.0".
var release string

// version is what this program calls itself, without the v: "0.2.0", or
// "dev" when it wasn't built as a release.
var version = strings.TrimPrefix(releaseTag(), "v")

var plainTag = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

func releaseTag() string {
	if release != "" {
		return release
	}
	// "go install …@v0.2.0" records the version itself.
	if b, ok := debug.ReadBuildInfo(); ok && plainTag.MatchString(b.Main.Version) {
		return b.Main.Version
	}
	return "dev"
}
