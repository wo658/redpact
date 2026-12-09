package evidence

import (
	"reflect"
	"testing"
)

func TestTreeVerdicts(t *testing.T) {
	on := func(start, end string) *Source {
		return &Source{Start: &SourceState{Tree: start}, End: &SourceState{Tree: end}}
	}
	run := func(status Status, state State, source *Source) Run {
		return Run{Info: Info{Status: status, Verdict: Verdict{State: state}, Source: source}}
	}
	tests := []struct {
		name string
		runs []Run
		want map[string]State
	}{
		{name: "no runs", want: map[string]State{}},
		{
			name: "the newest run on a tree wins",
			runs: []Run{run(StatusFinished, StateBlocked, on("t1", "t1")), run(StatusFinished, StateReady, on("t1", "t1")), run(StatusFinished, StateReady, on("t2", "t2"))},
			want: map[string]State{"t1": StateBlocked, "t2": StateReady},
		},
		{
			name: "a run whose code changed under it does not count",
			runs: []Run{run(StatusFinished, StateUnverified, on("t1", "t2")), run(StatusFinished, StateReady, on("t2", "t2"))},
			want: map[string]State{"t2": StateReady},
		},
		{
			name: "unfinished runs do not count",
			runs: []Run{run(StatusCanceled, StateUnverified, on("t1", "t1")), run(StatusRunning, StateUnverified, on("t1", "t1")), run(StatusQueued, StateUnverified, nil)},
			want: map[string]State{},
		},
		{
			name: "records without a tree or a source do not count",
			runs: []Run{
				run(StatusFinished, StateReady, on("", "")),
				run(StatusFinished, StateReady, nil),
				run(StatusFinished, StateReady, &Source{Start: &SourceState{Tree: "t1"}}),
			},
			want: map[string]State{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := TreeVerdicts(tt.runs); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("TreeVerdicts = %v, want %v", got, tt.want)
			}
		})
	}
}
