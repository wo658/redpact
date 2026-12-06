package cli

import (
	"bytes"
	"context"
	"testing"

	"github.com/wo658/redpact/internal/domain/prereq"
)

var failedReport = prereq.Report{
	Checks: []prereq.Check{
		{Name: "git", Kind: prereq.KindGit, Level: prereq.OK, Version: "2.43.0", Path: "/usr/bin/git"},
		{Name: "npm", Kind: prereq.KindTool, Level: prereq.Error, Detail: "not found on PATH", UsedBy: []string{"web"}, Install: "brew install node"},
		{Name: "docker", Kind: prereq.KindDocker, Level: prereq.Warning, Detail: "no Docker host answered:\n  default (unix:///var/run/docker.sock): refused", Install: "Start a Docker engine."},
		{Name: "agent", Kind: prereq.KindAgent, Level: prereq.OK, Detail: "claude"},
	},
	Next: "Install what is marked error, then run `redpact doctor` again.",
}

func TestDoctor(t *testing.T) {
	okReport := prereq.Report{OK: true, Checks: []prereq.Check{{Name: "git", Kind: prereq.KindGit, Level: prereq.OK, Version: "2.43.0", Path: "/usr/bin/git"}}}
	tests := []struct {
		name     string
		args     []string
		report   prereq.Report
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
			report:   prereq.Report{Checks: []prereq.Check{{Name: "git", Kind: prereq.KindGit, Level: prereq.Error, Detail: "not found on PATH", Install: "brew install git"}}, Next: "n"},
			wantCode: ExitEnv,
			wantJSON: `{"ok":false,"checks":[{"name":"git","kind":"git","level":"error","detail":"not found on PATH","install":"brew install git"}],"next":"n"}`,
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
	report prereq.Report
	dir    string
}

func (f *fakeDoctor) Check(_ context.Context, dir string) prereq.Report {
	f.dir = dir
	return f.report
}
