package main

import (
	"context"
	"errors"

	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/infra/git"
	"github.com/wo658/redpact/internal/transport/cli"
)

// remoteDiagrams hands architecture diagrams to the runtime, which alone
// writes them, starting it when needed (decision 0022).
type remoteDiagrams struct {
	home string
}

func (r remoteDiagrams) SubmitDiagram(ctx context.Context, dir string, page []byte) (cli.SubmittedDiagram, error) {
	// Finding the worktree here reports a wrong folder without starting a
	// runtime.
	root, err := git.CLI{}.Root(ctx, dir)
	if err != nil {
		var missing *git.MissingError
		if errors.As(err, &missing) {
			return cli.SubmittedDiagram{}, err
		}
		return cli.SubmittedDiagram{}, &runner.Error{Code: runner.NoWorktree, Err: err}
	}
	client, err := runtimeConnector(r.home).Connect(ctx)
	if err != nil {
		return cli.SubmittedDiagram{}, err
	}
	d, err := client.SubmitDiagram(ctx, root, page)
	if err != nil {
		return cli.SubmittedDiagram{}, err
	}
	return cli.SubmittedDiagram{Diagram: d.Diagram, Link: d.Link}, nil
}
