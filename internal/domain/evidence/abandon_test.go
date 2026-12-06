package evidence

import (
	"reflect"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/domain/verdict"
)

func TestUnfinished(t *testing.T) {
	tests := []struct {
		status Status
		want   bool
	}{
		{Queued, true},
		{Running, true},
		{Finished, false},
		{Canceled, false},
	}
	for _, tt := range tests {
		if got := (Info{Status: tt.status}).Unfinished(); got != tt.want {
			t.Errorf("Unfinished(%s) = %v, want %v", tt.status, got, tt.want)
		}
	}
}

func TestAbandon(t *testing.T) {
	started := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	at := started.Add(time.Hour)
	notRun := Verdict{State: verdict.Unverified, Reasons: []verdict.Reason{verdict.NotRun}}
	test := func(s Status) Test {
		return Test{Name: "unit", Status: s}
	}
	abandonedTest := Test{Name: "unit", Status: Canceled, Detail: AbandonedDetail}

	tests := []struct {
		name string
		run  Run
		want Run
	}{
		{
			name: "queued run",
			run:  Run{Info: Info{ID: "q", Status: Queued, Verdict: notRun, Warnings: []string{"w"}}, Tests: []Test{test(Queued)}},
			want: Run{Info: Info{ID: "q", Status: Canceled, Verdict: notRun, FinishedAt: at, Warnings: []string{"w", AbandonedWarning}}, Tests: []Test{abandonedTest}},
		},
		{
			name: "running run keeps its start",
			run:  Run{Info: Info{ID: "r", Status: Running, StartedAt: started, Verdict: Verdict{State: verdict.Ready, Reasons: []verdict.Reason{}}}, Tests: []Test{test(Running)}},
			want: Run{Info: Info{ID: "r", Status: Canceled, StartedAt: started, FinishedAt: at, Verdict: notRun, Warnings: []string{AbandonedWarning}}, Tests: []Test{abandonedTest}},
		},
		{
			name: "finished run is unchanged",
			run:  Run{Info: Info{ID: "f", Status: Finished, Result: Passed, FinishedAt: started}, Tests: []Test{test(Finished)}},
			want: Run{Info: Info{ID: "f", Status: Finished, Result: Passed, FinishedAt: started}, Tests: []Test{test(Finished)}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Abandon(tt.run, at); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Abandon =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}
