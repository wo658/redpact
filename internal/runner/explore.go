package runner

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/evidence"
)

// ExploreStore keeps each checkout's exploratory sessions, newest first;
// store.Store is one.
type ExploreStore interface {
	LockExplorations(id string) (func(), error)
	Explorations(id string) ([]evidence.Exploration, error)
	SaveExplorations(id string, list []evidence.Exploration) error
}

// ExploreGit finds the worktree of a folder and the commit it explores;
// git.CLI is one.
type ExploreGit interface {
	Root(ctx context.Context, dir string) (string, error)
	// Head fails before the first commit: a session names its code.
	Head(ctx context.Context, dir string) (string, error)
}

// Explorer keeps the exploratory HTTP requests of the worktree that holds
// a folder as evidence. It only keeps the record: whoever explores sends
// the requests.
type Explorer struct {
	Store ExploreStore
	Git   ExploreGit
	Clock evidence.Clock
}

// ExploreCode says why an exploration request could not be done.
type ExploreCode string

const (
	ExploreNoWorktree ExploreCode = "no_worktree"
	ExploreInvalid    ExploreCode = "invalid_request"
	// ExploreActive is a start while a session is still open.
	ExploreActive ExploreCode = "active"
	// ExploreNotActive is a request or finish with no open session.
	ExploreNotActive ExploreCode = "not_active"
)

// ExploreError is a mistake in how an exploration was asked for. Its
// message is what `redpact explore` prints.
type ExploreError struct {
	Code ExploreCode
	Err  error
}

func (e *ExploreError) Error() string { return e.Err.Error() }

func (e *ExploreError) Unwrap() error { return e.Err }

func refuseExplore(code ExploreCode, msg string) error {
	return &ExploreError{Code: code, Err: errors.New(msg)}
}

// Active reports whether the worktree holding dir has an open session.
func (e Explorer) Active(ctx context.Context, dir string) (bool, error) {
	_, id, err := e.checkout(ctx, dir)
	if err != nil {
		return false, err
	}
	sessions, err := e.Store.Explorations(id)
	if err != nil {
		return false, err
	}
	return active(sessions), nil
}

// Start opens a session on the worktree's current commit.
func (e Explorer) Start(ctx context.Context, dir, title string) error {
	return e.edit(ctx, dir, func(root string, sessions []evidence.Exploration) ([]evidence.Exploration, error) {
		if active(sessions) {
			return nil, refuseExplore(ExploreActive, "finish the active exploration first")
		}
		if strings.TrimSpace(title) == "" {
			return nil, refuseExplore(ExploreInvalid, "expected explore start <title>")
		}
		sha, err := e.Git.Head(ctx, root)
		if err != nil {
			return nil, err
		}
		session := evidence.Exploration{Title: title, Commit: sha, Started: e.Clock.Now().UTC().Format(time.RFC3339Nano), Result: "active", Requests: []evidence.Exchange{}}
		return append([]evidence.Exploration{session}, sessions...), nil
	})
}

// Add appends a request to the open session. The path loses any query
// string or fragment, which may carry tokens.
func (e Explorer) Add(ctx context.Context, dir string, entry evidence.Exchange) error {
	return e.edit(ctx, dir, func(_ string, sessions []evidence.Exploration) ([]evidence.Exploration, error) {
		if !active(sessions) {
			return nil, refuseExplore(ExploreNotActive, "start an exploration first")
		}
		if entry.Method == "" {
			return nil, refuseExplore(ExploreInvalid, "a request needs a method")
		}
		entry.Path, _, _ = strings.Cut(entry.Path, "?")
		entry.Path, _, _ = strings.Cut(entry.Path, "#")
		sessions[0].Requests = append(sessions[0].Requests, entry)
		return sessions, nil
	})
}

// Finish closes the open session with a result: pass, fail or observed.
func (e Explorer) Finish(ctx context.Context, dir, result, note string) error {
	return e.edit(ctx, dir, func(_ string, sessions []evidence.Exploration) ([]evidence.Exploration, error) {
		if !active(sessions) {
			return nil, refuseExplore(ExploreNotActive, "start an exploration first")
		}
		if result != "pass" && result != "fail" && result != "observed" {
			return nil, refuseExplore(ExploreInvalid, "result must be pass, fail or observed")
		}
		sessions[0].Result = result
		sessions[0].Note = note
		return sessions, nil
	})
}

// edit changes the worktree's sessions under their lock, so two commands
// in one worktree do not drop each other's requests.
func (e Explorer) edit(ctx context.Context, dir string, change func(root string, sessions []evidence.Exploration) ([]evidence.Exploration, error)) error {
	root, id, err := e.checkout(ctx, dir)
	if err != nil {
		return err
	}
	unlock, err := e.Store.LockExplorations(id)
	if err != nil {
		return err
	}
	defer unlock()
	sessions, err := e.Store.Explorations(id)
	if err != nil {
		return err
	}
	sessions, err = change(root, sessions)
	if err != nil {
		return err
	}
	return e.Store.SaveExplorations(id, sessions)
}

func (e Explorer) checkout(ctx context.Context, dir string) (string, string, error) {
	root, err := e.Git.Root(ctx, dir)
	if err != nil {
		return "", "", &ExploreError{Code: ExploreNoWorktree, Err: fmt.Errorf("run redpact explore inside a git worktree: %w", err)}
	}
	return root, evidence.CheckoutID(root), nil
}

func active(sessions []evidence.Exploration) bool {
	return len(sessions) > 0 && sessions[0].Result == "active"
}
