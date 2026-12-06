package record

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/app/baseline"
	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/testdef"
	"github.com/wo658/redpact/internal/domain/verdict"
)

type fakeResults struct {
	cases []evidence.Case
	err   error
}

func (f fakeResults) Start(_, _ string, _ testdef.Results) func([]byte) ([]evidence.Case, error) {
	return func([]byte) ([]evidence.Case, error) { return f.cases, f.err }
}

const resultSettings = `{"tests": {
  "unit": {"mode": "in-process", "dir": "svc", "command": "unit-cmd", "results": {"format": "go-json"}}
}}`

func TestTestComparesCasesWithTheBase(t *testing.T) {
	ref := baseline.Ref{Repo: "/main", Branch: "main", Commit: "b1b1b1b1b1", Tree: "base-tree"}
	here := []evidence.Case{
		{Suite: "p", Name: "TestOK", Status: evidence.CasePassed},
		{Suite: "p", Name: "TestNew", Status: evidence.CaseFailed, Message: "new"},
		{Suite: "p", Name: "TestOld", Status: evidence.CaseFailed, Message: "old"},
	}
	baseCases := []evidence.Case{
		{Suite: "p", Name: "TestNew", Status: evidence.CasePassed},
		{Suite: "p", Name: "TestOld", Status: evidence.CaseFailed},
	}
	// More failed cases than a test keeps, the last one failing on the base.
	var many, manyBase []evidence.Case
	for i := range evidence.MaxCases + 2 {
		many = append(many, evidence.Case{Suite: "p", Name: fmt.Sprintf("TestF%03d", i), Status: evidence.CaseFailed})
	}
	manyBase = append(manyBase, many[len(many)-1])
	tests := []struct {
		name          string
		tree          string
		baseStatus    runner.Status
		baseCases     []evidence.Case
		baseRead      bool
		baseNote      string
		here          []evidence.Case
		readErr       error
		wantState     verdict.TestState
		wantStates    []verdict.TestState
		wantCompared  bool
		wantNew       int
		wantOnBase    int
		wantCounts    *evidence.CaseCounts
		wantWarnings  []string
		wantCaseCount int
	}{
		{
			name: "cases split into new and failing on the base", tree: "t1",
			baseStatus: runner.Failed, baseCases: baseCases, baseRead: true,
			wantState:    verdict.BrokenOnBase,
			wantStates:   []verdict.TestState{verdict.NewFailure, verdict.BrokenOnBase},
			wantCompared: true, wantNew: 1, wantOnBase: 1,
			wantCounts:   &evidence.CaseCounts{Passed: 1, Failed: 2},
			wantWarnings: []string{"unit fails on main too (b1b1b1b), so this worktree did not break it."},
		},
		{
			name: "the base results were not read", tree: "t1",
			baseStatus: runner.Failed, baseCases: nil, baseRead: false,
			baseNote:   "cannot read the results: no go test -json events",
			wantState:  verdict.BrokenOnBase,
			wantStates: []verdict.TestState{"", ""},
			wantCounts: &evidence.CaseCounts{Passed: 1, Failed: 2},
			wantWarnings: []string{
				"unit on main: cannot read the results: no go test -json events; its cases were not compared.",
				"unit fails on main too (b1b1b1b), so this worktree did not break it.",
			},
		},
		{
			name: "counts cover the failed cases a test does not keep", tree: "t1", here: many,
			baseStatus: runner.Failed, baseCases: manyBase, baseRead: true,
			wantState:    verdict.BrokenOnBase,
			wantCompared: true, wantNew: evidence.MaxCases + 1, wantOnBase: 1,
			wantCounts:    &evidence.CaseCounts{Failed: evidence.MaxCases + 2},
			wantCaseCount: evidence.MaxCases,
			wantWarnings:  []string{"unit fails on main too (b1b1b1b), so this worktree did not break it."},
		},
		{
			name: "the base ran the base's own code", tree: "base-tree",
			wantState:    verdict.BrokenOnBase,
			wantStates:   []verdict.TestState{verdict.BrokenOnBase, verdict.BrokenOnBase},
			wantCompared: true, wantOnBase: 2,
			wantCounts: &evidence.CaseCounts{Passed: 1, Failed: 2},
			wantWarnings: []string{
				"unit fails on main too (b1b1b1b), so this worktree did not break it.",
			},
		},
		{
			name: "results that cannot be read leave a note", tree: "t1",
			baseStatus: runner.Passed, readErr: errors.New("no go test -json events"),
			wantState: verdict.NewFailure,
			wantWarnings: []string{
				"unit: cannot read the results: no go test -json events",
			},
		},
		{
			name: "results read in part keep their counts uncompared", tree: "t1",
			here:       here[:2],
			baseStatus: runner.Failed, baseCases: baseCases, baseRead: true,
			readErr:    errors.New("b.xml: XML syntax error"),
			wantState:  verdict.BrokenOnBase,
			wantStates: []verdict.TestState{""},
			wantCounts: &evidence.CaseCounts{Passed: 1, Failed: 1},
			wantWarnings: []string{
				"unit: cannot read the results: b.xml: XML syntax error",
				"unit fails on main too (b1b1b1b), so this worktree did not break it.",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.files.write(root+"/.redpact/settings.json", []byte(resultSettings))
			cases := here
			if tt.here != nil {
				cases = tt.here
			}
			h.service.Runner.Results = fakeResults{cases: cases, err: tt.readErr}
			if tt.readErr != nil && tt.here == nil {
				h.service.Runner.Results = fakeResults{err: tt.readErr}
			}
			h.worktree.states = []sourceState{{commit: "c1", tree: tt.tree}, {commit: "c1", tree: tt.tree}}
			h.service.Base = &fakeBaseline{ref: ref, status: tt.baseStatus, cases: tt.baseCases, casesRead: tt.baseRead, resultsNote: tt.baseNote}
			run, err := h.service.Test(context.Background(), Request{Dir: root, Env: []string{"PATH=/bin"}})
			if err != nil {
				t.Fatalf("Test: %v", err)
			}
			unit := run.Tests[0]
			if unit.State != tt.wantState {
				t.Fatalf("state = %s, want %s: cases refine the command's state, never replace it", unit.State, tt.wantState)
			}
			var states []verdict.TestState
			for _, c := range unit.Cases {
				states = append(states, c.State)
				if c.Status != evidence.CaseFailed {
					t.Fatalf("case %+v kept, want failed cases only", c)
				}
			}
			if tt.wantCaseCount > 0 {
				if len(unit.Cases) != tt.wantCaseCount {
					t.Fatalf("kept %d cases, want %d", len(unit.Cases), tt.wantCaseCount)
				}
			} else if !reflect.DeepEqual(states, tt.wantStates) {
				t.Fatalf("case states %v, want %v", states, tt.wantStates)
			}
			if unit.CasesCompared != tt.wantCompared || unit.NewFailures != tt.wantNew || unit.BaseFailures != tt.wantOnBase {
				t.Fatalf("compared %t, %d new, %d on base; want %t, %d, %d", unit.CasesCompared, unit.NewFailures, unit.BaseFailures, tt.wantCompared, tt.wantNew, tt.wantOnBase)
			}
			if !reflect.DeepEqual(unit.CaseCounts, tt.wantCounts) {
				t.Fatalf("counts = %+v, want %+v", unit.CaseCounts, tt.wantCounts)
			}
			if !reflect.DeepEqual(run.Warnings, tt.wantWarnings) {
				t.Fatalf("warnings = %q, want %q", run.Warnings, tt.wantWarnings)
			}
		})
	}
}
