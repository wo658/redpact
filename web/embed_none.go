//go:build !webdist

// Package web holds the built web UI (decision 0006).
package web

import (
	"embed"
	"io/fs"
)

// none is an empty file system for builds without the web UI.
var none embed.FS

// FS returns the built web UI; this build has none (decision 0006).
func FS() fs.FS { return none }
