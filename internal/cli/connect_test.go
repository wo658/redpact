package cli

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/wo658/redpact/internal/setup"
)

func TestConnect(t *testing.T) {
	const (
		settings = "/repo/.redpact/settings.json"
		skill    = "/repo/.claude/settings.json"
	)
	missing := setup.ConnectorStatus{Path: skill, State: setup.ConnectorStateNotInstalled}
	present := setup.ConnectorStatus{Path: skill, State: setup.ConnectorStateInstalled}
	const install = "claude plugin install redpact --marketplace wo658/redpact --scope project"
	tests := []struct {
		name     string
		args     []string
		result   setup.Result
		err      error
		wantCode int
		want     string
	}{
		{
			name:     "repository without settings or skill",
			args:     []string{"connect"},
			result:   setup.Result{Root: "/repo", SettingsPath: settings, Skill: missing},
			wantCode: ExitPassed,
			want: `{"ok":true,"repo":"/repo",
				"settings":{"path":"` + settings + `","found":false},
				"skill":{"path":"` + skill + `","installed":false,"install":"` + install + `"}}`,
		},
		{
			name:     "repository with settings and skill",
			args:     []string{"connect"},
			result:   setup.Result{Root: "/repo", SettingsPath: settings, SettingsFound: true, Skill: present},
			wantCode: ExitPassed,
			want: `{"ok":true,"repo":"/repo",
				"settings":{"path":"` + settings + `","found":true},
				"skill":{"path":"` + skill + `","installed":true,"install":"` + install + `"}}`,
		},
		{
			name:     "outside git",
			args:     []string{"connect"},
			err:      &setup.ProjectError{Code: setup.ProjectNoWorktree, Err: errors.New("not a git repository")},
			wantCode: ExitInput,
			want:     `{"ok":false,"error":{"code":"no_worktree","message":"not a git repository"}}`,
		},
		{
			name:     "unexpected error",
			args:     []string{"connect"},
			err:      errors.New("disk full"),
			wantCode: ExitEnv,
			want:     `{"ok":false,"error":{"code":"internal","message":"disk full"}}`,
		},
		{name: "unknown flag", args: []string{"connect", "--dry-run"}, wantCode: ExitInput},
		{name: "unexpected argument", args: []string{"connect", "web"}, wantCode: ExitInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &fakeConnector{result: tt.result, err: tt.err}
			var stdout, stderr bytes.Buffer
			code := Run(context.Background(), tt.args, Env{Dir: "/repo/sub", Stdout: &stdout, Stderr: &stderr, Connector: c})
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}
			if tt.want == "" {
				if c.called || stdout.Len() != 0 {
					t.Fatalf("connector called = %v, stdout %q; want neither", c.called, stdout.String())
				}
				return
			}
			if c.req.Dir != "/repo/sub" {
				t.Fatalf("request = %+v", c.req)
			}
			assertJSON(t, stdout.Bytes(), tt.want)
		})
	}
}

type fakeConnector struct {
	result setup.Result
	err    error
	req    setup.Request
	called bool
}

func (f *fakeConnector) Connect(_ context.Context, req setup.Request) (setup.Result, error) {
	f.called = true
	f.req = req
	return f.result, f.err
}
