package cli

import (
	"bytes"
	"context"
	"testing"

	"github.com/wo658/redpact/internal/setup"
)

var failedReport = setup.Report{
	Checks: []setup.Check{
		{Name: "git", Kind: setup.KindGit, Level: setup.LevelOK, Version: "2.43.0", Path: "/usr/bin/git"},
		{Name: "npm", Kind: setup.KindTool, Level: setup.LevelError, Detail: "not found on PATH", UsedBy: []string{"web"}, Install: "brew install node"},
		{Name: "docker", Kind: setup.KindDocker, Level: setup.LevelWarning, Detail: "no Docker host answered:\n  default (unix:///var/run/docker.sock): refused", Install: "Start a Docker engine."},
		{Name: "agent", Kind: setup.KindAgent, Level: setup.LevelOK, Detail: "claude"},
	},
	Hint: "Install what is marked error, then run `redpact doctor` again.",
}

func TestDoctor(t *testing.T) {
	okReport := setup.Report{OK: true, Checks: []setup.Check{{Name: "git", Kind: setup.KindGit, Level: setup.LevelOK, Version: "2.43.0", Path: "/usr/bin/git"}}}
	tests := []struct {
		name     string
		args     []string
		report   setup.Report
		wantCode int
		wantOut  string
		wantJSON string
	}{
		{
			name:     "table for people",
			report:   failedReport,
			wantCode: ExitEnv,
			wantOut: `ok       git     2.43.0 /usr/bin/git
error    npm     not found on PATH (used by web)
                 install: brew install node
warning  docker  no Docker host answered:
                   default (unix:///var/run/docker.sock): refused
                 install: Start a Docker engine.
ok       agent   claude

Install what is marked error, then run ` + "`redpact doctor`" + ` again.
`,
		},
		{
			name:     "json",
			args:     []string{"--json"},
			report:   okReport,
			wantCode: ExitPassed,
			wantJSON: `{"ok":true,"checks":[{"name":"git","kind":"git","level":"ok","version":"2.43.0","path":"/usr/bin/git"}]}`,
		},
		{
			name:     "json of a failed report",
			args:     []string{"--json"},
			report:   setup.Report{Checks: []setup.Check{{Name: "git", Kind: setup.KindGit, Level: setup.LevelError, Detail: "not found on PATH", Install: "brew install git"}}, Hint: "n"},
			wantCode: ExitEnv,
			wantJSON: `{"ok":false,"checks":[{"name":"git","kind":"git","level":"error","detail":"not found on PATH","install":"brew install git"}],"hint":"n"}`,
		},
		{
			// The whole answer agents read, every field of a check set.
			name:     "json of every field",
			args:     []string{"--json"},
			report:   failedReport,
			wantCode: ExitEnv,
			wantJSON: `{"ok":false,"checks":[
				{"name":"git","kind":"git","level":"ok","version":"2.43.0","path":"/usr/bin/git"},
				{"name":"npm","kind":"tool","level":"error","detail":"not found on PATH","usedBy":["web"],"install":"brew install node"},
				{"name":"docker","kind":"docker","level":"warning","detail":"no Docker host answered:\n  default (unix:///var/run/docker.sock): refused","install":"Start a Docker engine."},
				{"name":"agent","kind":"agent","level":"ok","detail":"claude"}
			],"hint":"Install what is marked error, then run ` + "`redpact doctor`" + ` again."}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := &fakeDoctor{report: tt.report}
			var stdout, stderr bytes.Buffer
			code := Run(context.Background(), append([]string{"doctor"}, tt.args...), Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Doctor: doc})
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}
			if doc.dir != "/repo" {
				t.Fatalf("checked %q, want /repo", doc.dir)
			}
			if tt.wantJSON != "" {
				assertJSON(t, stdout.Bytes(), tt.wantJSON)
				return
			}
			if stdout.String() != tt.wantOut {
				t.Fatalf("stdout =\n%s\nwant\n%s", stdout.String(), tt.wantOut)
			}
		})
	}
}

func TestDoctorRejectsArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"doctor", "--fix"}, Env{Stdout: &stdout, Stderr: &stderr, Doctor: &fakeDoctor{}})
	if code != ExitInput || stdout.Len() != 0 {
		t.Fatalf("exit code = %d, stdout %q; want %d and nothing", code, stdout.String(), ExitInput)
	}
}

type fakeDoctor struct {
	report setup.Report
	dir    string
}

func (f *fakeDoctor) Check(_ context.Context, dir string) setup.Report {
	f.dir = dir
	return f.report
}
