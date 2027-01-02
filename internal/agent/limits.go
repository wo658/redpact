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
)

// Roles are the roles Redpact starts agents for.
var Roles = []evidence.Role{evidence.RoleMerge, evidence.RoleAsk, evidence.RoleSetup}

// Limits are what an agent of one role may do on Claude Code. Build passes
// exactly these to the CLI; no setting widens them.
type Limits struct {
	Role   evidence.Role `json:"role"`
	Writes Writes        `json:"writes"`
	// Tools are the tools allowed without asking; every other tool is
	// refused.
	Tools []string `json:"tools"`
	// Denied are tools refused by name as well.
	Denied  []string `json:"denied"`
	Network Network  `json:"network"`
}

// LimitsOf returns the limits of an agent of role on Claude Code.
func LimitsOf(role evidence.Role) Limits {
	return LimitsFor(evidence.HarnessClaude, role)
}

// LimitsFor returns the limits Build passes to h for an agent of role.
func LimitsFor(h evidence.Harness, role evidence.Role) Limits {
	switch h {
	case evidence.HarnessCodex:
		l := Limits{
			Role:    role,
			Writes:  WritesWorktree,
			Tools:   []string{"sandbox(workspace-write)"},
			Denied:  []string{"network"},
			Network: NetworkNone,
		}
		if role == evidence.RoleAsk || role == evidence.RoleSetup {
			l.Writes = WritesNothing
			l.Tools = []string{"sandbox(read-only)"}
			l.Denied = []string{"writes", "network"}
		}
		return l
	case evidence.HarnessAntigravity:
		l := Limits{
			Role:    role,
			Writes:  WritesWorktree,
			Tools:   []string{"write_file(worktree)", "command(git diff)", "command(git status)", "command(git log)", "command(git show)"},
			Denied:  []string{"read_url(*)", "execute_url(*)", "download_url(*)", "mcp(*)"},
			Network: NetworkNone,
		}
		if role == evidence.RoleAsk || role == evidence.RoleSetup {
			l.Writes = WritesNothing
			l.Tools = []string{"command(git diff)", "command(git status)", "command(git log)", "command(git show)"}
			l.Denied = append(l.Denied, "write_file(*)")
			if role == evidence.RoleSetup {
				l.Tools = append(l.Tools, "command(redpact context)", "command(redpact setup scan)")
			}
		}
		return l
	}
	l := Limits{
		Role:    role,
		Writes:  WritesWorktree,
		Tools:   append([]string{"Read", "Grep", "Glob", "Edit", "Write"}, gitReads...),
		Denied:  []string{"WebFetch", "WebSearch"},
		Network: NetworkNone,
	}
	switch role {
	case evidence.RoleMerge:
		l.Tools = append(l.Tools, mergeSkills...)
	case evidence.RoleAsk, evidence.RoleSetup:
		l.Writes = WritesNothing
		l.Tools = append([]string{"Read", "Grep", "Glob"}, gitReads...)
		// Denied as well as left out, in case a later CLI allows file
		// tools by default.
		l.Denied = append(l.Denied, "Edit", "Write", "NotebookEdit")
		if role == evidence.RoleSetup {
			l.Tools = append(l.Tools, setupReads...)
		}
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
