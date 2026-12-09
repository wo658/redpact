package evidence

import (
	"reflect"
	"testing"
	"time"
)

func TestUnfinished(t *testing.T) {
	tests := []struct {
		status Status
		want   bool
	}{
		{StatusQueued, true},
		{StatusRunning, true},
		{StatusFinished, false},
		{StatusCanceled, false},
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
	notRun := Verdict{State: StateUnverified, Reasons: []Reason{ReasonNotRun}}
	test := func(s Status) Test {
		return Test{Name: "unit", Status: s}
	}
	abandonedTest := Test{Name: "unit", Status: StatusCanceled, Detail: AbandonedDetail}

	tests := []struct {
		name string
		run  Run
		want Run
	}{
		{
			name: "queued run",
			run:  Run{Info: Info{ID: "q", Status: StatusQueued, Verdict: notRun, Warnings: []string{"w"}}, Tests: []Test{test(StatusQueued)}},
			want: Run{Info: Info{ID: "q", Status: StatusCanceled, Verdict: notRun, FinishedAt: at, Warnings: []string{"w", AbandonedWarning}}, Tests: []Test{abandonedTest}},
		},
		{
			name: "running run keeps its start",
			run:  Run{Info: Info{ID: "r", Status: StatusRunning, StartedAt: started, Verdict: Verdict{State: StateReady, Reasons: []Reason{}}}, Tests: []Test{test(StatusRunning)}},
			want: Run{Info: Info{ID: "r", Status: StatusCanceled, StartedAt: started, FinishedAt: at, Verdict: notRun, Warnings: []string{AbandonedWarning}}, Tests: []Test{abandonedTest}},
		},
		{
			name: "finished run is unchanged",
			run:  Run{Info: Info{ID: "f", Status: StatusFinished, Result: ResultPassed, FinishedAt: started}, Tests: []Test{test(StatusFinished)}},
			want: Run{Info: Info{ID: "f", Status: StatusFinished, Result: ResultPassed, FinishedAt: started}, Tests: []Test{test(StatusFinished)}},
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
