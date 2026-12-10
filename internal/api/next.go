package api

// This file holds the types of next alone, so the web's types are
// generated from it; steps.go decides what next says.

// Next is what an agent does after an answer: the command it runs next,
// when one is, and the section of the manual that says how to act on the
// answer. An answer holds facts; the rules live in the manual alone, so
// the two cannot say different things.
type Next struct {
	Command string `json:"command,omitempty"`
	// Guide names a section of `redpact guide`, or of `redpact guide
	// setup` when it starts with "setup: ".
	Guide string `json:"guide"`
}

// ReportSettings is how the repository asks for work reports, defaults
// filled in. An answer whose next submits a report carries it, so the
// agent has it at the moment it writes one.
type ReportSettings struct {
	// Language is a BCP 47 tag; empty leaves it to the agent.
	Language string `json:"language,omitempty"`
	// Format is html, markdown or any.
	Format string `json:"format"`
	// Style is the repository's style file for report pages, if any.
	Style string `json:"style,omitempty"`
}
