package setup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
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

// SkillSource is the GitHub repository the entry skill installs from.
const SkillSource = "wo658/redpact"

// InstallCommand is how a person installs the entry skill for target in
// scope with the skills CLI; empty for a target it cannot install for.
// Redpact itself never writes the skill: it ships apart from the binary, and
// `redpact guide` carries everything that changes with the version.
func InstallCommand(target Target, scope Scope) string {
	var agent string
	switch target {
	case TargetClaude:
		agent = "claude-code"
	case TargetCodex:
		agent = "codex"
	default:
		return ""
	}
	cmd := "npx skills add " + SkillSource + " --skill redpact -a " + agent
	if scope == ScopeUser {
		cmd += " -g"
	}
	return cmd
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

// ConnectorStatus is where a target's skill file is and what it holds.
type ConnectorStatus struct {
	Path  string
	State ConnectorState
}

// Status reports whether a skill file is at the target. Any file counts:
// Redpact does not write it, so it does not judge what it holds.
func (s ConnectorService) Status(ctx context.Context, req ConnectorRequest) (ConnectorStatus, error) {
	path, err := s.path(ctx, req)
	if err != nil {
		return ConnectorStatus{}, err
	}
	st := ConnectorStatus{Path: path, State: ConnectorStateInstalled}
	_, err = s.Files.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		st.State = ConnectorStateNotInstalled
	case err != nil:
		return ConnectorStatus{}, err
	}
	return st, nil
}

func (s ConnectorService) path(ctx context.Context, req ConnectorRequest) (string, error) {
	dir := req.Target.skillDir()
	if dir == "" {
		return "", &ConnectorError{Code: ConnectorNotSupported, Err: fmt.Errorf("unsupported skill target %q", req.Target)}
	}
	var base string
	switch req.Scope {
	case ScopeUser:
		if req.Home == "" {
			return "", errors.New("home folder is unknown")
		}
		base = req.Home
	case ScopeRepo:
		root, err := s.Worktree.Root(ctx, req.Dir)
		if err != nil {
			return "", &ConnectorError{Code: ConnectorNoWorktree, Err: err}
		}
		base = root
	default:
		return "", &ConnectorError{Code: ConnectorNotSupported, Err: fmt.Errorf("scope %q is not supported", req.Scope)}
	}
	return filepath.Join(base, dir, "skills", "redpact", "SKILL.md"), nil
}
