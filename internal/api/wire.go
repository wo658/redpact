package api

import (
	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/checkout"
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

// BaseAppOutput is the answer to reading, starting or stopping a
// repository's base branch app. The runtime sends it and `redpact app`
// prints it as it is.
type BaseAppOutput struct {
	OK    bool              `json:"ok"`
	App   *checkout.BaseApp `json:"app,omitempty"`
	Error *Problem          `json:"error,omitempty"`
}

// WorktreeAppOutput is the answer to reading, starting or stopping the app
// a worktree's own files run.
type WorktreeAppOutput struct {
	OK    bool                  `json:"ok"`
	App   *checkout.WorktreeApp `json:"app,omitempty"`
	Error *Problem              `json:"error,omitempty"`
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

// SkillsOverview lists where the entry skill is per agent and how to install it.
type SkillsOverview struct {
	Agents []setup.Group `json:"agents"`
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

// ServicesView is the services a worktree's session keeps between runs.
type ServicesView struct {
	// Services maps each running one to its ports, container port to host
	// address.
	Services map[string]map[int]string `json:"services,omitempty"`
	// StoppedServices names those stopped with their data.
	StoppedServices []string `json:"stoppedServices,omitempty"`
}

// StatusOutput is what `redpact status` prints, as it is.
type StatusOutput struct {
	OK           bool            `json:"ok"`
	Worktree     string          `json:"worktree,omitempty"`
	Settings     *StatusSettings `json:"settings,omitempty"`
	ServicesView `tstype:",extends"`
	// Report is set once a report is stored for the worktree.
	Report *StatusReport `json:"report,omitempty"`
	Error  *Problem      `json:"error,omitempty"`
}

// StatusAnswer is what the runtime answers a checkout's status with: the
// output `redpact status` prints, and a warning it writes to stderr.
type StatusAnswer struct {
	StatusOutput `tstype:",extends"`
	// Warning says what the output could not tell, such as why the
	// session's services could not be listed.
	Warning string `json:"warning,omitempty"`
}

// StatusSettings is what status says of the worktree's settings file.
type StatusSettings struct {
	Found    bool     `json:"found"`
	Valid    bool     `json:"valid"`
	Tests    []string `json:"tests"`
	Warnings []string `json:"warnings"`
}

// StatusReport is what `redpact status` prints about a stored report.
type StatusReport struct {
	State   evidence.ReportState `json:"state"`
	Version int                  `json:"version"`
	// ChangeRequests holds the open requests' bodies; never null.
	ChangeRequests []string `json:"changeRequests"`
	// Delivery is the delivery that still stands; nil when there is none.
	Delivery *evidence.Delivery `json:"delivery,omitempty"`
}

// LocalValueList names a repository's local values, sorted, after a list
// request or a change.
type LocalValueList struct {
	OK    bool     `json:"ok"`
	Repo  string   `json:"repo"`
	Names []string `json:"names"`
	// Hints is the end of each value by its name, empty for a value too
	// short to show any of.
	Hints map[string]string `json:"hints"`
}

// LocalValue is one local value in full.
type LocalValue struct {
	OK    bool   `json:"ok"`
	Name  string `json:"name"`
	Value string `json:"value"`
}
