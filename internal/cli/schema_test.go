package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/wo658/redpact/schema"
)

// `redpact schema` runs in the CLI's own process from the embedded files,
// so it works without a runtime and from an agent's sandbox: the Env
// below has nothing to reach one with.
func TestSchema(t *testing.T) {
	settings, err := schema.Read("settings")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantOut    string
		wantStderr string
	}{
		{name: "lists the names", args: []string{"schema"}, wantCode: ExitPassed, wantOut: "{\n  \"schemas\": [\n    \"config\",\n    \"settings\",\n    \"stack\"\n  ]\n}\n"},
		{name: "prints one", args: []string{"schema", "settings"}, wantCode: ExitPassed, wantOut: string(settings)},
		{name: "an unknown name", args: []string{"schema", "test-output"}, wantCode: ExitInput, wantStderr: `no schema "test-output"`},
		{name: "two names", args: []string{"schema", "settings", "stack"}, wantCode: ExitInput, wantStderr: `unexpected argument "stack"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(context.Background(), tt.args, Env{Stdout: &stdout, Stderr: &stderr})
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}
			if stdout.String() != tt.wantOut {
				t.Fatalf("stdout =\n%s\nwant\n%s", stdout.String(), tt.wantOut)
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Fatalf("stderr = %q, want %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}

func TestUsageNamesSchema(t *testing.T) {
	if !strings.Contains(usage, "schema [settings|config|stack]") {
		t.Fatalf("usage does not name the schema command:\n%s", usage)
	}
}
