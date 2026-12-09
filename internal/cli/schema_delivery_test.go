package cli

import (
	"encoding/json"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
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
