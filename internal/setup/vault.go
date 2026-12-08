package setup

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/wo658/redpact/internal/evidence"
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

// VaultService reads and changes local values. Every field is required.
type VaultService struct {
	Repos Repos
	Store Store
}

// VaultCode identifies why a request could not run.
type VaultCode string

const (
	VaultNoWorktree VaultCode = "no_worktree"
	InvalidName     VaultCode = "invalid_name"
	EmptyValue      VaultCode = "empty_value"
)

// VaultError is a request that could not run.
type VaultError struct {
	Code VaultCode
	Err  error
}

func (e *VaultError) Error() string { return string(e.Code) + ": " + e.Err.Error() }

func (e *VaultError) Unwrap() error { return e.Err }

// Values returns the local values of the repository that holds dir. The
// runner calls it with a worktree root.
func (s VaultService) Values(ctx context.Context, dir string) (map[string]string, error) {
	_, id, err := s.repo(ctx, dir)
	if err != nil {
		return nil, err
	}
	return s.Store.LoadEnv(id)
}

// Names returns the repository's path and its value names, sorted.
func (s VaultService) Names(ctx context.Context, dir string) (string, []string, error) {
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
func (s VaultService) Set(ctx context.Context, dir, name, value string) (string, error) {
	if !evidence.ValidEnvName(name) {
		return "", &VaultError{Code: InvalidName, Err: errors.New("a name must match [A-Za-z_][A-Za-z0-9_]*")}
	}
	if value == "" {
		return "", &VaultError{Code: EmptyValue, Err: errors.New("the value is empty; use `redpact env unset` to remove a name")}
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
func (s VaultService) Unset(ctx context.Context, dir, name string) (string, bool, error) {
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

func (s VaultService) repo(ctx context.Context, dir string) (string, string, error) {
	repo, _, err := s.Repos.Checkout(ctx, dir)
	if err != nil {
		return "", "", &VaultError{Code: VaultNoWorktree, Err: err}
	}
	return repo, evidence.RepoID(repo), nil
}
