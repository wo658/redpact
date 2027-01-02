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
)

func TestBuildClaude(t *testing.T) {
	readOnlyTools := []string{
		"Read", "Grep", "Glob", "Edit", "Write",
		"Bash(git diff:*)", "Bash(git status:*)", "Bash(git log:*)", "Bash(git show:*)",
		"Skill(redpact-merge:resolve-conflicts)", "Skill(redpact-merge:repair-tests)",
	}
	tests := []struct {
		name         string
		spec         Spec
		wantTools    []string
		wantSettings string
	}{
		{
			name:      "merge agent gets git reads",
			spec:      Spec{Role: evidence.RoleMerge, Harness: evidence.HarnessClaude, Worktree: worktree, GitDir: gitDir, Home: home},
			wantTools: readOnlyTools,
			wantSettings: `{"sandbox":{"enabled":true,"failIfUnavailable":true,"allowUnsandboxedCommands":false,"autoAllowBashIfSandboxed":false,` +
				`"network":{"allowedDomains":[]},` +
				`"filesystem":{"denyWrite":["/work/repo/.git"],"denyRead":["/Users/me/.ssh","/Users/me/.aws","/Users/me/.config/gh","/Users/me/.gnupg","/Users/me/.docker"]}},` +
				`"permissions":{"deny":["Read(~/.ssh/**)","Read(~/.aws/**)","Read(~/.config/gh/**)","Read(~/.gnupg/**)","Read(~/.docker/**)"]},` +
				`"disableAllHooks":true}`,
		},
		{
			name:      "an agent may not read the data folder",
			spec:      Spec{Role: evidence.RoleMerge, Harness: evidence.HarnessClaude, Worktree: worktree, GitDir: gitDir, Home: home, DataDir: "/Users/me/.redpact"},
			wantTools: readOnlyTools,
			wantSettings: `{"sandbox":{"enabled":true,"failIfUnavailable":true,"allowUnsandboxedCommands":false,"autoAllowBashIfSandboxed":false,` +
				`"network":{"allowedDomains":[]},` +
				`"filesystem":{"denyWrite":["/work/repo/.git"],"denyRead":["/Users/me/.ssh","/Users/me/.aws","/Users/me/.config/gh","/Users/me/.gnupg","/Users/me/.docker","/Users/me/.redpact"]}},` +
				`"permissions":{"deny":["Read(~/.ssh/**)","Read(~/.aws/**)","Read(~/.config/gh/**)","Read(~/.gnupg/**)","Read(~/.docker/**)","Read(//Users/me/.redpact/**)"]},` +
				`"disableAllHooks":true}`,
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
			if !slices.Equal(cmd.Args, want) {
				t.Fatalf("args =\n%q\nwant\n%q", cmd.Args, want)
			}
		})
	}
}

func TestBuildCodex(t *testing.T) {
	tests := []struct {
		name string
		spec Spec
		want []string
	}{
		{
			name: "merge writes its worktree",
			spec: Spec{Role: evidence.RoleMerge, Harness: evidence.HarnessCodex, Worktree: worktree, GitDir: gitDir, Home: home},
			want: []string{
				"exec", "--json", "--sandbox", "workspace-write", "--ignore-user-config",
				"-c", "sandbox_workspace_write.network_access=false",
				"-c", "sandbox_workspace_write.exclude_slash_tmp=true",
				"-c", `approval_policy="never"`,
				"-C", worktree,
				"-",
			},
		},
		{
			name: "ask is read-only",
			spec: Spec{Role: evidence.RoleAsk, Harness: evidence.HarnessCodex, Worktree: worktree, GitDir: gitDir, Home: home},
			want: []string{
				"exec", "--json", "--sandbox", "read-only", "--ignore-user-config",
				"-c", `approval_policy="never"`,
				"-C", worktree,
				"-",
			},
		},
		{
			name: "ask resumes a thread",
			spec: Spec{Role: evidence.RoleAsk, Harness: evidence.HarnessCodex, Worktree: worktree, GitDir: gitDir, Home: home, Session: session, Resume: true},
			want: []string{
				"exec", "--json", "--sandbox", "read-only", "--ignore-user-config",
				"-c", `approval_policy="never"`,
				"-C", worktree,
				"resume", session, "-",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, err := Build(tt.spec)
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			if cmd.Name != "codex" || cmd.Dir != worktree || !slices.Equal(cmd.Args, tt.want) {
				t.Fatalf("command = %q %q in %q, want %q", cmd.Name, cmd.Args, cmd.Dir, tt.want)
			}
		})
	}
}

