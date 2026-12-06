// Package connector installs the short skill that points a coding agent at
// `redpact guide`, so the guide itself always matches the installed binary.
package connector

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
	Claude Target = "claude"
	Codex  Target = "codex"
)

func (t Target) skillDir() string {
	switch t {
	case Claude:
		return ".claude"
	case Codex:
		return ".agents"
	default:
		return ""
	}
}

// Scope is who sees the skill.
type Scope string

const (
	// User installs for every project of the current user.
	User Scope = "user"
	// Repo installs into the worktree that contains Request.Dir.
	Repo Scope = "repo"
)

// Marker starts the line that identifies a file Redpact wrote. Only such a
// file is replaced; anything else belongs to the user.
const Marker = "<!-- Written by redpact skills install."

// Worktree finds the worktree that contains a folder.
type Worktree interface {
	Root(ctx context.Context, dir string) (string, error)
}

// Files reads and writes files.
type Files interface {
	ReadFile(path string) ([]byte, error)
	// WriteFile creates missing parent folders and replaces the file.
	WriteFile(path string, data []byte) error
}

// Service installs connector skills. Every field is required.
type Service struct {
	Worktree Worktree
	Files    Files
}

// Request asks to install Content for Target in Scope.
type Request struct {
	Target  Target
	Scope   Scope
	Dir     string
	Home    string
	Content []byte
}

// Action is what Install did to the file.
type Action string

const (
	Created   Action = "created"
	Updated   Action = "updated"
	Unchanged Action = "unchanged"
)

// Result is where the skill is and what Install did.
type Result struct {
	Path   string
	Action Action
}

// Code identifies why a request could not be done.
type Code string

const (
	NoWorktree   Code = "no_worktree"
	NotSupported Code = "not_supported"
	// Conflict means a file Redpact did not write is in the way.
	Conflict Code = "skill_conflict"
)

// Error is a request that could not be done.
type Error struct {
	Code Code
	Err  error
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Err.Error() }

func (e *Error) Unwrap() error { return e.Err }

// State is what a target holds compared with the embedded skill.
type State string

const (
	Installed State = "installed"
	// UpdateAvailable is a file Redpact wrote whose content differs.
	UpdateAvailable State = "update_available"
	NotInstalled    State = "not_installed"
	// Foreign is a file without Redpact's marker in the way.
	Foreign State = "conflict"
	// Unsupported is a target Redpact cannot install for yet.
	Unsupported State = "not_supported"
	// Missing is a repository whose folder is no longer a worktree.
	Missing State = "no_worktree"
)

// Status is where a target's skill file is and what it holds.
type Status struct {
	Path  string
	State State
}

// Status reports what Install would find at the target, writing nothing.
// A target Redpact cannot install for yet is Unsupported, not an error.
func (s Service) Status(ctx context.Context, req Request) (Status, error) {
	if req.Target.skillDir() == "" {
		return Status{State: Unsupported}, nil
	}
	return s.inspect(ctx, req)
}

// Install writes the connector skill. It replaces only a file that carries
// the marker and returns a Conflict error for any other existing file.
func (s Service) Install(ctx context.Context, req Request) (Result, error) {
	// Without the marker the next install could never replace the file.
	if !hasMarker(req.Content) {
		return Result{}, errors.New("connector content has no marker line")
	}
	st, err := s.inspect(ctx, req)
	if err != nil {
		return Result{}, err
	}
	res := Result{Path: st.Path}
	switch st.State {
	case Installed:
		res.Action = Unchanged
		return res, nil
	case Foreign:
		return Result{}, &Error{Code: Conflict, Err: fmt.Errorf("%s exists and was not written by Redpact; move it away or delete it, then install again", st.Path)}
	case UpdateAvailable:
		res.Action = Updated
	default:
		res.Action = Created
	}
	if err := s.Files.WriteFile(st.Path, req.Content); err != nil {
		return Result{}, err
	}
	return res, nil
}

// inspect compares the file at the target with req.Content. It is the one
// place Status and Install decide what a file is.
func (s Service) inspect(ctx context.Context, req Request) (Status, error) {
	path, err := s.path(ctx, req)
	if err != nil {
		return Status{}, err
	}
	st := Status{Path: path}
	old, err := s.Files.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		st.State = NotInstalled
	case err != nil:
		return Status{}, err
	case bytes.Equal(old, req.Content):
		st.State = Installed
	case !hasMarker(old):
		st.State = Foreign
	default:
		st.State = UpdateAvailable
	}
	return st, nil
}

func (s Service) path(ctx context.Context, req Request) (string, error) {
	dir := req.Target.skillDir()
	if dir == "" {
		return "", &Error{Code: NotSupported, Err: fmt.Errorf("unsupported skill target %q", req.Target)}
	}
	var base string
	switch req.Scope {
	case User:
		if req.Home == "" {
			return "", errors.New("home folder is unknown")
		}
		base = req.Home
	case Repo:
		root, err := s.Worktree.Root(ctx, req.Dir)
		if err != nil {
			return "", &Error{Code: NoWorktree, Err: err}
		}
		base = root
	default:
		return "", &Error{Code: NotSupported, Err: fmt.Errorf("scope %q is not supported", req.Scope)}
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
