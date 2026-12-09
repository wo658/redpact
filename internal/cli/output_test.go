package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
)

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
