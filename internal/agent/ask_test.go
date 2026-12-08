package agent

import (
	"errors"
	"slices"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

const session = "0f8fad5b-d9cb-469f-a165-70867728950e"

func TestBuildAsk(t *testing.T) {
	settings := `{"sandbox":{"enabled":true,"failIfUnavailable":true,"allowUnsandboxedCommands":false,"autoAllowBashIfSandboxed":false,` +
		`"network":{"allowedDomains":[]},` +
		`"filesystem":{"denyWrite":["/work/repo/.git","/work/repo-merge-1"],"denyRead":["/Users/me/.ssh","/Users/me/.aws","/Users/me/.config/gh","/Users/me/.gnupg","/Users/me/.docker"]}},` +
		`"permissions":{"deny":["Read(~/.ssh/**)","Read(~/.aws/**)","Read(~/.config/gh/**)","Read(~/.gnupg/**)","Read(~/.docker/**)"]},` +
		`"disableAllHooks":true}`
	head := []string{
		"-p", "--output-format", "stream-json", "--verbose", "--permission-mode", "dontAsk", "--allowedTools",
		"Read", "Grep", "Glob", "Bash(git diff:*)", "Bash(git status:*)", "Bash(git log:*)", "Bash(git show:*)",
		"--disallowedTools", "WebFetch", "WebSearch", "Edit", "Write", "NotebookEdit",
		"--setting-sources", "",
		"--settings", settings,
		"--mcp-config", `{"mcpServers":{}}`, "--strict-mcp-config",
	}
	tests := []struct {
		name string
		spec Spec
		tail []string
	}{
		{name: "first question names its session", spec: Spec{Role: evidence.RoleAsk, Harness: evidence.Claude, Worktree: worktree, GitDir: gitDir, Home: home, Session: session}, tail: []string{"--session-id", session}},
		{name: "follow-up resumes it", spec: Spec{Role: evidence.RoleAsk, Harness: evidence.Claude, Worktree: worktree, GitDir: gitDir, Home: home, Session: session, Resume: true}, tail: []string{"--resume", session}},
		{name: "without a session", spec: Spec{Role: evidence.RoleAsk, Harness: evidence.Claude, Worktree: worktree, GitDir: gitDir, Home: home}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, err := Build(tt.spec)
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			want := append(slices.Clone(head), tt.tail...)
			if cmd.Name != "claude" || cmd.Dir != worktree || !slices.Equal(cmd.Args, want) {
				t.Fatalf("command = %q %q in %q, want\n%q", cmd.Name, cmd.Args, cmd.Dir, want)
			}
		})
	}
}

func TestBuildRefusesAsk(t *testing.T) {
	base := Spec{Role: evidence.RoleAsk, Harness: evidence.Claude, Worktree: worktree, GitDir: gitDir, Home: home, Session: session}
	tests := []struct {
		name   string
		change func(*Spec)
		want   error
	}{
		{name: "ask on codex", change: func(s *Spec) { s.Harness = evidence.Codex }, want: ErrUnsupported},
		{name: "ask with a socket", change: func(s *Spec) { s.Socket = socket }, want: ErrInvalid},
		{name: "session that is not a uuid", change: func(s *Spec) { s.Session = "--dangerously-skip-permissions" }, want: ErrInvalid},
		{name: "upper-case session", change: func(s *Spec) { s.Session = "0F8FAD5B-D9CB-469F-A165-70867728950E" }, want: ErrInvalid},
		{name: "resume without a session", change: func(s *Spec) { s.Session, s.Resume = "", true }, want: ErrInvalid},
		{name: "session on codex", change: func(s *Spec) { s.Role, s.Harness = evidence.RoleMerge, evidence.Codex }, want: ErrUnsupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := base
			tt.change(&s)
			if _, err := Build(s); !errors.Is(err, tt.want) {
				t.Fatalf("Build error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestNewSession(t *testing.T) {
	random := []byte{0x0f, 0x8f, 0xad, 0x5b, 0xd9, 0xcb, 0x46, 0x9f, 0xa1, 0x65, 0x70, 0x86, 0x77, 0x28, 0x95, 0x0e}
	got := NewSession(random)
	// Version 4 and the RFC 4122 variant are set whatever the random bytes.
	if got != "0f8fad5b-d9cb-469f-a165-70867728950e" {
		t.Fatalf("NewSession = %q", got)
	}
	if got := NewSession(make([]byte, 16)); got != "00000000-0000-4000-8000-000000000000" || !ValidSession(got) {
		t.Fatalf("NewSession(zeros) = %q", got)
	}
}
