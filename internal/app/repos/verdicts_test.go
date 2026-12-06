package repos

import (
	"context"
	"errors"
	"testing"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/history"
	"github.com/wo658/redpact/internal/domain/verdict"
)

func tested(tree string, state verdict.State) evidence.Run {
	at := &evidence.SourceState{Tree: tree}
	return evidence.Run{Info: evidence.Info{Status: evidence.Finished, Verdict: evidence.Verdict{State: state}, Source: &evidence.Source{Start: at, End: at}}}
}

func verdictOf(c history.Commit) string {
	if c.Verdict == nil {
		return ""
	}
	return string(*c.Verdict)
}

func TestVerdictsFill(t *testing.T) {
	tests := []struct {
		name  string
		trees *fakeTrees
		runs  fakeRuns
		want  string
	}{
		{name: "a run tested the commit's tree", trees: &fakeTrees{trees: map[string]string{sha: "t1"}}, runs: fakeRuns{tested("t1", verdict.Blocked)}, want: "blocked"},
		{name: "the newest run wins", trees: &fakeTrees{trees: map[string]string{sha: "t1"}}, runs: fakeRuns{tested("t1", verdict.Ready), tested("t1", verdict.Blocked)}, want: "ready"},
		{name: "no run tested the tree", trees: &fakeTrees{trees: map[string]string{sha: "t1"}}, runs: fakeRuns{tested("t2", verdict.Ready)}},
		{name: "no runs: the trees are not even read", trees: &fakeTrees{err: errors.New("must not be called")}},
		{name: "trees that cannot be read leave the commits as they are", trees: &fakeTrees{err: errors.New("broken")}, runs: fakeRuns{tested("t1", verdict.Ready)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			commits := []history.Commit{{SHA: sha}}
			Verdicts{Git: tt.trees, Runs: tt.runs}.Fill(context.Background(), "/r1", commits)
			if got := verdictOf(commits[0]); got != tt.want {
				t.Fatalf("verdict = %q, want %q", got, tt.want)
			}
			if tt.trees.err == nil && tt.trees.asked != "/r1" {
				t.Fatalf("trees read in %q, want /r1", tt.trees.asked)
			}
		})
	}
}

// The repository graph and a checkout's graph carry commit verdicts.
func TestJudgedGraphs(t *testing.T) {
	s, _ := newService()
	trees := &fakeTrees{trees: map[string]string{sha: "t1"}}
	j := Judged{Service: s, Verdicts: Verdicts{Git: trees, Runs: fakeRuns{tested("t1", verdict.Ready)}}}
	ctx := context.Background()

	g, err := j.Graph(ctx, "r1")
	if err != nil || len(g.Commits) != 1 || verdictOf(g.Commits[0]) != "ready" || trees.asked != "/r1" {
		t.Fatalf("Graph = %+v, %v (trees read in %q); want one ready commit read in /r1", g.Commits, err, trees.asked)
	}
	commits, err := j.CheckoutGraph(ctx, "c1")
	if err != nil || len(commits) != 1 || verdictOf(commits[0]) != "ready" || trees.asked != "/wt/c1" {
		t.Fatalf("CheckoutGraph = %+v, %v (trees read in %q); want one ready commit read in /wt/c1", commits, err, trees.asked)
	}
	if _, err := j.Graph(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Graph(nope) error = %v, want ErrNotFound", err)
	}
	if _, err := j.CheckoutGraph(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("CheckoutGraph(nope) error = %v, want ErrNotFound", err)
	}
}

type fakeRuns []evidence.Run

func (r fakeRuns) Latest(string, int) []evidence.Run { return r }

type fakeTrees struct {
	trees map[string]string
	err   error
	asked string
}

func (f *fakeTrees) Trees(_ context.Context, dir string, shas []string) (map[string]string, error) {
	f.asked = dir
	return f.trees, f.err
}
