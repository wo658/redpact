package evidence

import (
	"time"
)

// EventType names a runtime event.
type EventType string

const (
	RunQueued    EventType = "run.queued"
	RunStarted   EventType = "run.started"
	TestStarted  EventType = "test.started"
	TestLog      EventType = "test.log"
	TestFinished EventType = "test.finished"
	RunFinished  EventType = "run.finished"
	// ReportUpdated: a checkout's work report changed.
	ReportUpdated EventType = "report.updated"
	// MergeState: a checkout's delivery changed.
	MergeState EventType = "merge.state"
	// AgentStarted, AgentOutput and AgentFinished follow an agent Redpact
	// started.
	AgentStarted  EventType = "agent.started"
	AgentOutput   EventType = "agent.output"
	AgentFinished EventType = "agent.finished"
	// StackChanged: a project's running services changed; ProjectID names it.
	StackChanged EventType = "stack.changed"
	// DiagramUpdated: an agent handed in a project's architecture diagram;
	// ProjectID names it.
	DiagramUpdated EventType = "diagram.updated"
	// CheckoutChanged: git state of a checkout moved outside a run, such
	// as a commit, a branch switch or staged files; CheckoutID names it,
	// or none when a shared ref moved for a whole repository.
	CheckoutChanged EventType = "checkout.changed"
)

// Event is one runtime event; fields that do not apply to its type are
// left out.
type Event struct {
	Type       EventType `json:"type"`
	At         time.Time `json:"at"`
	RunID      string    `json:"runId,omitempty"`
	ReportID   string    `json:"reportId,omitempty"`
	ProjectID  string    `json:"projectId,omitempty"`
	CheckoutID string    `json:"checkoutId,omitempty"`
	Test       string    `json:"test,omitempty"`
	Command    string    `json:"command,omitempty"`
	Text       string    `json:"text,omitempty"`
	Result     string    `json:"result,omitempty"`
	Verdict    *Verdict  `json:"verdict,omitempty"`
	// State is the report state and Delivery the delivery of a merge.state
	// event.
	State    ReportState `json:"state,omitempty"`
	Delivery *Delivery   `json:"delivery,omitempty"`
	// AgentID names the agent of an agent event; Agent is its record on
	// start and finish, Items what it said or did.
	AgentID string       `json:"agentId,omitempty"`
	Agent   *AgentRecord `json:"agent,omitempty"`
	Items   []AgentItem  `json:"items,omitempty"`
}

// Checkout is one worktree Redpact has run tests in. Fields later
// milestones fill are null until then.
type Checkout struct {
	ID string `json:"id"`
	// ProjectID is the project whose service list names the checkout's
	// repository, or RepoID for a repository in no list.
	ProjectID string  `json:"projectId"`
	RepoID    string  `json:"repoId"`
	Repo      string  `json:"repo"`
	Path      string  `json:"path"`
	Branch    string  `json:"branch"`
	Base      *string `json:"base" tstype:"string | null,required"`
	Ahead     *int    `json:"ahead" tstype:"number | null,required"`
	Behind    *int    `json:"behind" tstype:"number | null,required"`
	LastRunID *string `json:"lastRunId" tstype:"string | null,required"`
	// LastFullRunID is the latest finished full run, the one Verdict comes
	// from.
	LastFullRunID *string    `json:"lastFullRunId" tstype:"string | null,required"`
	Verdict       *Verdict   `json:"verdict" tstype:"Verdict | null,required"`
	Report        *ReportRef `json:"report" tstype:"ReportRef | null,required"`
	// Delivery is the delivery that still stands. It is
	// worked out when the checkout is read and never cached.
	Delivery      *Delivery `json:"delivery,omitempty"`
	QueuePosition *int      `json:"queuePosition" tstype:"number | null,required"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// ReportState is where a report is between the agent and the person.
type ReportState string

// Report states. The last four repeat a stored delivery that still stands.
const (
	ReportStateDraft       ReportState = "draft"
	ReportStateReview      ReportState = "review"
	ReportStateMerging     ReportState = "merging"
	ReportStateMerged      ReportState = "merged"
	ReportStateMergeFailed ReportState = "merge_failed"
	ReportStatePROpen      ReportState = "pr_open"
)

// ReportRef points at a checkout's work report once a summary was submitted.
type ReportRef struct {
	// Internal grouping keys for merged worktrees that Git can no longer describe.
	ArchivedRepoID    string      `json:"-"`
	ArchivedProjectID string      `json:"-"`
	ArchivedBranch    string      `json:"-"`
	ID                string      `json:"id"`
	State             ReportState `json:"state"`
	SubmittedAt       time.Time   `json:"submittedAt"`
	// OpenRequests counts change requests no summary answered yet; a
	// draft with some waits on the agent, not on a first summary.
	OpenRequests int `json:"openRequests,omitempty"`
}