func TestBuildAntigravity(t *testing.T) {
	tests := []struct {
		name         string
		spec         Spec
		wantSettings string
		wantTail     []string
	}{
		{
			name: "merge writes its worktree only",
			spec: Spec{Role: evidence.RoleMerge, Harness: evidence.HarnessAntigravity, Worktree: worktree, GitDir: gitDir, Home: home, DataDir: "/Users/me/.redpact", Plugin: "/cache/merge"},
			wantSettings: `{"agentMode":"","enableTerminalSandbox":true,"toolPermission":"proceed-in-sandbox","allowNonWorkspaceAccess":false,"disableSlashCommands":true,` +
				`"permissions":{"allow":["read_file(/work/repo/.git)","read_file(/cache/merge)","write_file(/work/repo-merge-1)","command(git diff)","command(git status)","command(git log)","command(git show)"],` +
				`"deny":["read_url(*)","execute_url(*)","download_url(*)","mcp(*)","write_file(/work/repo/.git)","read_file(/Users/me/.ssh)","read_file(/Users/me/.aws)","read_file(/Users/me/.config/gh)","read_file(/Users/me/.gnupg)","read_file(/Users/me/.docker)","read_file(/Users/me/.redpact)"]}}`,
		},
		{
			name: "ask writes nothing and resumes a conversation",
			spec: Spec{Role: evidence.RoleAsk, Harness: evidence.HarnessAntigravity, Worktree: worktree, GitDir: gitDir, Home: home, Session: session, Resume: true},
			wantSettings: `{"agentMode":"","enableTerminalSandbox":true,"toolPermission":"proceed-in-sandbox","allowNonWorkspaceAccess":false,"disableSlashCommands":true,` +
				`"permissions":{"allow":["read_file(/work/repo/.git)","command(git diff)","command(git status)","command(git log)","command(git show)"],` +
				`"deny":["read_url(*)","execute_url(*)","download_url(*)","mcp(*)","write_file(/work/repo/.git)","write_file(*)","read_file(/Users/me/.ssh)","read_file(/Users/me/.aws)","read_file(/Users/me/.config/gh)","read_file(/Users/me/.gnupg)","read_file(/Users/me/.docker)"]}}`,
			wantTail: []string{"--conversation", session},
		},
		{
			name: "setup allows redpact read commands",
			spec: Spec{Role: evidence.RoleSetup, Harness: evidence.HarnessAntigravity, Worktree: worktree, GitDir: gitDir, Home: home, Plugin: "/cache/plugin"},
			wantSettings: `{"agentMode":"","enableTerminalSandbox":true,"toolPermission":"proceed-in-sandbox","allowNonWorkspaceAccess":false,"disableSlashCommands":true,` +
				`"permissions":{"allow":["read_file(/work/repo/.git)","read_file(/cache/plugin)","command(git diff)","command(git status)","command(git log)","command(git show)","command(redpact context)","command(redpact setup scan)"],` +
				`"deny":["read_url(*)","execute_url(*)","download_url(*)","mcp(*)","write_file(/work/repo/.git)","write_file(*)","read_file(/Users/me/.ssh)","read_file(/Users/me/.aws)","read_file(/Users/me/.config/gh)","read_file(/Users/me/.gnupg)","read_file(/Users/me/.docker)"]}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, err := Build(tt.spec)
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			want := []string{
				"--no-server", "--sandbox", "--disable-slash-commands",
				"--input-format", "stream-json", "--output-format", "stream-json",
				"--settings", tt.wantSettings,
			}
			want = append(want, tt.wantTail...)
			if cmd.Name != "agy" || cmd.Dir != worktree || !slices.Equal(cmd.Args, want) {
				t.Fatalf("command = %q %q in %q, want\n%q", cmd.Name, cmd.Args, cmd.Dir, want)
			}
		})
	}
}

func TestBuildRefuses(t *testing.T) {
	base := Spec{Role: evidence.RoleMerge, Harness: evidence.HarnessClaude, Worktree: worktree, GitDir: gitDir, Home: home}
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
		{name: "agy without home", change: func(s *Spec) { s.Harness = evidence.HarnessAntigravity; s.Home = "" }, want: ErrInvalid},
		{name: "relative data folder", change: func(s *Spec) { s.DataDir = ".redpact" }, want: ErrInvalid},
		{name: "relative plugin folder", change: func(s *Spec) { s.Plugin = "plugin" }, want: ErrInvalid},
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
		{name: "claude with its login", harness: evidence.HarnessClaude, want: base},
		{name: "claude with a stored token", harness: evidence.HarnessClaude, token: "sk-ant-oat01-t", want: []string{
			"PATH=/usr/bin", "HOME=/Users/me", "LANG=en_US.UTF-8",
			"CODEX_HOME=/Users/me/.codex", "CLAUDE_CONFIG_DIR=/Users/me/.claude",
			"CLAUDE_CODE_OAUTH_TOKEN=sk-ant-oat01-t", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0",
		}},
		{name: "codex never gets the claude token", harness: evidence.HarnessCodex, token: "sk-ant-oat01-t", want: base},
		{name: "agy never gets the claude token", harness: evidence.HarnessAntigravity, token: "sk-ant-oat01-t", want: base},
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
		{evidence.HarnessClaude, "", evidence.SignInLogin},
		{evidence.HarnessClaude, "t", evidence.SignInToken},
		{evidence.HarnessCodex, "t", evidence.SignInLogin},
		{evidence.HarnessAntigravity, "t", evidence.SignInLogin},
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
		{name: "exit 0", exit: Exit{Started: true}, want: evidence.AgentStateExited},
		{name: "not started", exit: Exit{}, want: evidence.AgentStateCLIMissing},
		{name: "non-zero exit", exit: Exit{Started: true, Code: 1, Tail: []byte("conflict left in a.go")}, want: evidence.AgentStateFailed},
		{name: "timed out", exit: Exit{Started: true, Code: -1, Stopped: true, Tail: []byte("Please run /login")}, want: evidence.AgentStateFailed},
		{name: "claude asks to log in", exit: Exit{Started: true, Code: 1, Tail: []byte(`{"type":"result","is_error":true,"result":"Invalid API key · Please run /login"}`)}, want: evidence.AgentStateNotSignedIn},
		{name: "claude token expired", exit: Exit{Started: true, Code: 1, Tail: []byte("OAuth token has expired. Please obtain a new token")}, want: evidence.AgentStateNotSignedIn},
		{name: "not logged in", exit: Exit{Started: true, Code: 1, Tail: []byte("Not logged in")}, want: evidence.AgentStateNotSignedIn},
		{name: "agy authentication required", exit: Exit{Started: true, Code: 1, Tail: []byte("authentication required: run agy login")}, want: evidence.AgentStateNotSignedIn},
		{name: "login text but exit 0", exit: Exit{Started: true, Tail: []byte("Please run /login")}, want: evidence.AgentStateExited},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Judge(tt.exit); got != tt.want {
				t.Fatalf("Judge = %s, want %s", got, tt.want)
			}
		})
	}
}
