package cli

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/wo658/redpact/internal/app/connector"
)

func TestSkillsInstall(t *testing.T) {
	const path = "/home/me/.claude/skills/redpact/SKILL.md"
	tests := []struct {
		name     string
		args     []string
		result   connector.Result
		err      error
		wantReq  *connector.Request
		wantCode int
		want     string
	}{
		{
			name:     "defaults to claude for the user",
			args:     []string{"skills", "install"},
			result:   connector.Result{Path: path, Action: connector.Created},
			wantReq:  &connector.Request{Target: connector.Claude, Scope: connector.User},
			wantCode: ExitPassed,
			want: `{"ok":true,"target":"claude","scope":"user","path":"` + path + `","action":"created",
				"next":"Start a new agent session so it loads the skill."}`,
		},
		{
			name:     "takes target and scope",
			args:     []string{"skills", "install", "--target=claude", "--scope", "repo"},
			result:   connector.Result{Path: "/repo/.claude/skills/redpact/SKILL.md", Action: connector.Unchanged},
			wantReq:  &connector.Request{Target: connector.Claude, Scope: connector.Repo},
			wantCode: ExitPassed,
			want: `{"ok":true,"target":"claude","scope":"repo","path":"/repo/.claude/skills/redpact/SKILL.md","action":"unchanged",
				"next":"Start a new agent session so it loads the skill."}`,
		},
		{
			name:     "installs for codex",
			args:     []string{"skills", "install", "--target", "codex"},
			result:   connector.Result{Path: "/home/me/.agents/skills/redpact/SKILL.md", Action: connector.Created},
			wantReq:  &connector.Request{Target: connector.Codex, Scope: connector.User},
			wantCode: ExitPassed,
			want:     `{"ok":true,"target":"codex","scope":"user","path":"/home/me/.agents/skills/redpact/SKILL.md","action":"created","next":"Start a new agent session so it loads the skill."}`,
		},
		{
			name:     "someone else's file is in the way",
			args:     []string{"skills", "install"},
			err:      &connector.Error{Code: connector.Conflict, Err: errors.New("exists")},
			wantReq:  &connector.Request{Target: connector.Claude, Scope: connector.User},
			wantCode: ExitInput,
			want: `{"ok":false,"error":{"code":"skill_conflict","message":"exists"},
				"next":"Move or delete the existing skill file, then run ` + "`redpact skills install`" + ` again."}`,
		},
		{
			name:     "unexpected error",
			args:     []string{"skills", "install"},
			err:      errors.New("disk full"),
			wantReq:  &connector.Request{Target: connector.Claude, Scope: connector.User},
			wantCode: ExitEnv,
			want:     `{"ok":false,"error":{"code":"internal","message":"disk full"}}`,
		},
		{name: "unknown target", args: []string{"skills", "install", "--target", "vim"}, wantCode: ExitInput},
		{name: "unknown scope", args: []string{"skills", "install", "--scope", "team"}, wantCode: ExitInput},
		{name: "unknown flag", args: []string{"skills", "install", "--force"}, wantCode: ExitInput},
		{name: "missing subcommand", args: []string{"skills"}, wantCode: ExitInput},
		{name: "unknown subcommand", args: []string{"skills", "remove"}, wantCode: ExitInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			installer := &fakeInstaller{result: tt.result, err: tt.err}
			skills := fstest.MapFS{"connector/SKILL.md": {Data: []byte("connector")}}
			var stdout, stderr bytes.Buffer
			code := Run(context.Background(), tt.args, Env{Dir: "/repo/sub", Home: "/home/me", Stdout: &stdout, Stderr: &stderr, Skills: skills, Installer: installer})
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}
			if tt.wantReq == nil {
				if installer.called || stdout.Len() != 0 {
					t.Fatalf("installer called = %v, stdout %q; want neither", installer.called, stdout.String())
				}
				return
			}
			want := *tt.wantReq
			want.Dir, want.Home, want.Content = "/repo/sub", "/home/me", []byte("connector")
			if installer.req.Target != want.Target || installer.req.Scope != want.Scope ||
				installer.req.Dir != want.Dir || installer.req.Home != want.Home || string(installer.req.Content) != string(want.Content) {
				t.Fatalf("request = %+v, want %+v", installer.req, want)
			}
			assertJSON(t, stdout.Bytes(), tt.want)
		})
	}
}

type fakeInstaller struct {
	result connector.Result
	err    error
	req    connector.Request
	called bool
}

func (f *fakeInstaller) Install(_ context.Context, req connector.Request) (connector.Result, error) {
	f.called = true
	f.req = req
	return f.result, f.err
}
