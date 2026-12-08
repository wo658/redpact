package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/proc"
)

// ExplorationStore keeps each checkout's exploratory sessions, newest
// first.
type ExplorationStore interface {
	LockExplorations(id string) (func(), error)
	Explorations(id string) ([]evidence.Exploration, error)
	SaveExplorations(id string, list []evidence.Exploration) error
}

// ExploreGit finds the worktree of a folder and the commit it explores.
type ExploreGit interface {
	Root(ctx context.Context, dir string) (string, error)
	// Head fails before the first commit: a session names its code.
	Head(ctx context.Context, dir string) (string, error)
}

// Explorer records exploratory HTTP requests as evidence for the worktree
// that holds a folder.
type Explorer struct {
	Store ExplorationStore
	Git   ExploreGit
	Now   func() time.Time
}

// input is a mistake in how explore was called: it exits 2.
func input(msg string) error { return InputError{Err: errors.New(msg)} }

// Run fits Env.Explore: it starts, adds a request to or finishes the
// worktree's active session.
func (e Explorer) Run(ctx context.Context, dir string, args []string, out io.Writer) error {
	if len(args) == 0 {
		return input("expected explore start, curl or finish")
	}
	root, err := e.Git.Root(ctx, dir)
	if err != nil {
		return InputError{Err: fmt.Errorf("run redpact explore inside a git worktree: %w", err)}
	}
	id := evidence.CheckoutID(root)
	unlock, err := e.Store.LockExplorations(id)
	if err != nil {
		return err
	}
	defer unlock()
	sessions, err := e.Store.Explorations(id)
	if err != nil {
		return err
	}
	active := len(sessions) > 0 && sessions[0].Result == "active"
	var requestErr error
	switch args[0] {
	case "start":
		if active {
			return input("finish the active exploration first")
		}
		if len(args) != 2 || strings.TrimSpace(args[1]) == "" {
			return input("expected explore start <title>")
		}
		sha, err := e.Git.Head(ctx, root)
		if err != nil {
			return err
		}
		session := evidence.Exploration{Title: args[1], Commit: sha, Started: e.Now().UTC().Format(time.RFC3339Nano), Result: "active", Requests: []evidence.Exchange{}}
		sessions = append([]evidence.Exploration{session}, sessions...)
	case "curl":
		if !active {
			return input("start an exploration first")
		}
		entry, err := proc.Curl(ctx, args[1:], out)
		if errors.As(err, new(proc.CurlArgError)) {
			return InputError{Err: err}
		}
		if entry.Method == "" {
			return err
		}
		sessions[0].Requests = append(sessions[0].Requests, entry)
		requestErr = err
	case "finish":
		if !active {
			return input("start an exploration first")
		}
		result, note := "observed", ""
		for i := 1; i < len(args); i += 2 {
			if i+1 == len(args) {
				return input("expected a value after " + args[i])
			}
			switch args[i] {
			case "--result":
				result = args[i+1]
			case "--note":
				note = args[i+1]
			default:
				return input("unknown option " + args[i])
			}
		}
		if result != "pass" && result != "fail" && result != "observed" {
			return input("result must be pass, fail or observed")
		}
		sessions[0].Result = result
		sessions[0].Note = note
	default:
		return input("expected explore start, curl or finish")
	}
	if err := e.Store.SaveExplorations(id, sessions); err != nil {
		return err
	}
	return requestErr
}
