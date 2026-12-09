package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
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
