package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

// schema reads one of the JSON Schemas at the repository root.
func schema(t *testing.T, name string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "schema", name))
	if err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatalf("%s is not JSON: %v", name, err)
	}
	return s
}

// declared checks that the schema declares every key of an output object,
// so a field added to the output is added to the schema too.
func declared(t *testing.T, where string, schema map[string]any, output map[string]any) {
	t.Helper()
	props, _ := schema["properties"].(map[string]any)
	for key := range output {
		if _, ok := props[key]; !ok {
			t.Errorf("%s: the output has %q, which the schema does not declare", where, key)
		}
	}
}

func outputOf(t *testing.T, args []string, env Env) map[string]any {
	t.Helper()
	var stdout, stderr bytes.Buffer
	env.Stdout, env.Stderr = &stdout, &stderr
	Run(context.Background(), args, env)
	var out map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
	}
	return out
}

func TestRunSchemaDeclaresConflicts(t *testing.T) {
	s := schema(t, "run.schema.json")
	run := s["$defs"].(map[string]any)["run"].(map[string]any)
	data, err := json.Marshal(evidence.Info{Conflicts: []string{"a.txt"}, Base: &evidence.BaseRef{}, Source: &evidence.Source{}, Warnings: []string{"w"}, ID: "x", CheckoutID: "y", Result: evidence.Passed})
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if _, ok := out["conflicts"]; !ok {
		t.Fatal("a run with conflicts does not print them")
	}
	declared(t, "run", run, out)
}
