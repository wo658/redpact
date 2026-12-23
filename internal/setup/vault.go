package setup

import (
	"context"
	"errors"
	"fmt"
	"strings"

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

// VaultService reads and changes local values: a test reads them by its
// folder, a person changes them by repository ID. Every field is required.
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
	NoValue         VaultCode = "not_found"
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

// Hints returns, for each name a repository has a value of, the end of the
// value: enough to tell which one it is, and empty when the value is too
// short to show any of it.
func (s VaultService) Hints(repoID string) (map[string]string, error) {
	values, err := s.Store.LoadEnv(repoID)
	if err != nil {
		return nil, err
	}
	hints := make(map[string]string, len(values))
	for name, value := range values {
		hints[name] = hint(value)
	}
	return hints, nil
}

// Value returns one value of a repository.
func (s VaultService) Value(repoID, name string) (string, error) {
	if err := CheckName(name); err != nil {
		return "", err
	}
	values, err := s.Store.LoadEnv(repoID)
	if err != nil {
		return "", err
	}
	value, ok := values[name]
	if !ok {
		return "", &VaultError{Code: NoValue, Err: fmt.Errorf("%s has no local value", name)}
	}
	return value, nil
}

// A hint is the last hintLength characters of a value, and never more than
// a quarter of it.
const hintLength = 4

func hint(value string) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) < 4*hintLength {
		return ""
	}
	return string(runes[len(runes)-hintLength:])
}

// Set stores one value of a repository.
func (s VaultService) Set(repoID, name, value string) error {
	if err := CheckName(name); err != nil {
		return err
	}
	if value == "" {
		return &VaultError{Code: EmptyValue, Err: errors.New("the value is empty; use `redpact env unset` to remove a name")}
	}
	values, err := s.Store.LoadEnv(repoID)
	if err != nil {
		return err
	}
	values[name] = value
	return s.Store.SaveEnv(repoID, values)
}

// Unset removes one value of a repository and reports whether it was
// there.
func (s VaultService) Unset(repoID, name string) (bool, error) {
	if err := CheckName(name); err != nil {
		return false, err
	}
	values, err := s.Store.LoadEnv(repoID)
	if err != nil {
		return false, err
	}
	if _, ok := values[name]; !ok {
		return false, nil
	}
	delete(values, name)
	return true, s.Store.SaveEnv(repoID, values)
}

// CheckName refuses a name no environment variable can have.
func CheckName(name string) error {
	if !evidence.ValidEnvName(name) {
		return &VaultError{Code: InvalidName, Err: errors.New("a name must match [A-Za-z_][A-Za-z0-9_]*")}
	}
	return nil
}

func (s VaultService) repo(ctx context.Context, dir string) (string, string, error) {
	repo, _, err := s.Repos.Checkout(ctx, dir)
	if err != nil {
		return "", "", &VaultError{Code: VaultNoWorktree, Err: err}
	}
	return repo, evidence.RepoID(repo), nil
}
