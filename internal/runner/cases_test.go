package runner

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
)

type fakeRecordResults struct {
	cases []evidence.Case
	err   error
}

func (f fakeRecordResults) Start(_, _ string, _ config.Results) func([]byte) ([]evidence.Case, error) {
	return func([]byte) ([]evidence.Case, error) { return f.cases, f.err }
}

const resultSettings = `{"tests": {
  "unit": {"mode": "in-process", "dir": "svc", "command": "unit-cmd", "results": {"format": "go-json"}}
}}`

func TestTestComparesCasesWithTheBase(t *testing.T) {
	ref := Ref{Repo: "/main", Branch: "main", Commit: "b1b1b1b1b1", Tree: "base-tree"}
	here := []evidence.Case{
		{Suite: "p", Name: "TestOK", Status: evidence.CaseStatusPassed},
		{Suite: "p", Name: "TestNew", Status: evidence.CaseStatusFailed, Message: "new"},
		{Suite: "p", Name: "TestOld", Status: evidence.CaseStatusFailed, Message: "old"},
	}
	baseCases := []evidence.Case{
		{Suite: "p", Name: "TestNew", Status: evidence.CaseStatusPassed},
		{Suite: "p", Name: "TestOld", Status: evidence.CaseStatusFailed},
	}
	// More failed cases than a test keeps, the last one failing on the base.
	var many, manyBase []evidence.Case
	for i := range evidence.MaxCases + 2 {
		many = append(many, evidence.Case{Suite: "p", Name: fmt.Sprintf("TestF%03d", i), Status: evidence.CaseStatusFailed})
	}
	manyBase = append(manyBase, many[len(many)-1])
	tests := []struct {
		name          string
		tree          string
		baseStatus    Status
		baseCases     []evidence.Case
		baseRead      bool
		baseNote      string
		here          []evidence.Case
		readErr       error
		wantState     evidence.TestState
		wantStates    []evidence.TestState
		wantCompared  bool
		wantNew       int
		wantOnBase    int
		wantCounts    *evidence.CaseCounts
		wantWarnings  []string
		wantCaseCount int
	}{
		{
			name: "different failures on each branch", tree: "t1", here: here[1:2],
			baseStatus: Failed, baseCases: baseCases, baseRead: true,
			wantState:    evidence.TestStateNewFailure,
			wantStates:   []evidence.TestState{evidence.TestStateNewFailure},
			wantCompared: true, wantNew: 1,
			wantCounts: &evidence.CaseCounts{Failed: 1},
		},
		{
			name: "same failure on different trees", tree: "t1", here: here[2:],
			baseStatus: Failed, baseCases: baseCases, baseRead: true,
			wantState:    evidence.TestStateBrokenOnBase,
			wantStates:   []evidence.TestState{evidence.TestStateBrokenOnBase},
			wantCompared: true, wantOnBase: 1,
			wantCounts:   &evidence.CaseCounts{Failed: 1},
			wantWarnings: []string{"unit fails on main too (b1b1b1b), so this worktree did not break it."},
		},
		{
			name: "no failed case explains the exit code", tree: "t1", here: here[:1],
			baseStatus: Failed, baseCases: baseCases, baseRead: true,
			wantState:    evidence.TestStateNotCompared,
			wantCompared: true,
			wantCounts:   &evidence.CaseCounts{Passed: 1},
		},
		{
			name: "cases split into new and failing on the base", tree: "t1",
			baseStatus: Failed, baseCases: baseCases, baseRead: true,
			wantState:    evidence.TestStateNewFailure,
			wantStates:   []evidence.TestState{evidence.TestStateNewFailure, evidence.TestStateBrokenOnBase},
			wantCompared: true, wantNew: 1, wantOnBase: 1,
			wantCounts: &evidence.CaseCounts{Passed: 1, Failed: 2},
		},
		{
			name: "the base results were not read", tree: "t1",
			baseStatus: Failed, baseCases: nil, baseRead: false,
			baseNote:   "cannot read the results: no go test -json events",
			wantState:  evidence.TestStateNotCompared,
			wantStates: []evidence.TestState{"", ""},
			wantCounts: &evidence.CaseCounts{Passed: 1, Failed: 2},
			wantWarnings: []string{
				"unit on main: cannot read the results: no go test -json events; its cases were not compared.",
			},
		},
		{
			name: "counts cover the failed cases a test does not keep", tree: "t1", here: many,
			baseStatus: Failed, baseCases: manyBase, baseRead: true,
			wantState:    evidence.TestStateNewFailure,
			wantCompared: true, wantNew: evidence.MaxCases + 1, wantOnBase: 1,
			wantCounts:    &evidence.CaseCounts{Failed: evidence.MaxCases + 2},
			wantCaseCount: evidence.MaxCases,
		},
		{
			name: "the base ran the base's own code", tree: "base-tree",
			wantState:    evidence.TestStateBrokenOnBase,
			wantStates:   []evidence.TestState{evidence.TestStateBrokenOnBase, evidence.TestStateBrokenOnBase},
			wantCompared: true, wantOnBase: 2,
			wantCounts: &evidence.CaseCounts{Passed: 1, Failed: 2},
			wantWarnings: []string{
				"unit fails on main too (b1b1b1b), so this worktree did not break it.",
			},
		},
		{
			name: "results that cannot be read leave a note", tree: "t1",
			baseStatus: Passed, readErr: errors.New("no go test -json events"),
			wantState: evidence.TestStateNewFailure,
			wantWarnings: []string{
				"unit: cannot read the results: no go test -json events",
			},
		},
		{
			name: "results read in part keep their counts uncompared", tree: "t1",
			here:       here[:2],
			baseStatus: Failed, baseCases: baseCases, baseRead: true,
			readErr:    errors.New("b.xml: XML syntax error"),
			wantState:  evidence.TestStateNotCompared,
			wantStates: []evidence.TestState{""},
			wantCounts: &evidence.CaseCounts{Passed: 1, Failed: 1},
			wantWarnings: []string{
				"unit: cannot read the results: b.xml: XML syntax error",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.files.write(recordRoot+"/.redpact/settings.json", []byte(resultSettings))
			cases := here
			if tt.here != nil {
				cases = tt.here
			}
			h.service.Runner.Results = fakeRecordResults{cases: cases, err: tt.readErr}
			if tt.readErr != nil && tt.here == nil {
				h.service.Runner.Results = fakeRecordResults{err: tt.readErr}
			}
			h.worktree.states = []sourceState{{commit: "c1", tree: tt.tree}, {commit: "c1", tree: tt.tree}}
			h.service.Base = &fakeBaseline{ref: ref, status: tt.baseStatus, cases: tt.baseCases, casesRead: tt.baseRead, resultsNote: tt.baseNote}
			run, err := h.service.Test(context.Background(), RecordRequest{Dir: recordRoot, Env: []string{"PATH=/bin"}})
			if err != nil {
				t.Fatalf("Test: %v", err)
			}
			unit := run.Tests[0]
			wantVerdict := map[evidence.TestState]evidence.State{
				evidence.TestStateNewFailure:   evidence.StateBlocked,
				evidence.TestStateBrokenOnBase: evidence.StateReady,
				evidence.TestStateNotCompared:  evidence.StateUnverified,
			}[tt.wantState]
			if run.Result != evidence.ResultFailed || run.Verdict.State != wantVerdict {
				t.Fatalf("result = %s, verdict = %+v, want failed and %s", run.Result, run.Verdict, wantVerdict)
			}
			if unit.State != tt.wantState {
				t.Fatalf("state = %s, want %s", unit.State, tt.wantState)
			}
			var states []evidence.TestState
			for _, c := range unit.Cases {
				states = append(states, c.State)
				if c.Status != evidence.CaseStatusFailed {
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
