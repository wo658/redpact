package agent

import (
	"errors"
	"slices"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

func TestBuildSetup(t *testing.T) {
	settings := `{"sandbox":{"enabled":true,"failIfUnavailable":true,"allowUnsandboxedCommands":false,"autoAllowBashIfSandboxed":false,` +
		`"network":{"allowedDomains":[]},` +
		`"filesystem":{"denyWrite":["/work/repo/.git","/work/repo-merge-1"],"denyRead":["/Users/me/.ssh","/Users/me/.aws","/Users/me/.config/gh","/Users/me/.gnupg","/Users/me/.docker"]}},` +
		`"permissions":{"deny":["Read(~/.ssh/**)","Read(~/.aws/**)","Read(~/.config/gh/**)","Read(~/.gnupg/**)","Read(~/.docker/**)"]},` +
		`"disableAllHooks":true}`
	want := []string{
		"-p", "--output-format", "stream-json", "--verbose", "--permission-mode", "dontAsk", "--allowedTools",
		"Read", "Grep", "Glob", "Bash(git diff:*)", "Bash(git status:*)", "Bash(git log:*)", "Bash(git show:*)",
		"Bash(redpact guide:*)", "Bash(redpact setup scan:*)",
		"--disallowedTools", "WebFetch", "WebSearch", "Edit", "Write", "NotebookEdit",
		"--setting-sources", "",
		"--settings", settings,
		"--mcp-config", `{"mcpServers":{}}`, "--strict-mcp-config",
		"--session-id", session,
	}
	cmd, err := Build(Spec{Role: evidence.RoleSetup, Harness: evidence.HarnessClaude, Worktree: worktree, GitDir: gitDir, Home: home, Session: session})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if cmd.Name != "claude" || cmd.Dir != worktree || !slices.Equal(cmd.Args, want) {
		t.Fatalf("command = %q %q in %q, want\n%q", cmd.Name, cmd.Args, cmd.Dir, want)
	}
}

func TestBuildReadOnlyInMainWorktree(t *testing.T) {
	// A main worktree holds its Git folder; a read-only agent may work there
	// because the whole worktree is denied for writing.
	main := "/work/repo"
	for _, role := range []evidence.Role{evidence.RoleAsk, evidence.RoleSetup} {
		t.Run(string(role), func(t *testing.T) {
			if _, err := Build(Spec{Role: role, Harness: evidence.HarnessClaude, Worktree: main, GitDir: main + "/.git", Home: home}); err != nil {
				t.Fatalf("Build: %v", err)
			}
		})
	}
	if _, err := Build(Spec{Role: evidence.RoleMerge, Harness: evidence.HarnessClaude, Worktree: main, GitDir: main + "/.git", Home: home}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("merge agent in a main worktree: error = %v, want %v", err, ErrInvalid)
	}
}

func TestBuildRefusesSetupOnCodex(t *testing.T) {
	if _, err := Build(Spec{Role: evidence.RoleSetup, Harness: evidence.HarnessCodex, Worktree: worktree, GitDir: gitDir, Home: home}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Build error = %v, want %v", err, ErrUnsupported)
	}
}
