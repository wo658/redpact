// Package vault keeps the local values of a repository: environment values
// every test of the repository gets, stored on this machine and never in
// the repository (decision 0017).
package vault

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/wo658/redpact/internal/domain/environ"
	"github.com/wo658/redpact/internal/domain/ident"
)

// Repos finds the repository of a folder: its main worktree's path.
type Repos interface {
	Checkout(ctx context.Context, dir string) (repo, branch string, err error)
}

// Store keeps the values of each repository by repository ID.
type Store interface {
	LoadEnv(repoID string) (map[string]string, error)
	SaveEnv(repoID string, values map[string]string) error
}

// Service reads and changes local values. Every field is required.
type Service struct {
	Repos Repos
	Store Store
}

// Code identifies why a request could not run.
type Code string

const (
	NoWorktree  Code = "no_worktree"
	InvalidName Code = "invalid_name"
	EmptyValue  Code = "empty_value"
)

// Error is a request that could not run.
type Error struct {
	Code Code
	Err  error
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Err.Error() }

func (e *Error) Unwrap() error { return e.Err }

// Values returns the local values of the repository that holds dir. The
// runner calls it with a worktree root.
func (s Service) Values(ctx context.Context, dir string) (map[string]string, error) {
	_, id, err := s.repo(ctx, dir)
	if err != nil {
		return nil, err
	}
	return s.Store.LoadEnv(id)
}

// Names returns the repository's path and its value names, sorted.
func (s Service) Names(ctx context.Context, dir string) (string, []string, error) {
	repo, id, err := s.repo(ctx, dir)
	if err != nil {
		return "", nil, err
	}
	values, err := s.Store.LoadEnv(id)
	if err != nil {
		return repo, nil, err
	}
	return repo, slices.Sorted(maps.Keys(values)), nil
}

// Set stores one value and returns the repository's path.
func (s Service) Set(ctx context.Context, dir, name, value string) (string, error) {
	if !environ.ValidName(name) {
		return "", &Error{Code: InvalidName, Err: errors.New("a name must match [A-Za-z_][A-Za-z0-9_]*")}
	}
	if value == "" {
		return "", &Error{Code: EmptyValue, Err: errors.New("the value is empty; use `redpact env unset` to remove a name")}
	}
	repo, id, err := s.repo(ctx, dir)
	if err != nil {
		return "", err
	}
	values, err := s.Store.LoadEnv(id)
	if err != nil {
		return repo, err
	}
	values[name] = value
	return repo, s.Store.SaveEnv(id, values)
}

// Unset removes one value and reports whether it was there.
func (s Service) Unset(ctx context.Context, dir, name string) (string, bool, error) {
	repo, id, err := s.repo(ctx, dir)
	if err != nil {
		return "", false, err
	}
	values, err := s.Store.LoadEnv(id)
	if err != nil {
		return repo, false, err
	}
	if _, ok := values[name]; !ok {
		return repo, false, nil
	}
	delete(values, name)
	return repo, true, s.Store.SaveEnv(id, values)
}

func (s Service) repo(ctx context.Context, dir string) (string, string, error) {
	repo, _, err := s.Repos.Checkout(ctx, dir)
	if err != nil {
		return "", "", &Error{Code: NoWorktree, Err: err}
	}
	return repo, ident.Repo(repo), nil
}
