// Package agent starts the coding agents Redpact runs itself and records
// each start (Launcher), without judging their work: the caller checks the
// worktree once the agent has exited. It builds the command line an agent
// starts with, keeps how agents sign in to Claude (SignInService: the CLI's
// own login or a stored setup token, read from `claude setup-token` with
// nothing else quoted from its output) and joins a person's instruction
// files into the text added after the built-in prompts.
//
// A merge or infra agent may change files in its own worktree and nothing
// else, and an ask agent may change nothing: Git references, the network,
// Docker and secrets stay with Redpact. The limits
// rest on each CLI's own operating-system sandbox, never on a bypass flag,
// and the Claude settings ask it to refuse to start without one.
package agent

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/wo658/redpact/internal/evidence"
)

var (
	// ErrUnsupported is a role or harness this build cannot start safely.
	ErrUnsupported = errors.New("unsupported")
	// ErrInvalid is a spec that is incomplete or contradicts itself.
	ErrInvalid = errors.New("invalid")
)

// Spec describes one agent start. Paths are absolute.
type Spec struct {
	Role    evidence.Role
	Harness evidence.Harness
	// Worktree is the agent's own linked worktree; it is the only place the
	// agent may write.
	Worktree string
	// GitDir is the repository's common Git folder. It must lie outside
	// Worktree, and the agent may only read it.
	GitDir string
	// Home is the user's home folder, whose credential folders the agent may
	// not read. Required for Claude.
	Home string
	// DataDir is Redpact's data folder, which holds local values;
	// the agent may not read it. Empty skips the rule.
	DataDir string
	// Plugin is the folder of the plugin this binary embeds for the role,
	// which a Claude agent loads for the session; empty loads none.
	Plugin string
	// Model is passed to the CLI when set.
	Model string
	// Session is the CLI session the agent starts (a lowercase UUID), so a
	// later start can resume it; empty lets the CLI pick one. Claude only.
	Session string
	// Resume continues Session instead of starting it.
	Resume bool
}

// Command is the program to run, without a shell, in Dir. The prompt goes
// to its standard input.
type Command struct {
	Name string
	Args []string
	Dir  string
}

// secretDirs are home folders that hold credentials.
var secretDirs = []string{".ssh", ".aws", ".config/gh", ".gnupg", ".docker"}

// gitReads are the Git commands an agent may run; the sandbox keeps any
// other Git command from writing, but they need not be offered.
var gitReads = []string{"Bash(git diff:*)", "Bash(git status:*)", "Bash(git log:*)", "Bash(git show:*)"}

// setupReads are what a setup agent may use of Redpact: the entry skill,
// and the commands that print facts and guess test commands, which write
// nothing.
var setupReads = []string{"Skill(redpact:redpact)", "Bash(redpact context:*)", "Bash(redpact setup scan:*)"}

// Skills of the merge agent, one per situation it is started in.
const (
	SkillResolveConflicts = "redpact-merge:resolve-conflicts"
	SkillRepairTests      = "redpact-merge:repair-tests"
)

// mergeSkills let a merge agent load the skill of its situation.
var mergeSkills = []string{"Skill(" + SkillResolveConflicts + ")", "Skill(" + SkillRepairTests + ")"}

// Build returns the command that starts the agent s describes.
func Build(s Spec) (Command, error) {
	if err := check(s); err != nil {
		return Command{}, err
	}
	switch s.Harness {
	case evidence.HarnessClaude:
		return claude(s)
	case evidence.HarnessCodex:
		return codex(s), nil
	}
	return Command{}, fmt.Errorf("%w: harness %q", ErrUnsupported, s.Harness)
}

