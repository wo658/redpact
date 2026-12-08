package agent

import "github.com/wo658/redpact/internal/evidence"

// Writes is what an agent may change.
type Writes string

const (
	// WritesWorktree is the agent's own worktree; Redpact does every Git
	// write.
	WritesWorktree Writes = "worktree"
	// WritesNothing is an agent that only reads.
	WritesNothing Writes = "nothing"
)

// Network is what an agent may reach.
type Network string

const (
	NetworkNone Network = "none"
	// NetworkSocket is the Redpact daemon's Unix socket only.
	NetworkSocket Network = "socket"
)

// Roles are the roles Redpact starts agents for.
var Roles = []evidence.AgentRole{evidence.RoleMerge, evidence.RoleInfra, evidence.RoleAsk, evidence.RoleSetup}

// Limits are what an agent of one role may do on Claude Code. Build passes
// exactly these to the CLI; no setting widens them.
type Limits struct {
	Role   evidence.AgentRole `json:"role"`
	Writes Writes             `json:"writes"`
	// Tools are the tools allowed without asking; every other tool is
	// refused.
	Tools []string `json:"tools"`
	// Denied are tools refused by name as well.
	Denied  []string `json:"denied"`
	Network Network  `json:"network"`
}

// LimitsOf returns the limits of an agent of role.
func LimitsOf(role evidence.AgentRole) Limits {
	l := Limits{
		Role:    role,
		Writes:  WritesWorktree,
		Tools:   append([]string{"Read", "Grep", "Glob", "Edit", "Write"}, gitReads...),
		Denied:  []string{"WebFetch", "WebSearch"},
		Network: NetworkNone,
	}
	switch role {
	case evidence.RoleAsk, evidence.RoleSetup:
		l.Writes = WritesNothing
		l.Tools = append([]string{"Read", "Grep", "Glob"}, gitReads...)
		// Denied as well as left out, in case a later CLI allows file
		// tools by default.
		l.Denied = append(l.Denied, "Edit", "Write", "NotebookEdit")
		if role == evidence.RoleSetup {
			l.Tools = append(l.Tools, setupReads...)
		}
	case evidence.RoleInfra:
		l.Tools = append(l.Tools, "Bash(redpact stack check:*)")
		l.Network = NetworkSocket
	}
	return l
}

// Unreadable returns the home folders no agent may read, as ~/ paths.
// Redpact's data folder is unreadable too.
func Unreadable() []string {
	out := make([]string, len(secretDirs))
	for i, d := range secretDirs {
		out[i] = "~/" + d
	}
	return out
}
