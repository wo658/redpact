// Package skills holds the agent skills that ship inside the redpact binary.
package skills

import (
	"embed"
	"io/fs"
)

// Paths of the skill files inside FS.
const (
	// GuidePath is the full guide that `redpact guide` prints.
	GuidePath = "redpact/SKILL.md"
	// SetupPath is the guide to setting repositories and projects up that
	// `redpact guide setup` prints.
	SetupPath = "setup/SKILL.md"
	// ConnectorPath is the short skill `redpact skills install` writes; it
	// only points agents at `redpact guide`.
	ConnectorPath = "connector/SKILL.md"
	// ReportPath is the guide to making a work report's page, the way
	// Claude makes an artifact, that `redpact guide report` prints.
	ReportPath = "report/SKILL.md"
)

//go:embed redpact connector setup report
var files embed.FS

// FS returns the embedded skill files.
func FS() fs.FS {
	return files
}
