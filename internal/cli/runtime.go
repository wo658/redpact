package cli

import (
	"context"
	"errors"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/runner"
)

// Connect reaches the background runtime, starting it when needed.
type Connect func(ctx context.Context) (api.Client, error)

// RuntimeTester hands the run to the runtime.
type RuntimeTester struct {
	Connect Connect
	// Runner checks the settings here, without a runtime.
	Runner runner.Service
	// Env is this shell's environment; tests get only what they list.
	Env []string
}

func (r RuntimeTester) Test(ctx context.Context, req TestRequest) (Tested, error) {
	// Checking here reports settings problems without a runtime and names
	// the variables the tests may take from this shell. Without the changes
	// port it plans every default test, so passthrough covers any selection.
	plan, err := r.Runner.Check(ctx, runner.Request{Dir: req.Dir, Names: req.Names, Scope: req.Scope})
	if err != nil {
		return Tested{}, err
	}
	var passthrough []string
	for _, def := range plan.Tests {
		passthrough = append(passthrough, def.Env.Passthrough...)
	}
	client, err := r.Connect(ctx)
	if err != nil {
		return Tested{}, err
	}
	return testInRuntime(ctx, client, req, evidence.FilterEnv(r.Env, passthrough))
}

// runtimeClient is the part of api.Client that runs tests.
type runtimeClient interface {
	Test(ctx context.Context, dir string, names []string, sc config.Scope, env []string, progress func(evidence.Event)) (evidence.Run, error)
	Link(id string) string
}

func testInRuntime(ctx context.Context, client runtimeClient, req TestRequest, env []string) (Tested, error) {
	run, err := client.Test(ctx, req.Dir, req.Names, req.Scope, env, req.Progress)
	if run.ID == "" {
		return Tested{}, err
	}
	// Once queued, the run is the runtime's: even when waiting for it fails
	// or is interrupted, the CLI can still point at it.
	return Tested{Run: run, Link: client.Link(run.ID)}, err
}

// LocalTester runs and records tests in this process.
type LocalTester struct {
	Recorder runner.Recorder
	Env      []string
}

func (l LocalTester) Test(ctx context.Context, req TestRequest) (Tested, error) {
	rec := l.Recorder
	if req.Progress != nil {
		rec.Events = publishFunc(req.Progress)
	}
	run, err := rec.Test(ctx, runner.RecordRequest{Dir: req.Dir, Names: req.Names, Scope: req.Scope, Env: l.Env})
	return Tested{Run: run}, err
}

// publishFunc turns a progress callback into an evidence.Publisher.
type publishFunc func(evidence.Event)

func (f publishFunc) Publish(e evidence.Event) { f(e) }

// RuntimeDiagrams hands architecture diagrams to the runtime, which alone
// writes them.
type RuntimeDiagrams struct {
	Connect Connect
}

func (r RuntimeDiagrams) SubmitDiagram(ctx context.Context, dir string, page []byte) (SubmittedDiagram, error) {
	// Finding the worktree here reports a wrong folder without starting a
	// runtime.
	root, err := worktreeRoot(ctx, dir)
	if err != nil {
		return SubmittedDiagram{}, err
	}
	client, err := r.Connect(ctx)
	if err != nil {
		return SubmittedDiagram{}, err
	}
	d, err := client.SubmitDiagram(ctx, root, page)
	if err != nil {
		return SubmittedDiagram{}, err
	}
	return SubmittedDiagram{Diagram: d.Diagram, Link: d.Link}, nil
}

// worktreeRoot finds the worktree holding dir. A missing git keeps its own
// error; any other failure means dir is no worktree.
func worktreeRoot(ctx context.Context, dir string) (string, error) {
	root, err := git.CLI{}.Root(ctx, dir)
	if err == nil {
		return root, nil
	}
	var missing *git.MissingError
	if errors.As(err, &missing) {
		return "", err
	}
	return "", &runner.Error{Code: runner.NoWorktree, Err: err}
}
