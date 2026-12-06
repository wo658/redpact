package cli

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/wo658/redpact/internal/app/connector"
	"github.com/wo658/redpact/internal/app/project"
)

func TestConnect(t *testing.T) {
	const (
		settings = "/repo/.redpact/settings.json"
		skill    = "/repo/.claude/skills/redpact/SKILL.md"
	)
	installed := connector.Result{Path: skill, Action: connector.Created}
	tests := []struct {
		name     string
		args     []string
		result   project.Result
		err      error
		wantCode int
		want     string
	}{
		{
			name:     "repository without settings",
			args:     []string{"connect"},
			result:   project.Result{Root: "/repo", SettingsPath: settings, Skill: installed},
			wantCode: ExitPassed,
			want: `{"ok":true,"repo":"/repo",
				"settings":{"path":"` + settings + `","found":false},
				"skill":{"path":"` + skill + `","action":"created"},
				"next":"Start a new coding agent session in this repository and ask it to set Redpact up. It proposes settings, Redpact runs them once to check them, and the agent asks you before writing them. Commit .claude/skills/redpact/ so every clone gets the skill."}`,
		},
		{
			name:     "repository with settings",
			args:     []string{"connect"},
			result:   project.Result{Root: "/repo", SettingsPath: settings, SettingsFound: true, Skill: installed},
			wantCode: ExitPassed,
			want: `{"ok":true,"repo":"/repo",
				"settings":{"path":"` + settings + `","found":true},
				"skill":{"path":"` + skill + `","action":"created"},
				"next":"The repository already has settings. Run ` + "`redpact status`" + ` to check them, commit .claude/skills/redpact/ and start a new agent session so it loads the skill."}`,
		},
		{
			name:     "outside git",
			args:     []string{"connect"},
			err:      &project.Error{Code: project.NoWorktree, Err: errors.New("not a git repository")},
			wantCode: ExitInput,
			want: `{"ok":false,"error":{"code":"no_worktree","message":"not a git repository"},
				"next":"Run ` + "`redpact connect`" + ` inside the git repository you want to connect."}`,
		},
		{
			name:     "someone else's skill is in the way",
			args:     []string{"connect"},
			err:      &connector.Error{Code: connector.Conflict, Err: errors.New("exists")},
			wantCode: ExitInput,
			want: `{"ok":false,"error":{"code":"skill_conflict","message":"exists"},
				"next":"Move or delete the existing skill file, then run ` + "`redpact connect`" + ` again."}`,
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
			skills := fstest.MapFS{"connector/SKILL.md": {Data: []byte("connector")}}
			var stdout, stderr bytes.Buffer
			code := Run(context.Background(), tt.args, Env{Dir: "/repo/sub", Stdout: &stdout, Stderr: &stderr, Skills: skills, Connector: c})
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}
			if tt.want == "" {
				if c.called || stdout.Len() != 0 {
					t.Fatalf("connector called = %v, stdout %q; want neither", c.called, stdout.String())
				}
				return
			}
			if c.req.Dir != "/repo/sub" || string(c.req.SkillContent) != "connector" {
				t.Fatalf("request = %+v", c.req)
			}
			assertJSON(t, stdout.Bytes(), tt.want)
		})
	}
}

type fakeConnector struct {
	result project.Result
	err    error
	req    project.Request
	called bool
}

func (f *fakeConnector) Connect(_ context.Context, req project.Request) (project.Result, error) {
	f.called = true
	f.req = req
	return f.result, f.err
}
