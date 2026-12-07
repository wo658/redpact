package cli

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/report"
)

func asObject(t *testing.T, v any) map[string]any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// A delivery is declared wherever an output carries it,
// with every state and reason the merge manager can store.
func TestOutputSchemasDeclareTheDelivery(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	code := evidence.SourceState{Commit: "c1", Tree: "t1"}
	stored := report.Report{
		Version: 1, Summary: &report.Summary{Text: "s", At: at, Source: code}, SubmittedAt: at, UpdatedAt: at,
		Delivery:       &evidence.Delivery{State: evidence.DeliveryConflict, Reason: evidence.ReasonConflict, How: evidence.HowMerge, Into: "main", Head: "c1", Version: 1, At: at, Conflicts: []string{"a.txt"}},
		ChangeRequests: []report.ChangeRequest{{ID: 1, Body: "merge main in", At: at, Open: true, By: report.ByRedpact}},
	}
	states := []any{"none", "queued", "merging", "resolving", "pushing", "merged", "pr_open", "conflict", "failed"}
	reasons := []any{"", "stale", "uncommitted", "conflict", "tests_failed", "target_moved", "target_dirty", "agent_failed", "agent_overreach", "base_not_merged", "remote_diverged", "push_failed", "gh_failed", "pr_closed", "canceled", "internal"}

	result := schema(t, "result-output.schema.json")
	out := outputOf(t, []string{"result"}, Env{Reporter: &fakeReporter{view: report.NewView("816fc349d3fa", stored, code, report.Facts{}), link: "LINK"}})
	declared(t, "result", result, out)
	request := result["properties"].(map[string]any)["changeRequests"].(map[string]any)["items"].(map[string]any)
	declared(t, "result change request", request, out["changeRequests"].([]any)[0].(map[string]any))

	status := schema(t, "status-output.schema.json")
	reader := &fakeReportReader{report: NewStatusReport(stored, code)}
	statusOut := outputOf(t, []string{"status"}, Env{Settings: &fakeSettings{loaded: runner.Loaded{Root: "/repo"}}, Reports: reader})
	statusReport := statusOut["report"].(map[string]any)
	declared(t, "status report", status["properties"].(map[string]any)["report"].(map[string]any), statusReport)

	for name, c := range map[string]struct {
		schema map[string]any
		got    any
	}{
		"result": {result, out["delivery"]},
		"status": {status, statusReport["delivery"]},
	} {
		def, _ := c.schema["$defs"].(map[string]any)["delivery"].(map[string]any)
		got, _ := c.got.(map[string]any)
		if def == nil || got == nil {
			t.Fatalf("%s: delivery schema %v, output %v", name, def != nil, c.got)
		}
		declared(t, name+" delivery", def, got)
		props := def["properties"].(map[string]any)
		if list := props["state"].(map[string]any)["enum"].([]any); !slices.Equal(list, states) {
			t.Errorf("%s: delivery states = %v, want %v", name, list, states)
		}
		if list := props["reason"].(map[string]any)["enum"].([]any); !slices.Equal(list, reasons) {
			t.Errorf("%s: delivery reasons = %v, want %v", name, list, reasons)
		}
		for _, key := range def["required"].([]any) {
			if _, present := got[key.(string)]; !present {
				t.Errorf("%s delivery: the schema requires %q, which the output lacks", name, key)
			}
		}
	}
}

func TestRunSchemaDeclaresPurpose(t *testing.T) {
	s := schema(t, "run.schema.json")
	run := s["$defs"].(map[string]any)["run"].(map[string]any)
	out := asObject(t, evidence.Info{ID: "x", CheckoutID: "y", Purpose: evidence.PurposeMerge})
	if out["purpose"] != "merge" {
		t.Fatalf("a merge run prints purpose %v", out["purpose"])
	}
	declared(t, "run", run, out)
	if _, ok := asObject(t, evidence.Info{ID: "x"})["purpose"]; ok {
		t.Fatal("an ordinary run prints a purpose")
	}
}
