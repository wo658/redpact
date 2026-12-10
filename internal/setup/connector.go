package setup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

// Target is the coding agent the skill is for.
type Target string

const (
	TargetClaude Target = "claude"
	TargetCodex  Target = "codex"
)

func (t Target) skillDir() string {
	switch t {
	case TargetClaude:
		return ".claude"
	case TargetCodex:
		return ".agents"
	default:
		return ""
	}
}

// Scope is who sees the skill.
type Scope string

const (
	// ScopeUser installs for every project of the current user.
	ScopeUser Scope = "user"
	// ScopeRepo installs into the worktree that contains Request.Dir.
	ScopeRepo Scope = "repo"
)

// SkillSource is the GitHub repository whose marketplace holds the plugin.
const SkillSource = "wo658/redpact"

// pluginID is the plugin as Claude Code and Codex name it: the plugin and
// the marketplace are both called redpact.
const pluginID = "redpact@redpact"

// InstallCommand is how a person installs the entry skill for target in
// scope; empty for a target it cannot install for. Claude Code installs the
// plugin for the user or the repository. Codex installs plugins for the
// user only, so a repository gets the skill file through the skills CLI,
// which reads the same marketplace. Redpact never writes the skill where
// people's agents read it: the plugin updates apart from the binary, and the
// skill compares its contract with `redpact context`.
func InstallCommand(target Target, scope Scope) string {
	switch {
	case target == TargetClaude && scope == ScopeUser:
		return "claude plugin install redpact --marketplace " + SkillSource + " --scope user"
	case target == TargetClaude:
		return "claude plugin install redpact --marketplace " + SkillSource + " --scope project"
	case target == TargetCodex && scope == ScopeUser:
		return "codex plugin marketplace add " + SkillSource + " && codex plugin add " + pluginID
	case target == TargetCodex:
		return "npx skills add " + SkillSource + " --skill redpact -a codex"
	default:
		return ""
	}
}

// ConnectorService finds the entry skill. Every field is required.
type ConnectorService struct {
	Worktree Worktree     `tstype:"-"`
	Files    ProjectFiles `tstype:"-"`
}

// ConnectorRequest asks where the skill for Target in Scope is.
type ConnectorRequest struct {
	Target Target
	Scope  Scope
	Dir    string
	Home   string
}

// ConnectorCode identifies why a request could not be done.
type ConnectorCode string

const (
	ConnectorNoWorktree   ConnectorCode = "no_worktree"
	ConnectorNotSupported ConnectorCode = "not_supported"
)

// ConnectorError is a request that could not be done.
type ConnectorError struct {
	Code ConnectorCode
	Err  error `tstype:"-"`
}

func (e *ConnectorError) Error() string { return string(e.Code) + ": " + e.Err.Error() }

func (e *ConnectorError) Unwrap() error { return e.Err }

// ConnectorState is whether a target holds the skill.
type ConnectorState string

const (
	ConnectorStateInstalled    ConnectorState = "installed"
	ConnectorStateNotInstalled ConnectorState = "not_installed"
	// ConnectorStateNoWorktree is a repository whose folder is no longer a worktree.
	ConnectorStateNoWorktree ConnectorState = "no_worktree"
)

// ConnectorStatus is where a target's skill is and whether it is there.
// Path is the file that shows it, or, when it is not there, the file the
// install command records it in.
type ConnectorStatus struct {
	Path  string
	State ConnectorState
}

// Status reports whether the skill is at the target: the plugin is turned
// on in the agent's settings, or a skill file is in its skills folder. Any
// skill file counts: Redpact does not write it, so it does not judge what
// it holds.
func (s ConnectorService) Status(ctx context.Context, req ConnectorRequest) (ConnectorStatus, error) {
	base, err := s.base(ctx, req)
	if err != nil {
		return ConnectorStatus{}, err
	}
	skill := filepath.Join(base, req.Target.skillDir(), "skills", "redpact", "SKILL.md")
	var plugin string
	var on func([]byte) bool
	switch req.Target {
	case TargetClaude:
		plugin, on = filepath.Join(base, ".claude", "settings.json"), claudePluginOn
	case TargetCodex:
		plugin, on = filepath.Join(base, ".codex", "config.toml"), codexPluginOn
	}
	for _, probe := range []struct {
		path string
		on   func([]byte) bool
	}{{plugin, on}, {skill, func([]byte) bool { return true }}} {
		data, err := s.Files.ReadFile(probe.path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			return ConnectorStatus{}, err
		}
		if probe.on(data) {
			return ConnectorStatus{Path: probe.path, State: ConnectorStateInstalled}, nil
		}
	}
	missing := plugin
	if req.Target == TargetCodex && req.Scope == ScopeRepo {
		missing = skill
	}
	return ConnectorStatus{Path: missing, State: ConnectorStateNotInstalled}, nil
}

// claudePluginOn reports whether Claude Code settings turn the plugin on.
// Settings that do not parse turn nothing on.
func claudePluginOn(data []byte) bool {
	var settings struct {
		EnabledPlugins map[string]bool `json:"enabledPlugins"`
	}
	if json.Unmarshal(data, &settings) != nil {
		return false
	}
	return settings.EnabledPlugins[pluginID]
}

// codexPluginOn reports whether a Codex config.toml has the plugin's table
// without `enabled = false`. It reads only that table, line by line, so no
// TOML parser is needed for one key.
func codexPluginOn(data []byte) bool {
	in, found := false, false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			in = line == `[plugins."`+pluginID+`"]`
			found = found || in
			continue
		}
		if in && strings.ReplaceAll(line, " ", "") == "enabled=false" {
			return false
		}
	}
	return found
}

func (s ConnectorService) base(ctx context.Context, req ConnectorRequest) (string, error) {
	if req.Target.skillDir() == "" {
		return "", &ConnectorError{Code: ConnectorNotSupported, Err: fmt.Errorf("unsupported skill target %q", req.Target)}
	}
	switch req.Scope {
	case ScopeUser:
		if req.Home == "" {
			return "", errors.New("home folder is unknown")
		}
		return req.Home, nil
	case ScopeRepo:
		root, err := s.Worktree.Root(ctx, req.Dir)
		if err != nil {
			return "", &ConnectorError{Code: ConnectorNoWorktree, Err: err}
		}
		return root, nil
	default:
		return "", &ConnectorError{Code: ConnectorNotSupported, Err: fmt.Errorf("scope %q is not supported", req.Scope)}
	}
}
