package cli

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/proc"
)

// Explorations keeps the exploratory sessions of the worktree holding a
// folder and answers as the runtime does.
type Explorations interface {
	State(ctx context.Context, dir string) (api.ExploreOutput, error)
	Start(ctx context.Context, dir, title string) (api.ExploreOutput, error)
	Add(ctx context.Context, dir string, entry evidence.Exchange) (api.ExploreOutput, error)
	Finish(ctx context.Context, dir, result, note string) (api.ExploreOutput, error)
}

// RuntimeExplorations asks the runtime, which owns the data folder the
// sessions are kept in and the lock that keeps two commands in one
// worktree from dropping each other's requests.
type RuntimeExplorations struct {
	Connect Connect
}

func (r RuntimeExplorations) State(ctx context.Context, dir string) (api.ExploreOutput, error) {
	client, err := r.Connect(ctx)
	if err != nil {
		return api.ExploreOutput{}, err
	}
	return client.ExplorationState(ctx, dir)
}

func (r RuntimeExplorations) Start(ctx context.Context, dir, title string) (api.ExploreOutput, error) {
	client, err := r.Connect(ctx)
	if err != nil {
		return api.ExploreOutput{}, err
	}
	return client.StartExploration(ctx, dir, title)
}

func (r RuntimeExplorations) Add(ctx context.Context, dir string, entry evidence.Exchange) (api.ExploreOutput, error) {
	client, err := r.Connect(ctx)
	if err != nil {
		return api.ExploreOutput{}, err
	}
	return client.AddExploredRequest(ctx, dir, entry)
}

func (r RuntimeExplorations) Finish(ctx context.Context, dir, result, note string) (api.ExploreOutput, error) {
	client, err := r.Connect(ctx)
	if err != nil {
		return api.ExploreOutput{}, err
	}
	return client.FinishExploration(ctx, dir, result, note)
}

// Explorer records exploratory HTTP requests as evidence for the worktree
// that holds a folder. The runtime keeps the record; the request itself is
// sent from here, so it leaves from the agent's own network and sandbox,
// its body streams to the agent's stdout as curl writes it, and the
// runtime never fetches a URL an agent names.
type Explorer struct {
	Records Explorations
}

// input is a mistake in how explore was called: it exits 2.
func input(msg string) error { return InputError{Err: errors.New(msg)} }

// Run fits Env.Explore: it starts, adds a request to or finishes the
// worktree's active session.
func (e Explorer) Run(ctx context.Context, dir string, args []string, out io.Writer) error {
	if len(args) == 0 {
		return input("expected explore start, curl or finish")
	}
	// The state comes first so the worktree is checked, and a request is
	// never sent outside a session.
	state, err := answered(e.Records.State(ctx, dir))
	if err != nil {
		return err
	}
	active := state.Active != nil && *state.Active
	switch args[0] {
	case "start":
		if active {
			return input("finish the active exploration first")
		}
		// The runtime checks the title and result too; checking them here
		// first keeps the order of today's messages.
		if len(args) != 2 || strings.TrimSpace(args[1]) == "" {
			return input("expected explore start <title>")
		}
		_, err := answered(e.Records.Start(ctx, dir, args[1]))
		return err
	case "curl":
		if !active {
			return input("start an exploration first")
		}
		entry, requestErr := proc.Curl(ctx, args[1:], out)
		if errors.As(requestErr, new(proc.CurlArgError)) {
			return InputError{Err: requestErr}
		}
		if entry.Method == "" {
			return requestErr
		}
		if _, err := answered(e.Records.Add(ctx, dir, entry)); err != nil {
			return err
		}
		return requestErr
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
		_, err := answered(e.Records.Finish(ctx, dir, result, note))
		return err
	default:
		return input("expected explore start, curl or finish")
	}
}

// answered turns the runtime's refusal into the error explore prints: a
// mistake in the call exits 2, anything else 1.
func answered(out api.ExploreOutput, err error) (api.ExploreOutput, error) {
	if err != nil {
		return out, err
	}
	if out.Error == nil {
		return out, nil
	}
	if out.Error.Code == "internal" {
		return out, errors.New(out.Error.Message)
	}
	return out, InputError{Err: errors.New(out.Error.Message)}
}
