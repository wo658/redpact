package evidence

import "time"

// AgentRole is the job Redpact starts an agent for.
type AgentRole string

const (
	// RoleMerge fixes a merge worktree until the merged result passes.
	RoleMerge AgentRole = "merge"
	// RoleInfra fixes the shared dependency stack definition.
	RoleInfra AgentRole = "infra"
	// RoleAsk answers a person's question about a checkout and changes nothing.
	RoleAsk AgentRole = "ask"
	// RoleSetup helps a person set a worktree up: it reads and proposes settings
	// and changes nothing.
	RoleSetup AgentRole = "setup"
)

// Harness is the coding agent CLI.
type Harness string

const (
	Claude Harness = "claude"
	Codex  Harness = "codex"
)

// SignIn is how an agent's CLI signs in to its model.
type SignIn string

const (
	// SignInLogin is the login the user made with the CLI itself.
	SignInLogin SignIn = "login"
	// SignInToken is a stored token from `claude setup-token`.
	SignInToken SignIn = "token"
)

// AgentState is where an agent start stands.
type AgentState string

const (
	AgentRunning     AgentState = "running"
	AgentExited      AgentState = "exited"
	AgentFailed      AgentState = "failed"
	AgentCLIMissing  AgentState = "cli_missing"
	AgentNotSignedIn AgentState = "not_signed_in"
)

// AgentRecord is what Redpact keeps about one agent start, in
// agents/<id>/agent.json. It never holds the token.
type AgentRecord struct {
	ID        string     `json:"id"`
	Checkout  string     `json:"checkoutId"`
	Role      AgentRole  `json:"role"`
	Harness   Harness    `json:"cli"`
	SignIn    SignIn     `json:"signIn"`
	State     AgentState `json:"state"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt"`
	// ExitCode is nil while running and when the CLI never started.
	ExitCode *int `json:"exitCode"`
	// Session is the CLI session an ask agent works in, Message the
	// person's question and ReportVersion the work report version under
	// review; all empty for other roles.
	Session       string `json:"session,omitempty"`
	Message       string `json:"message,omitempty"`
	ReportVersion int    `json:"reportVersion,omitempty"`
}

// ItemKind is what an output item holds.
type ItemKind string

const (
	// KindText is the agent's own text.
	KindText ItemKind = "text"
	// KindTool is a tool the agent used.
	KindTool ItemKind = "tool"
	// KindError is a result that is an error, such as running out of turns.
	KindError ItemKind = "error"
	// KindNote is a line that is not the CLI's JSON, such as Redpact saying
	// the CLI is missing.
	KindNote ItemKind = "note"
)

// AgentItem is one thing an agent said or did, read from its output.
type AgentItem struct {
	Kind ItemKind `json:"kind"`
	// Tool names the tool of a KindTool item.
	Tool string `json:"tool,omitempty"`
	// Text is the text, or for a tool the file, pattern or command it used.
	Text string `json:"text,omitempty"`
}
