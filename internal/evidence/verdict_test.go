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
		{name: "all passed", facts: Facts{}, want: Verdict{State: StateReady, Reasons: []Reason{}}},
		{name: "failures without base comparison", facts: Facts{Uncompared: 2}, want: Verdict{State: StateUnverified, Reasons: []Reason{ReasonNotCompared}}},
		{name: "a command did not finish", facts: Facts{NotRun: true}, want: Verdict{State: StateUnverified, Reasons: []Reason{ReasonNotRun}}},
		{name: "not run and not compared", facts: Facts{NotRun: true, Uncompared: 1}, want: Verdict{State: StateUnverified, Reasons: []Reason{ReasonNotRun, ReasonNotCompared}}},
		{name: "source changed while running", facts: Facts{SourceChanged: true}, want: Verdict{State: StateUnverified, Reasons: []Reason{ReasonSourceChanged}}},
		{name: "source changed comes first", facts: Facts{SourceChanged: true, NotRun: true, Uncompared: 1}, want: Verdict{State: StateUnverified, Reasons: []Reason{ReasonSourceChanged, ReasonNotRun, ReasonNotCompared}}},
		{name: "source changed makes a new failure unproven", facts: Facts{SourceChanged: true, NewFailures: 1}, want: Verdict{State: StateUnverified, Reasons: []Reason{ReasonSourceChanged, ReasonNotCompared}}},
		{name: "a new failure blocks", facts: Facts{NewFailures: 1}, want: Verdict{State: StateBlocked, Reasons: []Reason{ReasonNewFailures}}},
		{name: "a new failure blocks whatever else is unknown", facts: Facts{NewFailures: 1, NotRun: true, Uncompared: 1, FlakyFailures: 1}, want: Verdict{State: StateBlocked, Reasons: []Reason{ReasonNewFailures}}},
		{name: "a conflict blocks", facts: Facts{Conflict: true}, want: Verdict{State: StateBlocked, Reasons: []Reason{ReasonConflict}}},
		{name: "new failures and a conflict", facts: Facts{NewFailures: 2, Conflict: true}, want: Verdict{State: StateBlocked, Reasons: []Reason{ReasonNewFailures, ReasonConflict}}},
		{name: "a flaky failure proves nothing", facts: Facts{FlakyFailures: 1}, want: Verdict{State: StateUnverified, Reasons: []Reason{ReasonFlaky}}},
		{name: "a run that left tests out is never ready", facts: Facts{Partial: true}, want: Verdict{State: StateUnverified, Reasons: []Reason{ReasonPartial}}},
		{name: "partial comes last", facts: Facts{Partial: true, Uncompared: 1, FlakyFailures: 1}, want: Verdict{State: StateUnverified, Reasons: []Reason{ReasonNotCompared, ReasonFlaky, ReasonPartial}}},
		{name: "settings changed before the run", facts: Facts{SettingsChanged: true}, want: Verdict{State: StateUnverified, Reasons: []Reason{ReasonSettingsChanged}}},
		{name: "a new failure still blocks after the settings changed", facts: Facts{SettingsChanged: true, NewFailures: 1}, want: Verdict{State: StateBlocked, Reasons: []Reason{ReasonNewFailures, ReasonSettingsChanged}}},
		{name: "source and settings changed", facts: Facts{SourceChanged: true, SettingsChanged: true}, want: Verdict{State: StateUnverified, Reasons: []Reason{ReasonSourceChanged, ReasonSettingsChanged}}},
		{name: "partial after source changed", facts: Facts{Partial: true, SourceChanged: true}, want: Verdict{State: StateUnverified, Reasons: []Reason{ReasonSourceChanged, ReasonPartial}}},
		{name: "a new failure blocks a partial run", facts: Facts{Partial: true, NewFailures: 1}, want: Verdict{State: StateBlocked, Reasons: []Reason{ReasonNewFailures}}},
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
	ready := Verdict{State: StateReady, Reasons: []Reason{}}
	blocked := Verdict{State: StateBlocked, Reasons: []Reason{ReasonNewFailures}}
	tests := []struct {
		name  string
		v     Verdict
		moved Moved
		want  Verdict
	}{
		{name: "nothing moved", v: ready, want: ready},
		{name: "nothing moved keeps the reasons", v: blocked, want: blocked},
		{name: "the code changed after the run", v: ready, moved: Moved{Source: true}, want: Verdict{State: StateStale, Reasons: []Reason{ReasonSourceChanged}}},
		{name: "the base branch moved", v: ready, moved: Moved{Base: true}, want: Verdict{State: StateStale, Reasons: []Reason{ReasonBaseMoved}}},
		{name: "the settings changed", v: ready, moved: Moved{Settings: true}, want: Verdict{State: StateStale, Reasons: []Reason{ReasonSettingsChanged}}},
		{name: "everything moved", v: ready, moved: Moved{Source: true, Settings: true, Base: true}, want: Verdict{State: StateStale, Reasons: []Reason{ReasonSourceChanged, ReasonSettingsChanged, ReasonBaseMoved}}},
		{name: "both moved", v: blocked, moved: Moved{Source: true, Base: true}, want: Verdict{State: StateStale, Reasons: []Reason{ReasonSourceChanged, ReasonBaseMoved}}},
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
		{name: "passed", here: ResultPassed, passes: 1, want: TestStateHealthy},
		{name: "passed again", here: ResultPassed, passes: 3, want: TestStateHealthy},
		{name: "fails here, passes on base", here: ResultFailed, base: ResultPassed, fails: 1, want: TestStateNewFailure},
		{name: "fails on both without case evidence", here: ResultFailed, base: ResultFailed, fails: 1, want: TestStateNotCompared},
		{name: "fails here, base unknown", here: ResultFailed, fails: 2, want: TestStateNotCompared},
		{name: "failed after passing on the same code", here: ResultFailed, base: ResultPassed, passes: 1, fails: 1, want: TestStateFlaky},
		{name: "passed after failing on the same code", here: ResultPassed, passes: 1, fails: 1, want: TestStateFlaky},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			test := Test{Result: string(tt.here)}
			if tt.base != "" {
				test.Base = &BaseTest{Result: string(tt.base)}
			}
			if got := test.Classify(false, tt.passes, tt.fails); got != tt.want {
				t.Fatalf("Classify = %s, want %s", got, tt.want)
			}
		})
	}
}
