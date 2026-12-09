package setup

import (
	"bytes"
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

// Marker starts the line that identifies a file Redpact wrote. Only such a
// file is replaced; anything else belongs to the user.
const Marker = "<!-- Written by redpact skills install."

// ConnectorService installs connector skills. Every field is required.
type ConnectorService struct {
	Worktree Worktree `tstype:"-"`
	Files    Files    `tstype:"-"`
}

// ConnectorRequest asks to install Content for Target in Scope.
type ConnectorRequest struct {
	Target  Target
	Scope   Scope
	Dir     string
	Home    string
	Content []byte
}

// ConnectorAction is what Install did to the file.
type ConnectorAction string

const (
	ConnectorActionCreated   ConnectorAction = "created"
	ConnectorActionUpdated   ConnectorAction = "updated"
	ConnectorActionUnchanged ConnectorAction = "unchanged"
)

// ConnectorResult is where the skill is and what Install did.
type ConnectorResult struct {
	Path   string
	Action ConnectorAction
}

// ConnectorCode identifies why a request could not be done.
type ConnectorCode string

const (
	ConnectorNoWorktree   ConnectorCode = "no_worktree"
	ConnectorNotSupported ConnectorCode = "not_supported"
	// Conflict means a file Redpact did not write is in the way.
	Conflict ConnectorCode = "skill_conflict"
)

// ConnectorError is a request that could not be done.
type ConnectorError struct {
	Code ConnectorCode
	Err  error `tstype:"-"`
}

func (e *ConnectorError) Error() string { return string(e.Code) + ": " + e.Err.Error() }

func (e *ConnectorError) Unwrap() error { return e.Err }

// ConnectorState is what a target holds compared with the embedded skill.
type ConnectorState string

const (
	ConnectorStateInstalled ConnectorState = "installed"
	// ConnectorStateUpdateAvailable is a file Redpact wrote whose content differs.
	ConnectorStateUpdateAvailable ConnectorState = "update_available"
	ConnectorStateNotInstalled    ConnectorState = "not_installed"
	// ConnectorStateConflict is a file without Redpact's marker in the way.
	ConnectorStateConflict ConnectorState = "conflict"
	// ConnectorStateNotSupported is a target Redpact cannot install for yet.
	ConnectorStateNotSupported ConnectorState = "not_supported"
	// ConnectorStateNoWorktree is a repository whose folder is no longer a worktree.
	ConnectorStateNoWorktree ConnectorState = "no_worktree"
)

// ConnectorStatus is where a target's skill file is and what it holds.
type ConnectorStatus struct {
	Path  string
	State ConnectorState
}

// ConnectorStatus reports what Install would find at the target, writing nothing.
// A target Redpact cannot install for yet is Unsupported, not an error.
func (s ConnectorService) Status(ctx context.Context, req ConnectorRequest) (ConnectorStatus, error) {
	if req.Target.skillDir() == "" {
		return ConnectorStatus{State: ConnectorStateNotSupported}, nil
	}
	return s.inspect(ctx, req)
}

// Install writes the connector skill. It replaces only a file that carries
// the marker and returns a Conflict error for any other existing file.
func (s ConnectorService) Install(ctx context.Context, req ConnectorRequest) (ConnectorResult, error) {
	// Without the marker the next install could never replace the file.
	if !hasMarker(req.Content) {
		return ConnectorResult{}, errors.New("connector content has no marker line")
	}
	st, err := s.inspect(ctx, req)
	if err != nil {
		return ConnectorResult{}, err
	}
	res := ConnectorResult{Path: st.Path}
	switch st.State {
	case ConnectorStateInstalled:
		res.Action = ConnectorActionUnchanged
		return res, nil
	case ConnectorStateConflict:
		return ConnectorResult{}, &ConnectorError{Code: Conflict, Err: fmt.Errorf("%s exists and was not written by Redpact; move it away or delete it, then install again", st.Path)}
	case ConnectorStateUpdateAvailable:
		res.Action = ConnectorActionUpdated
	default:
		res.Action = ConnectorActionCreated
	}
	if err := s.Files.WriteFile(st.Path, req.Content); err != nil {
		return ConnectorResult{}, err
	}
	return res, nil
}

// inspect compares the file at the target with req.Content. It is the one
// place Status and Install decide what a file is.
func (s ConnectorService) inspect(ctx context.Context, req ConnectorRequest) (ConnectorStatus, error) {
	path, err := s.path(ctx, req)
	if err != nil {
		return ConnectorStatus{}, err
	}
	st := ConnectorStatus{Path: path}
	old, err := s.Files.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		st.State = ConnectorStateNotInstalled
	case err != nil:
		return ConnectorStatus{}, err
	case bytes.Equal(old, req.Content):
		st.State = ConnectorStateInstalled
	case !hasMarker(old):
		st.State = ConnectorStateConflict
	default:
		st.State = ConnectorStateUpdateAvailable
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

func hasMarker(data []byte) bool {
	for line := range bytes.Lines(data) {
		if bytes.HasPrefix(bytes.TrimSpace(line), []byte(Marker)) {
			return true
		}
	}
	return false
}
