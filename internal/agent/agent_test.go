package agent

import (
	"errors"
	"slices"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

const (
	worktree = "/work/repo-merge-1"
	gitDir   = "/work/repo/.git"
	home     = "/Users/me"
	socket   = "/Users/me/.redpact/redpact.sock"
)

func TestBuildClaude(t *testing.T) {
	readOnlyTools := []string{
		"Read", "Grep", "Glob", "Edit", "Write",
		"Bash(git diff:*)", "Bash(git status:*)", "Bash(git log:*)", "Bash(git show:*)",
	}
	tests := []struct {
		name         string
		spec         Spec
		wantTools    []string
		wantSettings string
		wantModel    bool
	}{
		{
			name:      "merge agent gets git reads and no socket",
			spec:      Spec{Role: evidence.RoleMerge, Harness: evidence.Claude, Worktree: worktree, GitDir: gitDir, Home: home},
			wantTools: readOnlyTools,
			wantSettings: `{"sandbox":{"enabled":true,"failIfUnavailable":true,"allowUnsandboxedCommands":false,"autoAllowBashIfSandboxed":false,` +
				`"network":{"allowedDomains":[]},` +
				`"filesystem":{"denyWrite":["/work/repo/.git"],"denyRead":["/Users/me/.ssh","/Users/me/.aws","/Users/me/.config/gh","/Users/me/.gnupg","/Users/me/.docker"]}},` +
				`"permissions":{"deny":["Read(~/.ssh/**)","Read(~/.aws/**)","Read(~/.config/gh/**)","Read(~/.gnupg/**)","Read(~/.docker/**)"]},` +
				`"disableAllHooks":true}`,
		},
		{
			name:      "infra agent may reach the daemon socket and run stack check",
			spec:      Spec{Role: evidence.RoleInfra, Harness: evidence.Claude, Worktree: worktree, GitDir: gitDir, Home: home, DataDir: "/Users/me/.redpact", Socket: socket, Model: "sonnet"},
			wantTools: append(slices.Clone(readOnlyTools), "Bash(redpact stack check:*)"),
			wantSettings: `{"sandbox":{"enabled":true,"failIfUnavailable":true,"allowUnsandboxedCommands":false,"autoAllowBashIfSandboxed":false,` +
				`"network":{"allowedDomains":[],"allowUnixSockets":["/Users/me/.redpact/redpact.sock"]},` +
				`"filesystem":{"denyWrite":["/work/repo/.git"],"denyRead":["/Users/me/.ssh","/Users/me/.aws","/Users/me/.config/gh","/Users/me/.gnupg","/Users/me/.docker","/Users/me/.redpact"]}},` +
				`"permissions":{"deny":["Read(~/.ssh/**)","Read(~/.aws/**)","Read(~/.config/gh/**)","Read(~/.gnupg/**)","Read(~/.docker/**)","Read(//Users/me/.redpact/**)"]},` +
				`"disableAllHooks":true}`,
			wantModel: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, err := Build(tt.spec)
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			if cmd.Name != "claude" || cmd.Dir != worktree {
				t.Fatalf("name, dir = %q, %q", cmd.Name, cmd.Dir)
			}
			want := []string{"-p", "--output-format", "stream-json", "--verbose", "--permission-mode", "dontAsk", "--allowedTools"}
			want = append(want, tt.wantTools...)
			want = append(want,
				"--disallowedTools", "WebFetch", "WebSearch",
				"--setting-sources", "",
				"--settings", tt.wantSettings,
				"--mcp-config", `{"mcpServers":{}}`, "--strict-mcp-config",
			)
			if tt.wantModel {
				want = append(want, "--model", "sonnet")
			}
			if !slices.Equal(cmd.Args, want) {
				t.Fatalf("args =\n%q\nwant\n%q", cmd.Args, want)
			}
		})
	}
}

func TestBuildCodex(t *testing.T) {
	cmd, err := Build(Spec{Role: evidence.RoleMerge, Harness: evidence.Codex, Worktree: worktree, GitDir: gitDir, Home: home, Model: "gpt-5.6-sol"})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	want := []string{
		"exec", "--json", "--sandbox", "workspace-write", "--ignore-user-config",
		"-c", "sandbox_workspace_write.network_access=false",
		"-c", "sandbox_workspace_write.exclude_slash_tmp=true",
		"-c", `approval_policy="never"`,
		"-C", worktree,
		"--model", "gpt-5.6-sol",
		"-",
	}
	if cmd.Name != "codex" || cmd.Dir != worktree || !slices.Equal(cmd.Args, want) {
		t.Fatalf("command = %q %q in %q, want %q", cmd.Name, cmd.Args, cmd.Dir, want)
	}
}

