package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/runner"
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

func TestResultOutputFollowsItsSchema(t *testing.T) {
	s := schema(t, "result-output.schema.json")
	code := evidence.SourceState{Commit: "c1", Tree: "t1"}
	stored, err := report.Submit(report.Report{}, "s", report.Markdown, code, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	view := report.NewView("816fc349d3fa", stored, code, report.Facts{Commits: []report.Commit{{SHA: "c1"}}})
	ok := outputOf(t, []string{"result"}, Env{Reporter: &fakeReporter{view: view, link: "http://127.0.0.1:1/#/reports/816fc349d3fa"}})
	declared(t, "result", s, ok)

	// Everything a successful output must have, it has.
	then, _ := s["then"].(map[string]any)
	required, _ := then["required"].([]any)
	if len(required) == 0 {
		t.Fatal("the schema requires nothing of a successful output")
	}
	for _, key := range required {
		if _, present := ok[key.(string)]; !present {
			t.Errorf("result: the schema requires %q, which the output lacks", key)
		}
	}
	facts, _ := ok["facts"].(map[string]any)
	defs, _ := s["$defs"].(map[string]any)
	factsSchema, _ := defs["facts"].(map[string]any)
	declared(t, "result facts", factsSchema, facts)
	for _, key := range factsSchema["required"].([]any) {
		if _, present := facts[key.(string)]; !present {
			t.Errorf("result facts: the schema requires %q, which the output lacks", key)
		}
	}

	// Every error code the command prints is one the schema lists.
	props := s["properties"].(map[string]any)
	codes := props["error"].(map[string]any)["properties"].(map[string]any)["code"].(map[string]any)["enum"].([]any)
	for _, code := range append(slices.Clone(resultCodes), "interrupted") {
		if !slices.Contains(codes, any(code)) {
			t.Errorf("result: error code %q is not in the schema", code)
		}
	}
	if len(codes) != len(resultCodes)+1 {
		t.Errorf("the schema lists %d error codes, the command knows %d", len(codes), len(resultCodes)+1)
	}
	failed := outputOf(t, []string{"result"}, Env{Reporter: &fakeReporter{err: codedError{code: "not_tested", message: "no run"}}})
	declared(t, "result error", s, failed)
}

func TestStatusOutputFollowsItsSchema(t *testing.T) {
	s := schema(t, "status-output.schema.json")
	runtime := &fakeStatus{answer: api.StatusAnswer{OK: true, Report: &api.StatusReport{State: report.Draft, Version: 1, ChangeRequests: []string{"x"}}}}
	out := outputOf(t, []string{"status"}, Env{Settings: &fakeSettings{loaded: runner.Loaded{Root: "/repo"}}, Status: runtime})
	declared(t, "status", s, out)
	stored, _ := out["report"].(map[string]any)
	if stored == nil {
		t.Fatalf("status output has no report: %v", out)
	}
	declared(t, "status report", s["properties"].(map[string]any)["report"].(map[string]any), stored)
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
