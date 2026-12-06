package repos

import (
	"context"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/history"
)

// Runs lists stored runs newest first, optionally for one checkout and at
// most limit (0 means all).
type Runs interface {
	Latest(checkout string, limit int) []evidence.Run
}

// Trees reads the tree of each commit, by commit ID.
type Trees interface {
	Trees(ctx context.Context, dir string, shas []string) (map[string]string, error)
}

// Verdicts gives commits the verdict of the run that tested their tree
// (decision 0014).
type Verdicts struct {
	Git  Trees
	Runs Runs
}

// Fill sets the verdict of each commit a run tested, reading Git in dir. A
// verdict is an extra: when the trees cannot be read the commits are still
// worth showing, so they keep null.
func (v Verdicts) Fill(ctx context.Context, dir string, commits []history.Commit) {
	// Runs of every checkout count: the same tree is the same code.
	verdicts := evidence.TreeVerdicts(v.Runs.Latest("", 0))
	if len(verdicts) == 0 || len(commits) == 0 {
		return
	}
	shas := make([]string, len(commits))
	for i, c := range commits {
		shas[i] = c.SHA
	}
	trees, err := v.Git.Trees(ctx, dir, shas)
	if err != nil {
		return
	}
	history.Judge(commits, trees, verdicts)
}

// Judged is a Service whose graphs carry commit verdicts.
type Judged struct {
	*Service
	Verdicts Verdicts
}

// Graph is Service.Graph with commit verdicts.
func (j Judged) Graph(ctx context.Context, id string) (history.Graph, error) {
	return j.graph(ctx, id, &j.Verdicts)
}

// CheckoutGraph is Service.CheckoutGraph with commit verdicts.
func (j Judged) CheckoutGraph(ctx context.Context, id string) ([]history.Commit, error) {
	commits, err := j.Service.CheckoutGraph(ctx, id)
	if err != nil {
		return commits, err
	}
	c, err := j.checkout(id)
	if err != nil {
		return commits, err
	}
	j.Verdicts.Fill(ctx, c.Path, commits)
	return commits, nil
}