func check(s Spec) error {
	if s.Role != evidence.RoleMerge && s.Role != evidence.RoleAsk && s.Role != evidence.RoleSetup {
		return fmt.Errorf("%w: role %q", ErrUnsupported, s.Role)
	}
	if s.Harness != evidence.HarnessClaude && s.Harness != evidence.HarnessCodex {
		return fmt.Errorf("%w: harness %q", ErrUnsupported, s.Harness)
	}
	if !filepath.IsAbs(s.Worktree) || !filepath.IsAbs(s.GitDir) {
		return fmt.Errorf("%w: worktree %q and git dir %q must be absolute", ErrInvalid, s.Worktree, s.GitDir)
	}
	// A Git folder inside the worktree would be writable through it, unless
	// the agent may write nothing there.
	if within(s.Worktree, s.GitDir) && LimitsOf(s.Role).Writes != WritesNothing {
		return fmt.Errorf("%w: git dir %q is inside worktree %q; use a linked worktree", ErrInvalid, s.GitDir, s.Worktree)
	}
	if s.Harness == evidence.HarnessClaude && !filepath.IsAbs(s.Home) {
		return fmt.Errorf("%w: home %q must be absolute", ErrInvalid, s.Home)
	}
	if s.DataDir != "" && !filepath.IsAbs(s.DataDir) {
		return fmt.Errorf("%w: data folder %q must be absolute", ErrInvalid, s.DataDir)
	}
	if s.Plugin != "" && !filepath.IsAbs(s.Plugin) {
		return fmt.Errorf("%w: plugin folder %q must be absolute", ErrInvalid, s.Plugin)
	}
	switch {
	case LimitsOf(s.Role).Writes == WritesNothing && s.Harness == evidence.HarnessCodex:
		// codex exec resume takes none of the sandbox options, so a
		// follow-up could not be held to the first start's limits.
		return fmt.Errorf("%w: %s agent on codex", ErrUnsupported, s.Role)
	case s.Harness == evidence.HarnessCodex && s.Session != "":
		return fmt.Errorf("%w: sessions on codex", ErrUnsupported)
	case s.Resume && s.Session == "":
		return fmt.Errorf("%w: resume needs a session", ErrInvalid)
	case s.Session != "" && !ValidSession(s.Session):
		return fmt.Errorf("%w: session %q is not a lowercase UUID", ErrInvalid, s.Session)
	}
	if strings.HasPrefix(s.Model, "-") {
		return fmt.Errorf("%w: model %q", ErrInvalid, s.Model)
	}
	return nil
}

func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}

type claudeSettings struct {
	Sandbox         claudeSandbox     `json:"sandbox"`
	Permissions     claudePermissions `json:"permissions"`
	DisableAllHooks bool              `json:"disableAllHooks"`
}

type claudeSandbox struct {
	Enabled                  bool             `json:"enabled"`
	FailIfUnavailable        bool             `json:"failIfUnavailable"`
	AllowUnsandboxedCommands bool             `json:"allowUnsandboxedCommands"`
	AutoAllowBashIfSandboxed bool             `json:"autoAllowBashIfSandboxed"`
	Network                  claudeNetwork    `json:"network"`
	Filesystem               claudeFilesystem `json:"filesystem"`
}

type claudeNetwork struct {
	AllowedDomains []string `json:"allowedDomains"`
}

type claudeFilesystem struct {
	DenyWrite []string `json:"denyWrite"`
	DenyRead  []string `json:"denyRead"`
}

type claudePermissions struct {
	Deny []string `json:"deny"`
}

func claude(s Spec) (Command, error) {
	settings := claudeSettings{
		Sandbox: claudeSandbox{
			Enabled:           true,
			FailIfUnavailable: true,
			Network:           claudeNetwork{AllowedDomains: []string{}},
			// Claude lets sandboxed commands write a linked worktree's Git
			// folder unless it is denied here.
			Filesystem: claudeFilesystem{DenyWrite: []string{s.GitDir}},
		},
		DisableAllHooks: true,
	}
	for _, d := range secretDirs {
		settings.Sandbox.Filesystem.DenyRead = append(settings.Sandbox.Filesystem.DenyRead, filepath.Join(s.Home, d))
		settings.Permissions.Deny = append(settings.Permissions.Deny, "Read(~/"+d+"/**)")
	}
	if s.DataDir != "" {
		settings.Sandbox.Filesystem.DenyRead = append(settings.Sandbox.Filesystem.DenyRead, s.DataDir)
		// A leading // makes a Claude permission path absolute.
		settings.Permissions.Deny = append(settings.Permissions.Deny, "Read(/"+s.DataDir+"/**)")
	}
	limits := LimitsOf(s.Role)
	if limits.Writes == WritesNothing {
		settings.Sandbox.Filesystem.DenyWrite = append(settings.Sandbox.Filesystem.DenyWrite, s.Worktree)
	}
	data, err := json.Marshal(settings)
	if err != nil {
		return Command{}, err
	}
	// dontAsk refuses every tool not listed instead of waiting for a person.
	args := []string{"-p", "--output-format", "stream-json", "--verbose", "--permission-mode", "dontAsk", "--allowedTools"}
	args = append(args, limits.Tools...)
	args = append(args, "--disallowedTools")
	args = append(args, limits.Denied...)
	args = append(args,
		// No user, project or local settings: the branch under work may carry
		// its own, and the user's may allow more than the agent should have.
		"--setting-sources", "",
		"--settings", string(data),
		// No --max-turns: the CLI decides when its work is done, and the
		// run timeout still bounds it.
		"--mcp-config", `{"mcpServers":{}}`, "--strict-mcp-config",
	)
	if s.Plugin != "" {
		args = append(args, "--plugin-dir", s.Plugin)
	}
	switch {
	case s.Resume:
		args = append(args, "--resume", s.Session)
	case s.Session != "":
		args = append(args, "--session-id", s.Session)
	}
	if s.Model != "" {
		args = append(args, "--model", s.Model)
	}
	return Command{Name: string(evidence.HarnessClaude), Args: args, Dir: s.Worktree}, nil
}

