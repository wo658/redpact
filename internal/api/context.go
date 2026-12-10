package api

import "github.com/wo658/redpact/internal/config"

// Contract is the version of the answers' shape. It changes when a command,
// a field or an error code an agent relies on changes, and the entry skill
// names the contract it was written for: an agent compares the two to tell
// whether the CLI or the skill is the older one.
const Contract = 1

// ContextOutput is what `redpact context` prints: the facts an agent needs
// before its first command. It is read in the CLI's process, without a
// runtime, so it answers even when none can start.
type ContextOutput struct {
	OK       bool   `json:"ok"`
	Version  string `json:"version"`
	Contract int    `json:"contract"`
	// Report is how work reports are written in this worktree.
	Report ReportSettings `json:"report"`
	// Instructions are the person's own instructions for this machine and
	// repository; empty when there are none.
	Instructions string `json:"instructions,omitempty"`
}

// ReportSettings is how the repository asks for work reports, defaults
// filled in: `redpact context` prints it, and a summary refused for its
// format repeats it.
type ReportSettings struct {
	// Language is a BCP 47 tag; empty leaves it to the agent.
	Language string `json:"language,omitempty"`
	// Format is html, markdown or any.
	Format string `json:"format"`
	// Style is the repository's style file for report pages, if any.
	Style string `json:"style,omitempty"`
}

// ReportSettingsOf is style as an answer tells it.
func ReportSettingsOf(style config.Report) ReportSettings {
	s := style.Over(config.Report{})
	return ReportSettings{Language: s.Language, Format: s.Format, Style: s.Style}
}
