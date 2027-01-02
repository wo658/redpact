package evidence

import "time"

// Role is the job Redpact starts an agent for.
type Role string

const (
	// RoleMerge fixes a merge worktree until the merged result passes.
	RoleMerge Role = "merge"
	// RoleAsk answers a person's question about a checkout and changes nothing.
	RoleAsk Role = "ask"
	// RoleSetup helps a person set a worktree up: it reads and proposes settings
	// and changes nothing.
	RoleSetup Role = "setup"
)

// Harness is the coding agent CLI.
type Harness string

const (
	HarnessClaude      Harness = "claude"
	HarnessCodex       Harness = "codex"
	HarnessAntigravity Harness = "agy"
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
	AgentStateRunning     AgentState = "running"
	AgentStateExited      AgentState = "exited"
	AgentStateFailed      AgentState = "failed"
	AgentStateCLIMissing  AgentState = "cli_missing"
	AgentStateNotSignedIn AgentState = "not_signed_in"
)

// AgentRecord is what Redpact keeps about one agent start, in
// agents/<id>/agent.json. It never holds the token.
type AgentRecord struct {
	ID        string     `json:"id"`
	Checkout  string     `json:"checkoutId"`
	Role      Role       `json:"role"`
	Harness   Harness    `json:"cli"`
	SignIn    SignIn     `json:"signIn"`
	State     AgentState `json:"state"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt" tstype:"string | null,required"`
	// ExitCode is nil while running and when the CLI never started.
	ExitCode *int `json:"exitCode" tstype:"number | null,required"`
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
	// ItemKindText is the agent's own text.
	ItemKindText ItemKind = "text"
	// ItemKindTool is a tool the agent used.
	ItemKindTool ItemKind = "tool"
	// ItemKindThinking says the agent was thinking; what it thought is left
	// out.
	ItemKindThinking ItemKind = "thinking"
	// ItemKindError is a result that is an error, such as running out of turns.
	ItemKindError ItemKind = "error"
	// ItemKindNote is a line that is not the CLI's JSON, such as Redpact saying
	// the CLI is missing.
	ItemKindNote ItemKind = "note"
)

// AgentItem is one thing an agent said or did, read from its output.
type AgentItem struct {
	Kind ItemKind `json:"kind"`
	// Tool names the tool of an ItemKindTool item.
	Tool string `json:"tool,omitempty"`
	// Text is the text, or for a tool the file, pattern or command it used.
	Text string `json:"text,omitempty"`
}