func codex(s Spec) Command {
	// workspace-write keeps Git's common folder read-only for a linked
	// worktree. $TMPDIR stays writable because macOS developer tools,
	// git among them, fail without it.
	args := []string{
		"exec", "--json", "--sandbox", "workspace-write", "--ignore-user-config",
		"-c", "sandbox_workspace_write.network_access=false",
		"-c", "sandbox_workspace_write.exclude_slash_tmp=true",
		"-c", `approval_policy="never"`,
		"-C", s.Worktree,
	}
	if s.Model != "" {
		args = append(args, "--model", s.Model)
	}
	return Command{Name: string(evidence.HarnessCodex), Args: append(args, "-"), Dir: s.Worktree}
}

// loginDirs locate the CLIs' own sign-in; they are kept so the user's
// logged-in CLI works.
var loginDirs = []string{"CODEX_HOME", "CLAUDE_CONFIG_DIR"}

// Env returns the environment an agent on h starts with: the variables any
// test command may get (evidence.Filter), the CLIs' login folders, and Git set
// to skip optional locks and never prompt. Agent sockets, tokens and API keys
// in env are left out, so a CLI cannot fall back to an API key. A Claude
// agent gets token, the stored setup token, when it is set.
func Env(env []string, h evidence.Harness, token string) []string {
	set := map[string]string{
		"GIT_OPTIONAL_LOCKS":  "0",
		"GIT_TERMINAL_PROMPT": "0",
	}
	if SignInOf(h, token) == evidence.SignInToken {
		set[TokenVar] = token
	}
	return evidence.ApplyEnv(evidence.FilterEnv(env, loginDirs), set)
}

// TokenVar is the variable the Claude CLI reads a setup token from, and the
// secret name in config.json that holds it.
const TokenVar = "CLAUDE_CODE_OAUTH_TOKEN"

// SignInOf returns how an agent on h signs in when token is stored.
func SignInOf(h evidence.Harness, token string) evidence.SignIn {
	if h == evidence.HarnessClaude && token != "" {
		return evidence.SignInToken
	}
	return evidence.SignInLogin
}

// Exit is how an agent's CLI ended.
type Exit struct {
	// Started is false when the CLI could not be started at all.
	Started bool
	Code    int
	// Stopped is true when Redpact stopped it: a timeout or a cancel.
	Stopped bool
	// Tail is the end of its output.
	Tail []byte
}

// loginAsks are what the CLIs print when they have no usable sign-in.
var loginAsks = []string{"Please run /login", "Not logged in", "Invalid API key", "OAuth token has expired", "authentication_error"}

// Judge returns the state an ended agent leaves. It says nothing about the
// work: the caller checks the worktree itself.
func Judge(e Exit) evidence.AgentState {
	switch {
	case !e.Started:
		return evidence.AgentStateCLIMissing
	case e.Stopped:
		return evidence.AgentStateFailed
	case e.Code == 0:
		return evidence.AgentStateExited
	}
	for _, ask := range loginAsks {
		if bytes.Contains(e.Tail, []byte(ask)) {
			return evidence.AgentStateNotSignedIn
		}
	}
	return evidence.AgentStateFailed
}

// NewSession returns a version 4 UUID made from 16 random bytes, the form
// the Claude CLI takes as a session ID.
func NewSession(random []byte) string {
	var b [16]byte
	copy(b[:], random)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// ValidSession reports whether id is a lowercase UUID, so it can be passed
// to a CLI as an argument and kept in a path.
func ValidSession(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i := range len(id) {
		c := id[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				return false
			}
		}
	}
	return true
}