func TestBuildRefuses(t *testing.T) {
	base := Spec{Role: evidence.RoleMerge, Harness: evidence.Claude, Worktree: worktree, GitDir: gitDir, Home: home}
	tests := []struct {
		name   string
		change func(*Spec)
		want   error
	}{
		{name: "unknown role", change: func(s *Spec) { s.Role = "deploy" }, want: ErrUnsupported},
		{name: "unknown harness", change: func(s *Spec) { s.Harness = "aider" }, want: ErrUnsupported},
		{name: "relative worktree", change: func(s *Spec) { s.Worktree = "repo" }, want: ErrInvalid},
		{name: "missing git dir", change: func(s *Spec) { s.GitDir = "" }, want: ErrInvalid},
		{name: "git dir inside the worktree", change: func(s *Spec) { s.GitDir = worktree + "/.git" }, want: ErrInvalid},
		{name: "claude without home", change: func(s *Spec) { s.Home = "" }, want: ErrInvalid},
		{name: "relative data folder", change: func(s *Spec) { s.DataDir = ".redpact" }, want: ErrInvalid},
		{name: "merge agent with a socket", change: func(s *Spec) { s.Socket = socket }, want: ErrInvalid},
		{name: "infra agent without a socket", change: func(s *Spec) { s.Role = evidence.RoleInfra }, want: ErrInvalid},
		{name: "infra agent on codex", change: func(s *Spec) { s.Role, s.Harness, s.Socket = evidence.RoleInfra, evidence.Codex, socket }, want: ErrUnsupported},
		{name: "model that looks like a flag", change: func(s *Spec) { s.Model = "--dangerously-skip-permissions" }, want: ErrInvalid},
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

func TestEnv(t *testing.T) {
	in := []string{
		"PATH=/usr/bin", "HOME=/Users/me", "LANG=en_US.UTF-8",
		"SSH_AUTH_SOCK=/tmp/agent.sock", "GH_TOKEN=x", "AWS_SECRET_ACCESS_KEY=y", "ANTHROPIC_API_KEY=z",
		"OPENAI_API_KEY=o", "CLAUDE_CODE_OAUTH_TOKEN=from-the-shell",
		"CODEX_HOME=/Users/me/.codex", "CLAUDE_CONFIG_DIR=/Users/me/.claude",
		"GIT_DIR=/elsewhere/.git", "GIT_OPTIONAL_LOCKS=1",
	}
	base := []string{
		"PATH=/usr/bin", "HOME=/Users/me", "LANG=en_US.UTF-8",
		"CODEX_HOME=/Users/me/.codex", "CLAUDE_CONFIG_DIR=/Users/me/.claude",
		"GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0",
	}
	tests := []struct {
		name    string
		harness evidence.Harness
		token   string
		want    []string
	}{
		{name: "claude with its login", harness: evidence.Claude, want: base},
		{name: "claude with a stored token", harness: evidence.Claude, token: "sk-ant-oat01-t", want: []string{
			"PATH=/usr/bin", "HOME=/Users/me", "LANG=en_US.UTF-8",
			"CODEX_HOME=/Users/me/.codex", "CLAUDE_CONFIG_DIR=/Users/me/.claude",
			"CLAUDE_CODE_OAUTH_TOKEN=sk-ant-oat01-t", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0",
		}},
		{name: "codex never gets the claude token", harness: evidence.Codex, token: "sk-ant-oat01-t", want: base},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Env(in, tt.harness, tt.token); !slices.Equal(got, tt.want) {
				t.Fatalf("Env =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestSignInOf(t *testing.T) {
	tests := []struct {
		harness evidence.Harness
		token   string
		want    evidence.SignIn
	}{
		{evidence.Claude, "", evidence.SignInLogin},
		{evidence.Claude, "t", evidence.SignInToken},
		{evidence.Codex, "t", evidence.SignInLogin},
	}
	for _, tt := range tests {
		if got := SignInOf(tt.harness, tt.token); got != tt.want {
			t.Errorf("SignInOf(%s, %q) = %s, want %s", tt.harness, tt.token, got, tt.want)
		}
	}
}

func TestJudge(t *testing.T) {
	tests := []struct {
		name string
		exit Exit
		want evidence.AgentState
	}{
		{name: "exit 0", exit: Exit{Started: true}, want: evidence.AgentExited},
		{name: "not started", exit: Exit{}, want: evidence.AgentCLIMissing},
		{name: "non-zero exit", exit: Exit{Started: true, Code: 1, Tail: []byte("conflict left in a.go")}, want: evidence.AgentFailed},
		{name: "timed out", exit: Exit{Started: true, Code: -1, Stopped: true, Tail: []byte("Please run /login")}, want: evidence.AgentFailed},
		{name: "claude asks to log in", exit: Exit{Started: true, Code: 1, Tail: []byte(`{"type":"result","is_error":true,"result":"Invalid API key · Please run /login"}`)}, want: evidence.AgentNotSignedIn},
		{name: "claude token expired", exit: Exit{Started: true, Code: 1, Tail: []byte("OAuth token has expired. Please obtain a new token")}, want: evidence.AgentNotSignedIn},
		{name: "not logged in", exit: Exit{Started: true, Code: 1, Tail: []byte("Not logged in")}, want: evidence.AgentNotSignedIn},
		{name: "login text but exit 0", exit: Exit{Started: true, Tail: []byte("Please run /login")}, want: evidence.AgentExited},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Judge(tt.exit); got != tt.want {
				t.Fatalf("Judge = %s, want %s", got, tt.want)
			}
		})
	}
}
