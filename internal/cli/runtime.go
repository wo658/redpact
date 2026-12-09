package cli

import (
	"context"
	"errors"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/runner"
)

// Connect reaches the background runtime, starting it when needed.
type Connect func(ctx context.Context) (api.Client, error)

// RuntimeTester hands the run to the runtime, which checks the settings
// and writes the answer.
type RuntimeTester struct {
	Connect Connect
	// Env is this shell's environment. The client sends only the
	// variables the runtime says the selected tests list.
	Env []string
}

func (r RuntimeTester) Test(ctx context.Context, req api.TestRequest, progress func(evidence.Event)) (api.TestOutput, error) {
	client, err := r.Connect(ctx)
	if err != nil {
		return api.TestOutput{}, err
	}
	return client.Test(ctx, req, r.Env, progress)
}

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
