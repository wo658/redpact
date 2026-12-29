package evidence

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestRunJSON(t *testing.T) {
	code := 1
	dur := int64(20)
	run := Run{
		Info: Info{
			ID:         "20261201-153045-a1b2c3",
			CheckoutID: "816fc349d3fa",
			Worktree:   "/repo",
			Status:     StatusFinished,
			Result:     ResultFailed,
			Verdict:    Verdict{State: StateUnverified, Reasons: []Reason{ReasonNotCompared}},
			StartedAt:  time.Date(2026, 12, 1, 15, 30, 45, 0, time.UTC),
			FinishedAt: time.Date(2026, 12, 1, 15, 31, 0, 0, time.UTC),
			Source:     &Source{Start: &SourceState{Commit: "abc"}, End: &SourceState{Commit: "abc"}},
		},
		Tests: []Test{{
			Name: "unit", Mode: "in-process", Command: "go test", Status: StatusFinished, Result: "failed",
			ExitCode: &code, DurationMs: &dur,
		}},
	}
	got, err := json.Marshal(run)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":"20261201-153045-a1b2c3","checkoutId":"816fc349d3fa","worktree":"/repo","status":"finished","result":"failed",` +
		`"verdict":{"state":"unverified","reasons":["not_compared"]},"startedAt":"2026-12-01T15:30:45Z","finishedAt":"2026-12-01T15:31:00Z",` +
		`"source":{"start":{"commit":"abc","changes":""},"end":{"commit":"abc","changes":""}},` +
		`"tests":[{"name":"unit","mode":"in-process","command":"go test","status":"finished","result":"failed","exitCode":1,"durationMs":20}]}`
	if string(got) != want {
		t.Fatalf("json =\n%s\nwant\n%s", got, want)
	}

	var back Run
	if err := json.Unmarshal(got, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, run) {
		t.Fatalf("round trip = %+v, want %+v", back, run)
	}
}

// Compared case counts are written even when zero, so a client tells "no
// new failure" from "not compared".
func TestTestCaseCountsJSON(t *testing.T) {
	tests := []struct {
		name string
		test Test
		want string
	}{
		{name: "not compared", test: Test{Name: "unit"}, want: `{"name":"unit","mode":"","command":"","status":""}`},
		{name: "compared, none new", test: Test{Name: "unit", CasesCompared: true, BaseFailures: 2},
			want: `{"name":"unit","mode":"","command":"","status":"","newFailures":0,"baseFailures":2}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(tt.test)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Fatalf("json = %s, want %s", got, tt.want)
			}
			var back Test
			if err := json.Unmarshal(got, &back); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(back, tt.test) {
				t.Fatalf("round trip = %+v, want %+v", back, tt.test)
			}
		})
	}
}

// Clients read a list of reasons, never null, from every verdict the rules
// give: a decided one, and a stored one read back as current.
func TestVerdictReasonsAreNeverNull(t *testing.T) {
	tests := []struct {
		name string
		v    Verdict
		want string
	}{
		{"decided ready", Decide(Facts{}), `{"state":"ready","reasons":[]}`},
		{"decided blocked", Decide(Facts{NewFailures: 1}), `{"state":"blocked","reasons":["new_failures"]}`},
		{"stored without reasons, nothing moved", Current(Verdict{State: StateReady}, Moved{}), `{"state":"ready","reasons":[]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(tt.v)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Fatalf("verdict = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestSourceStateSame(t *testing.T) {
	tests := []struct {
		name string
		a, b SourceState
		want bool
	}{
		{name: "same tree after committing the tested changes", a: SourceState{Commit: "c1", Changes: "h", Tree: "t1"}, b: SourceState{Commit: "c2", Tree: "t1"}, want: true},
		{name: "different trees at the same commit", a: SourceState{Commit: "c1", Tree: "t1"}, b: SourceState{Commit: "c1", Changes: "h", Tree: "t2"}, want: false},
		{name: "no tree on one side falls back to commit and changes", a: SourceState{Commit: "c1", Changes: "h"}, b: SourceState{Commit: "c1", Changes: "h", Tree: "t1"}, want: true},
		{name: "no tree and another commit", a: SourceState{Commit: "c1"}, b: SourceState{Commit: "c2", Tree: "t1"}, want: false},
		{name: "no tree and other changes", a: SourceState{Commit: "c1", Changes: "h"}, b: SourceState{Commit: "c1", Changes: "i"}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.a.Same(tt.b); got != tt.want {
				t.Fatalf("Same = %v, want %v", got, tt.want)
			}
			if got := tt.b.Same(tt.a); got != tt.want {
				t.Fatalf("Same reversed = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTally(t *testing.T) {
	run := func(start, end, name, command, conditions, result string) Run {
		return Run{
			Info:  Info{Source: &Source{Start: &SourceState{Tree: start}, End: &SourceState{Tree: end}}},
			Tests: []Test{{Name: name, Command: command, Conditions: conditions, Result: result}},
		}
	}
	runs := []Run{
		run("t1", "t1", "unit", "go test", "e1", "passed"),
		run("t1", "t1", "unit", "go test", "e1", "failed"),
		run("t1", "t1", "unit", "go test", "e1", "failed"),
		run("t1", "t1", "unit", "go test", "e1", "runner_failed"),
		run("t1", "t1", "unit", "go test", "e2", "passed"),
		run("t1", "t1", "unit", "go test", "", "passed"),
		run("t1", "t1", "unit", "go test -race", "e1", "passed"),
		run("t1", "t1", "lint", "go test", "e1", "passed"),
		run("t2", "t2", "unit", "go test", "e1", "passed"),
		run("t1", "t2", "unit", "go test", "e1", "passed"),
		{Tests: []Test{{Name: "unit", Command: "go test", Conditions: "e1", Result: "passed"}}},
	}
	if passes, fails := Tally(runs, "t1", "unit", "go test", "e1"); passes != 1 || fails != 2 {
		t.Fatalf("Tally = %d passes, %d fails; want 1 and 2", passes, fails)
	}
	if passes, fails := Tally(runs, "", "unit", "go test", "e1"); passes != 0 || fails != 0 {
		t.Fatalf("Tally without a tree = %d, %d; want nothing", passes, fails)
	}
}
