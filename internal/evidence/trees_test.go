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
			runs: []Run{run(Finished, Blocked, on("t1", "t1")), run(Finished, Ready, on("t1", "t1")), run(Finished, Ready, on("t2", "t2"))},
			want: map[string]State{"t1": Blocked, "t2": Ready},
		},
		{
			name: "a run whose code changed under it does not count",
			runs: []Run{run(Finished, Unverified, on("t1", "t2")), run(Finished, Ready, on("t2", "t2"))},
			want: map[string]State{"t2": Ready},
		},
		{
			name: "unfinished runs do not count",
			runs: []Run{run(Canceled, Unverified, on("t1", "t1")), run(Running, Unverified, on("t1", "t1")), run(Queued, Unverified, nil)},
			want: map[string]State{},
		},
		{
			name: "records without a tree or a source do not count",
			runs: []Run{
				run(Finished, Ready, on("", "")),
				run(Finished, Ready, nil),
				run(Finished, Ready, &Source{Start: &SourceState{Tree: "t1"}}),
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
