// Package web embeds the built dashboard (web/dist/client) into the Go binary.
//
// Build the UI first with `pnpm --dir web build`. dist/.gitkeep keeps this
// package compiling on a fresh checkout; without a build, UI returns nil and
// the server runs API-only.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// UI returns the static files of the dashboard, or nil if the UI was not built.
func UI() fs.FS {
	sub, err := fs.Sub(dist, "dist/client")
	if err != nil {
		return nil
	}
	if _, err := fs.Stat(sub, "_shell.html"); err != nil {
		return nil
	}
	return sub
}
