package evidence

import (
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/domain/verdict"
)

func TestTreeVerdicts(t *testing.T) {
	on := func(start, end string) *Source {
		return &Source{Start: &SourceState{Tree: start}, End: &SourceState{Tree: end}}
	}
	run := func(status Status, state verdict.State, source *Source) Run {
		return Run{Info: Info{Status: status, Verdict: Verdict{State: state}, Source: source}}
	}
	tests := []struct {
		name string
		runs []Run
		want map[string]verdict.State
	}{
		{name: "no runs", want: map[string]verdict.State{}},
		{
			name: "the newest run on a tree wins",
			runs: []Run{run(Finished, verdict.Blocked, on("t1", "t1")), run(Finished, verdict.Ready, on("t1", "t1")), run(Finished, verdict.Ready, on("t2", "t2"))},
			want: map[string]verdict.State{"t1": verdict.Blocked, "t2": verdict.Ready},
		},
		{
			name: "a run whose code changed under it does not count",
			runs: []Run{run(Finished, verdict.Unverified, on("t1", "t2")), run(Finished, verdict.Ready, on("t2", "t2"))},
			want: map[string]verdict.State{"t2": verdict.Ready},
		},
		{
			name: "unfinished runs do not count",
			runs: []Run{run(Canceled, verdict.Unverified, on("t1", "t1")), run(Running, verdict.Unverified, on("t1", "t1")), run(Queued, verdict.Unverified, nil)},
			want: map[string]verdict.State{},
		},
		{
			name: "records without a tree or a source do not count",
			runs: []Run{
				run(Finished, verdict.Ready, on("", "")),
				run(Finished, verdict.Ready, nil),
				run(Finished, verdict.Ready, &Source{Start: &SourceState{Tree: "t1"}}),
			},
			want: map[string]verdict.State{},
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
