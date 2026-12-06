package baseline

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/ident"
	"github.com/wo658/redpact/internal/domain/testdef"
)

func TestRef(t *testing.T) {
	tests := []struct {
		name string
		git  *fakeGit
		want Ref
	}{
		{name: "base branch with a commit", git: &fakeGit{base: "main", revs: map[string]string{"main^{commit}": "c1", "c1^{tree}": "t1"}}, want: Ref{Repo: "/repo", Branch: "main", Commit: "c1", Tree: "t1"}},
		{name: "no base branch", git: &fakeGit{}, want: Ref{}},
		{name: "base branch without a commit", git: &fakeGit{base: "main", revs: map[string]string{}}, want: Ref{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := New(tt.git, &fakeRunner{}, "/home/state/base").Ref(context.Background(), "/wt")
			if err != nil || got != tt.want {
				t.Fatalf("Ref = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestRun(t *testing.T) {
	git := &fakeGit{}
	run := &fakeRunner{status: map[string]runner.Status{"unit": runner.Failed, "lint": runner.Passed, "web": runner.RunnerFailed}}
	s := New(git, run, "/home/state/base")
	ref := Ref{Repo: "/repo", Branch: "main", Commit: "c1"}
	unit := testdef.Def{Name: "unit", Command: "go test"}
	lint := testdef.Def{Name: "lint", Command: "lint"}
	web := testdef.Def{Name: "web", Command: "npm test", Dir: "web"}
	ctx := context.Background()
	wantPath := "/home/state/base/" + ident.Repo("/repo")

	got, err := s.Run(ctx, ref, []testdef.Def{unit, web}, []string{"PATH=/bin"}, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(got) != 2 || got[0].Status != runner.Failed || got[1].Status != runner.RunnerFailed {
		t.Fatalf("runs = %+v, want unit failed and web not finished", got)
	}
	if !reflect.DeepEqual(git.detached, []string{"/repo " + wantPath + " c1"}) {
		t.Fatalf("detached = %q, want the base worktree at c1", git.detached)
	}
	if !reflect.DeepEqual(run.roots, []string{wantPath}) || !reflect.DeepEqual(run.names, []string{"unit", "web"}) {
		t.Fatalf("ran %q in %q, want unit and web in the base worktree", run.names, run.roots)
	}

	// unit is remembered; lint is new; web did not finish, so it runs again.
	got, err = s.Run(ctx, ref, []testdef.Def{lint, unit, web}, nil, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got[0].Status != runner.Passed || got[1].Status != runner.Failed || got[2].Status != runner.RunnerFailed {
		t.Fatalf("runs = %+v, want lint passed, unit failed, web not finished, in the order asked", got)
	}
	if want := []string{"unit", "web", "lint", "web"}; !reflect.DeepEqual(run.names, want) {
		t.Fatalf("ran %q, want %q", run.names, want)
	}

	// Another commit has no results yet.
	if _, err := s.Run(ctx, Ref{Repo: "/repo", Branch: "main", Commit: "c2"}, []testdef.Def{unit}, nil, nil); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := run.names[len(run.names)-1]; got != "unit" || len(run.names) != 5 {
		t.Fatalf("ran %q, want unit again on the new commit", run.names)
	}

	// Remembered results need no worktree.
	git.err = errors.New("disk full")
	if _, err := s.Run(ctx, ref, []testdef.Def{unit}, nil, nil); err != nil {
		t.Fatalf("Run of a remembered result: %v", err)
	}
	if _, err := s.Run(ctx, ref, []testdef.Def{web}, nil, nil); err == nil {
		t.Fatal("want the worktree error")
	}
}

func TestRunRemembersFailedCaseNames(t *testing.T) {
	cases := []evidence.Case{
		{Suite: "p", Name: "TestOK", Status: evidence.CasePassed},
		{Suite: "p", Name: "TestBad", Status: evidence.CaseFailed, Message: "got 1", Output: "long output", Log: &evidence.LineRange{From: 3, To: 9}},
	}
	run := &fakeRunner{status: map[string]runner.Status{"unit": runner.Failed}, cases: map[string][]evidence.Case{"unit": cases}}
	s := New(&fakeGit{}, run, "/home/state/base")
	ref := Ref{Repo: "/repo", Branch: "main", Commit: "c1"}
	unit := testdef.Def{Name: "unit", Command: "go test -json ./...", Results: &testdef.Results{Format: testdef.GoJSON}}
	ctx := context.Background()

	got, err := s.Run(ctx, ref, []testdef.Def{unit}, nil, nil)
	if err != nil || !reflect.DeepEqual(got[0].Cases, cases) {
		t.Fatalf("first run = %+v, %v; want all cases", got, err)
	}
	got, err = s.Run(ctx, ref, []testdef.Def{unit}, nil, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := []evidence.Case{{Suite: "p", Name: "TestBad", Status: evidence.CaseFailed}}
	if !got[0].CasesRead || !reflect.DeepEqual(got[0].Cases, want) || len(run.names) != 1 {
		t.Fatalf("remembered run = %+v after %d runs; want only the failed case's name", got[0], len(run.names))
	}

	// Results read another way are another command's results.
	unit.Results = &testdef.Results{Format: testdef.JUnit, Path: "out/*.xml"}
	if _, err := s.Run(ctx, ref, []testdef.Def{unit}, nil, nil); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(run.names) != 2 {
		t.Fatalf("ran %q, want unit again for its new results setting", run.names)
	}
}

type fakeGit struct {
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

func (g *fakeGit) Checkout(context.Context, string) (string, string, error) {
	if g.branch != "" {
		return "/repo", g.branch, nil
	}
	return "/repo", "feature", nil
}
func (g *fakeGit) Conflicts(_ context.Context, dir, base, head string) ([]string, error) {
	g.merges = append(g.merges, dir+" "+base+" "+head)
	return g.conflicts, g.mergeErr
}
func (g *fakeGit) Base(context.Context, string) (string, error) { return g.base, nil }
func (g *fakeGit) Resolve(_ context.Context, _, rev string) (string, error) {
	return g.revs[rev], nil
}
func (g *fakeGit) Detached(_ context.Context, repo, path, commit string) error {
	if g.err != nil {
		return g.err
	}
	g.detached = append(g.detached, repo+" "+path+" "+commit)
	return nil
}

type fakeRunner struct {
	status map[string]runner.Status
	cases  map[string][]evidence.Case
	roots  []string
	names  []string
}

func (r *fakeRunner) Run(_ context.Context, root string, defs []testdef.Def, _ []string, _ map[string]string, _ runner.Observer) []runner.TestRun {
	r.roots = append(r.roots, root)
	var out []runner.TestRun
	for _, def := range defs {
		r.names = append(r.names, def.Name)
		cases := r.cases[def.Name]
		out = append(out, runner.TestRun{Name: def.Name, Command: def.Command, Status: r.status[def.Name], Cases: cases, CasesRead: cases != nil})
	}
	return out
}
