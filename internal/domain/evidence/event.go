package evidence

import (
	"time"

	"github.com/wo658/redpact/internal/domain/agent"
)

// EventType names an event of decision 0003.
type EventType string

const (
	RunQueued    EventType = "run.queued"
	RunStarted   EventType = "run.started"
	TestStarted  EventType = "test.started"
	TestLog      EventType = "test.log"
	TestFinished EventType = "test.finished"
	RunFinished  EventType = "run.finished"
	// ReportUpdated: a checkout's work report changed (decision 0014).
	ReportUpdated EventType = "report.updated"
	// MergeState: a checkout's delivery changed (decision 0015).
	MergeState EventType = "merge.state"
	// AgentStarted, AgentOutput and AgentFinished follow an agent Redpact
	// started (decision 0018).
	AgentStarted  EventType = "agent.started"
	AgentOutput   EventType = "agent.output"
	AgentFinished EventType = "agent.finished"
	// StackChanged: a project's running services changed (decision 0008,
	// API); ProjectID names it.
	StackChanged EventType = "stack.changed"
	// DiagramUpdated: an agent handed in a project's architecture diagram
	// (decision 0022); ProjectID names it.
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
	State    string    `json:"state,omitempty"`
	Delivery *Delivery `json:"delivery,omitempty"`
	// AgentID names the agent of an agent event; Agent is its record on
	// start and finish, Items what it said or did.
	AgentID string        `json:"agentId,omitempty"`
	Agent   *agent.Record `json:"agent,omitempty"`
	Items   []agent.Item  `json:"items,omitempty"`
}

// Checkout is one worktree Redpact has run tests in. Fields later
// milestones fill are null until then.
type Checkout struct {
	ID string `json:"id"`
	// ProjectID is the project whose service list names the checkout's
	// repository, or RepoID for a repository in no list (decision 0019).
	ProjectID string  `json:"projectId"`
	RepoID    string  `json:"repoId"`
	Repo      string  `json:"repo"`
	Path      string  `json:"path"`
	Branch    string  `json:"branch"`
	Base      *string `json:"base"`
	Ahead     *int    `json:"ahead"`
	Behind    *int    `json:"behind"`
	LastRunID *string `json:"lastRunId"`
	// LastFullRunID is the latest finished full run, the one Verdict comes
	// from (decision 0016).
	LastFullRunID *string    `json:"lastFullRunId"`
	Verdict       *Verdict   `json:"verdict"`
	Report        *ReportRef `json:"report"`
	// Delivery is the delivery that still stands (decision 0015). It is
	// worked out when the checkout is read and never cached.
	Delivery      *Delivery `json:"delivery,omitempty"`
	QueuePosition *int      `json:"queuePosition"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// ReportRef points at a checkout's work report once a summary was submitted
// (decision 0014).
type ReportRef struct {
	ID          string    `json:"id"`
	State       string    `json:"state"`
	SubmittedAt time.Time `json:"submittedAt"`
	// OpenRequests counts change requests no summary answered yet; a
	// draft with some waits on the agent, not on a first summary.
	OpenRequests int `json:"openRequests,omitempty"`
}
