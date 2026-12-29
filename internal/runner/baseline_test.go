package runner

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
)

func TestRef(t *testing.T) {
	tests := []struct {
		name string
		git  *fakeBaselineGit
		want Ref
	}{
		{name: "base branch with a commit", git: &fakeBaselineGit{base: "main", revs: map[string]string{"main^{commit}": "c1", "c1^{tree}": "t1"}}, want: Ref{Repo: "/repo", Branch: "main", Commit: "c1", Tree: "t1"}},
		{name: "no base branch", git: &fakeBaselineGit{}, want: Ref{}},
		{name: "base branch without a commit", git: &fakeBaselineGit{base: "main", revs: map[string]string{}}, want: Ref{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewBaseline(tt.git, &fakeRunner{}, "/home/state/base").Ref(context.Background(), "/wt")
			if err != nil || got != tt.want {
				t.Fatalf("Ref = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestBaselineRun(t *testing.T) {
	git := &fakeBaselineGit{}
	run := &fakeRunner{status: map[string]Status{"unit": Failed, "lint": Passed, "web": RunnerFailed}}
	s := NewBaseline(git, run, "/home/state/base")
	ref := Ref{Repo: "/repo", Branch: "main", Commit: "c1"}
	unit := config.Def{Name: "unit", Command: "go test"}
	lint := config.Def{Name: "lint", Command: "lint"}
	web := config.Def{Name: "web", Command: "npm test", Dir: "web"}
	ctx := context.Background()
	wantPath := "/home/state/base/" + evidence.RepoID("/repo")

	got, err := s.Run(ctx, ref, []config.Def{unit, web}, false, []string{"PATH=/bin"}, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(got) != 2 || got[0].Status != Failed || got[1].Status != RunnerFailed {
		t.Fatalf("runs = %+v, want unit failed and web not finished", got)
	}
	if !reflect.DeepEqual(git.detached, []string{"/repo " + wantPath + " c1"}) {
		t.Fatalf("detached = %q, want the base worktree at c1", git.detached)
	}
	if !reflect.DeepEqual(run.roots, []string{wantPath}) || !reflect.DeepEqual(run.names, []string{"unit", "web"}) {
		t.Fatalf("ran %q in %q, want unit and web in the base worktree", run.names, run.roots)
	}

	// unit is remembered; lint is new; web did not finish, so it runs again.
	got, err = s.Run(ctx, ref, []config.Def{lint, unit, web}, false, nil, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got[0].Status != Passed || got[1].Status != Failed || got[2].Status != RunnerFailed {
		t.Fatalf("runs = %+v, want lint passed, unit failed, web not finished, in the order asked", got)
	}
	if want := []string{"unit", "web", "lint", "web"}; !reflect.DeepEqual(run.names, want) {
		t.Fatalf("ran %q, want %q", run.names, want)
	}

	// Another commit has no results yet.
	if _, err := s.Run(ctx, Ref{Repo: "/repo", Branch: "main", Commit: "c2"}, []config.Def{unit}, false, nil, nil); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := run.names[len(run.names)-1]; got != "unit" || len(run.names) != 5 {
		t.Fatalf("ran %q, want unit again on the new commit", run.names)
	}

	// Remembered results need no worktree.
	git.err = errors.New("disk full")
	if _, err := s.Run(ctx, ref, []config.Def{unit}, false, nil, nil); err != nil {
		t.Fatalf("Run of a remembered result: %v", err)
	}
	if _, err := s.Run(ctx, ref, []config.Def{web}, false, nil, nil); err == nil {
		t.Fatal("want the worktree error")
	}
}

func TestRunRemembersFailedCaseNames(t *testing.T) {
	cases := []evidence.Case{
		{Suite: "p", Name: "TestOK", Status: evidence.CaseStatusPassed},
		{Suite: "p", Name: "TestBad", Status: evidence.CaseStatusFailed, Message: "got 1", Output: "long output", Log: &evidence.LineRange{From: 3, To: 9}},
	}
	run := &fakeRunner{status: map[string]Status{"unit": Failed}, cases: map[string][]evidence.Case{"unit": cases}}
	s := NewBaseline(&fakeBaselineGit{}, run, "/home/state/base")
	ref := Ref{Repo: "/repo", Branch: "main", Commit: "c1"}
	unit := config.Def{Name: "unit", Command: "go test -json ./...", Results: &config.Results{Format: config.GoJSON}}
	ctx := context.Background()

	got, err := s.Run(ctx, ref, []config.Def{unit}, false, nil, nil)
	if err != nil || !reflect.DeepEqual(got[0].Cases, cases) {
		t.Fatalf("first run = %+v, %v; want all cases", got, err)
	}
	got, err = s.Run(ctx, ref, []config.Def{unit}, false, nil, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := []evidence.Case{{Suite: "p", Name: "TestBad", Status: evidence.CaseStatusFailed}}
	if !got[0].CasesRead || !reflect.DeepEqual(got[0].Cases, want) || len(run.names) != 1 {
		t.Fatalf("remembered run = %+v after %d runs; want only the failed case's name", got[0], len(run.names))
	}

	// Results read another way are another command's results.
	unit.Results = &config.Results{Format: config.JUnit, Path: "out/*.xml"}
	if _, err := s.Run(ctx, ref, []config.Def{unit}, false, nil, nil); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(run.names) != 2 {
		t.Fatalf("ran %q, want unit again for its new results setting", run.names)
	}
}

// A result remembered for a worktree that runs in a container must not answer
// one that runs on the host.
func TestRunRemembersWhereTheWorktreeRan(t *testing.T) {
	run := &fakeRunner{status: map[string]Status{"unit": Failed}, ws: &config.Workspace{Image: "node"}}
	s := NewBaseline(&fakeBaselineGit{}, run, "/home/state/base")
	ref := Ref{Repo: "/repo", Branch: "main", Commit: "c1"}
	defs := []config.Def{{Name: "unit", Command: "go test"}}
	for range 2 {
		if _, err := s.Run(context.Background(), ref, defs, true, nil, nil); err != nil {
			t.Fatalf("Run in a container: %v", err)
		}
	}
	if len(run.names) != 1 {
		t.Fatalf("ran %q, want unit once and remembered", run.names)
	}
	if got, err := s.Run(context.Background(), ref, defs, false, nil, nil); err == nil {
		t.Fatalf("Run on the host = %+v, want an error: the base branch runs in a container", got)
	}
}

type fakeBaselineGit struct {
	// repo is the main worktree; /repo when empty.
	repo     string
	base     string
	revs     map[string]string
	detached []string
	err      error
	// branch is the worktree's branch; "feature" when empty.
	branch    string
	conflicts []string
	mergeErr  error
	merges    []string
}

func (g *fakeBaselineGit) Checkout(context.Context, string) (string, string, error) {
	return cmp.Or(g.repo, "/repo"), cmp.Or(g.branch, "feature"), nil
}
func (g *fakeBaselineGit) Conflicts(_ context.Context, dir, base, head string) ([]string, error) {
	g.merges = append(g.merges, dir+" "+base+" "+head)
	return g.conflicts, g.mergeErr
}
func (g *fakeBaselineGit) Base(context.Context, string) (string, error) { return g.base, nil }
func (g *fakeBaselineGit) Resolve(_ context.Context, _, rev string) (string, error) {
	return g.revs[rev], nil
}
func (g *fakeBaselineGit) Detached(_ context.Context, repo, path, commit string) error {
	if g.err != nil {
		return g.err
	}
	g.detached = append(g.detached, repo+" "+path+" "+commit)
	return nil
}

type fakeRunner struct {
	status map[string]Status
	cases  map[string][]evidence.Case
	roots  []string
	names  []string
	// locals stands for the repository's local values.
	locals string
	// ws is the base commit's workspace.
	ws *config.Workspace
}

func (r *fakeRunner) Workspace(string, string) (*config.Workspace, error) { return r.ws, nil }

func (r *fakeRunner) Conditions(_ context.Context, _ string, def config.Def, _ bool, _ []string) string {
	return fmt.Sprint(def.Env, def.Uses, r.locals)
}

func (r *fakeRunner) RunIn(_ context.Context, root string, defs []config.Def, _ *config.Workspace, _ []string, _ map[string]string, _ Observer) []TestRun {
	r.roots = append(r.roots, root)
	var out []TestRun
	for _, def := range defs {
		r.names = append(r.names, def.Name)
		cases := r.cases[def.Name]
		out = append(out, TestRun{Name: def.Name, Command: def.Command, Status: r.status[def.Name], Cases: cases, CasesRead: cases != nil})
	}
	return out
}

// Settings kept out of Git change without a commit, so a result from another
// image must not answer for the one they name now.
func TestRunForgetsResultsOfAnotherLocalWorkspace(t *testing.T) {
	run := &fakeRunner{status: map[string]Status{"unit": Failed}, ws: &config.Workspace{Image: "node:22"}}
	s := NewBaseline(&fakeBaselineGit{}, run, "/home/state/base")
	ref := Ref{Repo: "/repo", Branch: "main", Commit: "c1"}
	defs := []config.Def{{Name: "unit", Command: "go test"}}
	for _, image := range []string{"node:22", "node:24", "node:24"} {
		run.ws = &config.Workspace{Image: image}
		if _, err := s.Run(context.Background(), ref, defs, true, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if len(run.names) != 2 {
		t.Fatalf("ran unit %d times, want once per image", len(run.names))
	}
}

// A base result answers only for a run under the same conditions: the same
// command in another environment can fail for another reason.
func TestBaselineRemembersResultsByTheirConditions(t *testing.T) {
	run := &fakeRunner{status: map[string]Status{"unit": Failed}}
	s := NewBaseline(&fakeBaselineGit{}, run, "/home/state/base")
	ref := Ref{Repo: "/repo", Branch: "main", Commit: "c1"}
	unit := config.Def{Name: "unit", Command: "go test"}
	withEnv, withService := unit, unit
	withEnv.Env.Set = map[string]string{"MODE": "strict"}
	withService.Uses = []string{"mysql"}
	steps := []struct {
		name   string
		def    config.Def
		locals string
		runs   int
	}{
		{name: "first", def: unit, runs: 1},
		{name: "again", def: unit, runs: 1},
		{name: "another environment", def: withEnv, runs: 2},
		{name: "another service", def: withService, runs: 3},
		{name: "another local value", def: unit, locals: "changed", runs: 4},
		{name: "back to the first", def: unit, runs: 4},
	}
	for _, step := range steps {
		run.locals = step.locals
		if _, err := s.Run(context.Background(), ref, []config.Def{step.def}, false, []string{}, nil); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if len(run.names) != step.runs {
			t.Fatalf("%s: ran unit %d times so far, want %d", step.name, len(run.names), step.runs)
		}
	}
}
