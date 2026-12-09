package api

import (
	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/diagram"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/setup"
)

// This file holds the answers of routes whose shape no other package owns.
// tygo generates web/src/api/generated/api.ts from it, so the web UI reads
// the same types the handlers write.

// Problem is why a request could not be done. Its shape is the error every
// API answer and command output carries.
type Problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ErrorBody is the body of every refused request.
type ErrorBody struct {
	Error Problem `json:"error"`
}

// Health answers GET /api/v1/runtime.
type Health struct {
	Version string `json:"version"`
}

// CheckoutView is a checkout with the explorations `redpact explore`
// recorded in it.
type CheckoutView struct {
	evidence.Checkout `tstype:",extends"`
	Explorations      []evidence.Exploration `json:"explorations,omitempty"`
}

// DeliveryOptions says which ways of delivering a worktree's work the web UI
// can offer; How is the one the settings pick first.
type DeliveryOptions struct {
	How evidence.How `json:"how"`
	PR  PROption     `json:"pr"`
}

// PROption says whether a pull request can be opened, and on which remote.
type PROption struct {
	Available bool `json:"available"`
	// Reason says why not, when it cannot.
	Reason string `json:"reason"`
	// Remote is origin's URL, shown before the first push.
	Remote string `json:"remote"`
}

// SkillsOverview lists the connector skill's install places per agent.
type SkillsOverview struct {
	Agents []setup.Group `json:"agents"`
}

// SkillInstallRequest asks to install the connector skill for one target;
// Repo is a repository id, required in repo scope.
type SkillInstallRequest struct {
	Target setup.Target `json:"target"`
	Scope  setup.Scope  `json:"scope"`
	Repo   string       `json:"repo,omitempty"`
}

// SkillInstall is the answer to installing the connector skill.
type SkillInstall struct {
	Target setup.Target          `json:"target"`
	Scope  setup.Scope           `json:"scope"`
	Repo   string                `json:"repo,omitempty"`
	Path   string                `json:"path"`
	Action setup.ConnectorAction `json:"action"`
}

// DiagramView is a diagram's record and where its page is served.
type DiagramView struct {
	diagram.Diagram `tstype:",extends"`
	// URL changes with every new page, so a frame showing it reloads.
	URL string `json:"url"`
}

// LimitsView is the fixed permissions matrix, read from what agent.Build
// passes to the CLI.
type LimitsView struct {
	Harness        evidence.Harness `json:"harness"`
	TimeoutMinutes int              `json:"timeoutMinutes"`
	// Unreadable are home folders no agent may read.
	Unreadable []string `json:"unreadable"`
	// DataFolderUnreadable: Redpact's data folder is unreadable as well.
	DataFolderUnreadable bool           `json:"dataFolderUnreadable"`
	Roles                []agent.Limits `json:"roles"`
}
