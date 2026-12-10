package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/config"
)

// context answers without a runtime, so an agent can check that the CLI
// and its skill agree before anything else.
func TestContext(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		env      Env
		wantCode int
		want     string
	}{
		{
			name:     "defaults when nothing is set",
			args:     []string{"context"},
			wantCode: ExitPassed,
			want:     `{"ok":true,"version":"1.2.3","contract":1,"report":{"format":"html"}}`,
		},
		{
			name: "the repository's report settings and the person's instructions",
			args: []string{"context"},
			env: Env{
				ReportStyle: func(context.Context, string) config.Report {
					return config.Report{Language: "ko", Style: ".redpact/style.md"}
				},
				Instructions: func(_ context.Context, dir string) string { return "Write tests first in " + dir + ".\n" },
			},
			wantCode: ExitPassed,
			want:     `{"ok":true,"version":"1.2.3","contract":1,"report":{"language":"ko","format":"html","style":".redpact/style.md"},"instructions":"Write tests first in /repo.\n"}`,
		},
		{
			name:     "rejects arguments",
			args:     []string{"context", "extra"},
			wantCode: ExitInput,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			env := tt.env
			env.Dir, env.Version, env.Stdout, env.Stderr = "/repo", "1.2.3", &stdout, &stderr
			code := Run(context.Background(), tt.args, env)
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}
			if tt.want != "" {
				assertJSON(t, stdout.Bytes(), tt.want)
			}
		})
	}
}

// Redpact no longer writes the skill, so no command offers to.
func TestUsageListsCommands(t *testing.T) {
	var stdout bytes.Buffer
	Run(context.Background(), []string{"help"}, Env{Stdout: &stdout})
	for _, cmd := range []string{"status", "test", "result", "context", "version", "project scan", "project check", "project apply", "project save"} {
		if !strings.Contains(stdout.String(), "  "+cmd) {
			t.Errorf("usage does not list %q:\n%s", cmd, stdout.String())
		}
	}
	if strings.Contains(stdout.String(), "skills install") {
		t.Errorf("usage still lists skills install:\n%s", stdout.String())
	}
}
