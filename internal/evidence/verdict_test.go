package evidence

import (
	"reflect"
	"testing"
)

func TestDecide(t *testing.T) {
	tests := []struct {
		name  string
		facts Facts
		want  Verdict
	}{
		{name: "all passed", facts: Facts{}, want: Verdict{State: Ready, Reasons: []Reason{}}},
		{name: "failures without base comparison", facts: Facts{Uncompared: 2}, want: Verdict{State: Unverified, Reasons: []Reason{NotCompared}}},
		{name: "a command did not finish", facts: Facts{NotRun: true}, want: Verdict{State: Unverified, Reasons: []Reason{NotRun}}},
		{name: "not run and not compared", facts: Facts{NotRun: true, Uncompared: 1}, want: Verdict{State: Unverified, Reasons: []Reason{NotRun, NotCompared}}},
		{name: "source changed while running", facts: Facts{SourceChanged: true}, want: Verdict{State: Unverified, Reasons: []Reason{SourceChanged}}},
		{name: "source changed comes first", facts: Facts{SourceChanged: true, NotRun: true, Uncompared: 1}, want: Verdict{State: Unverified, Reasons: []Reason{SourceChanged, NotRun, NotCompared}}},
		{name: "source changed makes a new failure unproven", facts: Facts{SourceChanged: true, NewFailures: 1}, want: Verdict{State: Unverified, Reasons: []Reason{SourceChanged, NotCompared}}},
		{name: "a new failure blocks", facts: Facts{NewFailures: 1}, want: Verdict{State: Blocked, Reasons: []Reason{NewFailures}}},
		{name: "a new failure blocks whatever else is unknown", facts: Facts{NewFailures: 1, NotRun: true, Uncompared: 1, FlakyFailures: 1}, want: Verdict{State: Blocked, Reasons: []Reason{NewFailures}}},
		{name: "a conflict blocks", facts: Facts{Conflict: true}, want: Verdict{State: Blocked, Reasons: []Reason{Conflict}}},
		{name: "new failures and a conflict", facts: Facts{NewFailures: 2, Conflict: true}, want: Verdict{State: Blocked, Reasons: []Reason{NewFailures, Conflict}}},
		{name: "a flaky failure proves nothing", facts: Facts{FlakyFailures: 1}, want: Verdict{State: Unverified, Reasons: []Reason{Flaky}}},
		{name: "a run that left tests out is never ready", facts: Facts{Partial: true}, want: Verdict{State: Unverified, Reasons: []Reason{Partial}}},
		{name: "partial comes last", facts: Facts{Partial: true, Uncompared: 1, FlakyFailures: 1}, want: Verdict{State: Unverified, Reasons: []Reason{NotCompared, Flaky, Partial}}},
		{name: "partial after source changed", facts: Facts{Partial: true, SourceChanged: true}, want: Verdict{State: Unverified, Reasons: []Reason{SourceChanged, Partial}}},
		{name: "a new failure blocks a partial run", facts: Facts{Partial: true, NewFailures: 1}, want: Verdict{State: Blocked, Reasons: []Reason{NewFailures}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Decide(tt.facts); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Decide = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestCurrent(t *testing.T) {
	ready := Verdict{State: Ready, Reasons: []Reason{}}
	blocked := Verdict{State: Blocked, Reasons: []Reason{NewFailures}}
	tests := []struct {
		name  string
		v     Verdict
		moved Moved
		want  Verdict
	}{
		{name: "nothing moved", v: ready, want: ready},
		{name: "nothing moved keeps the reasons", v: blocked, want: blocked},
		{name: "the code changed after the run", v: ready, moved: Moved{Source: true}, want: Verdict{State: Stale, Reasons: []Reason{SourceChanged}}},
		{name: "the base branch moved", v: ready, moved: Moved{Base: true}, want: Verdict{State: Stale, Reasons: []Reason{BaseMoved}}},
		{name: "both moved", v: blocked, moved: Moved{Source: true, Base: true}, want: Verdict{State: Stale, Reasons: []Reason{SourceChanged, BaseMoved}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Current(tt.v, tt.moved); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Current = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestClassify(t *testing.T) {
	tests := []struct {
		name          string
		here, base    Result
		passes, fails int
		want          TestState
	}{
		{name: "passed", here: Passed, passes: 1, want: Healthy},
		{name: "passed again", here: Passed, passes: 3, want: Healthy},
		{name: "fails here, passes on base", here: Failed, base: Passed, fails: 1, want: NewFailure},
		{name: "fails on both", here: Failed, base: Failed, fails: 1, want: BrokenOnBase},
		{name: "fails here, base unknown", here: Failed, fails: 2, want: Uncompared},
		{name: "failed after passing on the same code", here: Failed, base: Passed, passes: 1, fails: 1, want: FlakyTest},
		{name: "passed after failing on the same code", here: Passed, passes: 1, fails: 1, want: FlakyTest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Classify(tt.here, tt.base, tt.passes, tt.fails); got != tt.want {
				t.Fatalf("Classify = %s, want %s", got, tt.want)
			}
		})
	}
}
