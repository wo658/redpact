// Package guide holds the manual `redpact guide` prints. It lives only in
// the binary, so an agent always reads the instructions of the redpact it is
// about to call; the skill coding agents install only points them here.
package guide

import (
	"embed"
	"io/fs"
)

// Paths of the manual's parts inside FS.
const (
	// MainPath is the full guide that `redpact guide` prints.
	MainPath = "guide.md"
	// SetupPath is the guide to setting repositories and projects up that
	// `redpact guide setup` prints.
	SetupPath = "setup.md"
	// ReportPath is the guide to making a work report's page, the way
	// Claude makes an artifact, that `redpact guide report` prints.
	ReportPath = "report.md"
)

//go:embed guide.md setup.md report.md
var files embed.FS

// FS returns the embedded manual.
func FS() fs.FS {
	return files
}
