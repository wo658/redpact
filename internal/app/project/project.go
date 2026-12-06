// Package project connects a repository to Redpact by installing the
// connector skill inside it, so every clone and worktree gets the skill. The
// settings are then written with the user's coding agent through
// `redpact setup` (decision 0010).
package project

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/wo658/redpact/internal/app/connector"
)

// SettingsFile is where a repository keeps its settings, from its root.
const SettingsFile = ".redpact/settings.json"

// Worktree finds the worktree that contains a folder.
type Worktree interface {
	Root(ctx context.Context, dir string) (string, error)
}

// Files reads files.
type Files interface {
	ReadFile(path string) ([]byte, error)
}

// Skill installs the connector skill.
type Skill interface {
	Install(ctx context.Context, req connector.Request) (connector.Result, error)
}

// Service connects projects. Every field is required.
type Service struct {
	Worktree Worktree
	Files    Files
	Skill    Skill
}

// Request asks to connect the repository that contains Dir.
type Request struct {
	Dir string
	// SkillContent is the connector skill to install.
	SkillContent []byte
}

// Result is what Connect did and whether the repository has settings yet.
type Result struct {
	Root          string
	SettingsPath  string
	SettingsFound bool
	Skill         connector.Result
}

// Code identifies why a request could not be done.
type Code string

// NoWorktree means the folder is not inside a git worktree.
const NoWorktree Code = "no_worktree"

// Error is a request that could not be done.
type Error struct {
	Code Code
	Err  error
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Err.Error() }

func (e *Error) Unwrap() error { return e.Err }

// Connect installs the connector skill into the repository that contains
// req.Dir and reports whether it already has settings.
func (s Service) Connect(ctx context.Context, req Request) (Result, error) {
	root, err := s.Worktree.Root(ctx, req.Dir)
	if err != nil {
		return Result{}, &Error{Code: NoWorktree, Err: err}
	}
	res := Result{Root: root, SettingsPath: filepath.Join(root, SettingsFile)}
	_, err = s.Files.ReadFile(res.SettingsPath)
	switch {
	case err == nil:
		res.SettingsFound = true
	case !errors.Is(err, fs.ErrNotExist):
		return Result{}, err
	}
	res.Skill, err = s.Skill.Install(ctx, connector.Request{
		Target:  connector.Claude,
		Scope:   connector.Repo,
		Dir:     root,
		Content: req.SkillContent,
	})
	if err != nil {
		return Result{}, err
	}
	return res, nil
}
