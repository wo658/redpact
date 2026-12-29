package cli

import (
	"bytes"
	"context"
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
			want:     `{"ok":true,"version":"1.2.3","contract":3,"report":{"format":"html"}}`,
		},
		{
			name: "the repository's report settings",
			args: []string{"context"},
			env: Env{
				ReportStyle: func(context.Context, string) config.Report {
					return config.Report{Language: "ko", Style: ".redpact/style.md"}
				},
			},
			wantCode: ExitPassed,
			want:     `{"ok":true,"version":"1.2.3","contract":3,"report":{"language":"ko","format":"html","style":".redpact/style.md"}}`,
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
