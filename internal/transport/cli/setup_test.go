package cli

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/app/setup"
	"github.com/wo658/redpact/internal/domain/toolchain"
)

type fakeSetup struct {
	scan    setup.ScanResult
	check   setup.CheckResult
	apply   setup.ApplyResult
	err     error
	checkRq setup.CheckRequest
	applyRq setup.ApplyRequest
	called  string
}

func (f *fakeSetup) Scan(_ context.Context, dir string) (setup.ScanResult, error) {
	f.called = "scan " + dir
	return f.scan, f.err
}

func (f *fakeSetup) Check(_ context.Context, req setup.CheckRequest) (setup.CheckResult, error) {
	f.called, f.checkRq = "check", req
	if req.Observer != nil {
		req.Observer.TestStarted("unit", "go test ./...")
		req.Observer.TestOutput("unit", []byte("ok\n"))
		req.Observer.TestFinished(runner.TestRun{Name: "unit", Status: runner.Passed})
	}
	return f.check, f.err
}

func (f *fakeSetup) Apply(_ context.Context, req setup.ApplyRequest) (setup.ApplyResult, error) {
	f.called, f.applyRq = "apply", req
	return f.apply, f.err
}

func readFake(path string) ([]byte, error) {
	if path == "/repo/sub/proposal.json" || path == "/tmp/p.json" {
		return []byte("proposal"), nil
	}
	return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
}

func TestSetup(t *testing.T) {
	const settings = "/repo/.redpact/settings.json"
	tests := []struct {
		name     string
		args     []string
		fake     fakeSetup
		wantCall string
		wantCode int
		want     string
	}{
		{
			name: "scan",
			args: []string{"setup", "scan"},
			fake: fakeSetup{scan: setup.ScanResult{Root: "/repo", SettingsPath: settings, Candidates: []toolchain.Test{
				{Name: "go", Command: "go test ./..."}, {Name: "web", Dir: "web", Command: "npm test"},
			}}},
			wantCall: "scan /repo/sub",
			wantCode: ExitPassed,
			want: `{"ok":true,"repo":"/repo","settings":{"path":"` + settings + `","found":false},
				"candidates":[{"name":"go","command":"go test ./..."},{"name":"web","dir":"web","command":"npm test"}],
				"next":"New settings run in a container by default. Set workspace.image to choose the image or workspace to null to run on the host. These are guesses from the build files. Check them against the project's README, scripts and CI, add what they miss (integration tests, linters, builds), write the proposal to a file outside .redpact/ and run ` + "`redpact setup check <file>`" + `."}`,
		},
		{
			name: "check passes",
			args: []string{"setup", "check", "proposal.json"},
			fake: fakeSetup{check: setup.CheckResult{Root: "/repo", State: setup.Passed, Warnings: []string{}, Tests: []setup.Checked{
				{Name: "unit", Command: "go test ./...", Status: runner.Passed, LogTail: "ok\n"},
			}}},
			wantCall: "check",
			wantCode: ExitPassed,
			want: `{"ok":true,"repo":"/repo","state":"passed",
				"tests":[{"name":"unit","command":"go test ./...","result":"passed","exitCode":0,"logTail":"ok\n"}],
				"warnings":[],
				"next":"Show the user the proposed settings and this result, and ask whether to write them. Only after they agree, run ` + "`redpact setup apply proposal.json`" + `."}`,
		},
		{
			name: "check finds failing tests",
			args: []string{"setup", "check", "/tmp/p.json"},
			fake: fakeSetup{check: setup.CheckResult{Root: "/repo", State: setup.Failing, Tests: []setup.Checked{
				{Name: "web", Dir: "web", Command: "npm test", Status: runner.Failed, ExitCode: 1, LogTail: "FAIL"},
			}}},
			wantCall: "check",
			wantCode: ExitFailed,
			want: `{"ok":true,"repo":"/repo","state":"failing",
				"tests":[{"name":"web","dir":"web","command":"npm test","result":"failed","exitCode":1,"logTail":"FAIL"}],
				"warnings":[],
				"next":"Some tests failed. If a command is wrong, fix the proposal and check again. If the code itself fails, show the user which tests fail and why; only if they agree to keep those tests, run ` + "`redpact setup apply /tmp/p.json --accept-failed`" + `."}`,
		},
		{
			name: "check finds commands that cannot run",
			args: []string{"setup", "check", "proposal.json"},
			fake: fakeSetup{check: setup.CheckResult{Root: "/repo", State: setup.Broken, Tests: []setup.Checked{
				{Name: "unit", Command: "gradle test", Status: runner.Failed, ExitCode: 127, LogTail: "gradle: command not found"},
			}}},
			wantCall: "check",
			wantCode: ExitFailed,
			want: `{"ok":true,"repo":"/repo","state":"broken",
				"tests":[{"name":"unit","command":"gradle test","result":"failed","exitCode":127,"logTail":"gradle: command not found"}],
				"warnings":[],
				"next":"Some commands could not run: not found, not executable, timed out or canceled. Fix the proposal, or ask the user to install what is missing, then check again."}`,
		},
		{
			name:     "apply",
			args:     []string{"setup", "apply", "proposal.json", "--accept-failed"},
			fake:     fakeSetup{apply: setup.ApplyResult{Path: settings, Action: setup.Created}},
			wantCall: "apply",
			wantCode: ExitPassed,
			want: `{"ok":true,"path":"` + settings + `","action":"created",
				"next":"Commit .redpact/settings.json. From now on run ` + "`redpact test`" + `."}`,
		},
		{
			name:     "apply without a check",
			args:     []string{"setup", "apply", "proposal.json"},
			fake:     fakeSetup{err: &setup.Error{Code: setup.NotChecked, Err: errors.New("differs")}},
			wantCall: "apply",
			wantCode: ExitInput,
			want: `{"ok":false,"error":{"code":"not_checked","message":"differs"},
				"next":"Run ` + "`redpact setup check`" + ` on exactly this file first."}`,
		},
		{
			name:     "apply over existing settings",
			args:     []string{"setup", "apply", "proposal.json"},
			fake:     fakeSetup{err: &setup.Error{Code: setup.SettingsExist, Err: errors.New("exists")}},
			wantCall: "apply",
			wantCode: ExitInput,
			want: `{"ok":false,"error":{"code":"settings_exist","message":"exists"},
				"next":"The repository already has settings. Pass --replace only if the user asked to replace them."}`,
		},
		{
			name:     "invalid proposal",
			args:     []string{"setup", "check", "proposal.json"},
			fake:     fakeSetup{err: &setup.Error{Code: setup.SettingsInvalid, Err: errors.New("tests: at least one test is required")}},
			wantCall: "check",
			wantCode: ExitInput,
			want: `{"ok":false,"error":{"code":"settings_invalid","message":"tests: at least one test is required"},
				"next":"Fix the proposal as error.message says, then check it again."}`,
		},
		{
			name:     "missing proposal file",
			args:     []string{"setup", "check", "nope.json"},
			wantCode: ExitInput,
			want: `{"ok":false,"error":{"code":"proposal_unreadable","message":"open /repo/sub/nope.json: file does not exist"},
				"next":"Write the proposed settings to a file and pass its path."}`,
		},
		{name: "no subcommand", args: []string{"setup"}, wantCode: ExitInput},
		{name: "unknown subcommand", args: []string{"setup", "write"}, wantCode: ExitInput},
		{name: "check without a file", args: []string{"setup", "check"}, wantCode: ExitInput},
		{name: "scan takes no file", args: []string{"setup", "scan", "x"}, wantCode: ExitInput},
		{name: "check takes no apply flags", args: []string{"setup", "check", "proposal.json", "--replace"}, wantCode: ExitInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := tt.fake
			var stdout, stderr bytes.Buffer
			env := Env{Dir: "/repo/sub", Stdout: &stdout, Stderr: &stderr, Setup: &fake, ReadFile: readFake, Environ: []string{"PATH=/bin"}}
			code := Run(context.Background(), tt.args, env)
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}
			if fake.called != tt.wantCall {
				t.Fatalf("called %q, want %q", fake.called, tt.wantCall)
			}
			if tt.want == "" {
				if stdout.Len() != 0 {
					t.Fatalf("stdout = %q, want nothing", stdout.String())
				}
				return
			}
			switch fake.called {
			case "check":
				if fake.checkRq.Dir != "/repo/sub" || string(fake.checkRq.Content) != "proposal" || len(fake.checkRq.Env) != 1 {
					t.Errorf("check request = %+v", fake.checkRq)
				}
				if !strings.Contains(stderr.String(), "go test ./...") {
					t.Errorf("stderr did not show progress: %q", stderr.String())
				}
			case "apply":
				if fake.applyRq.Dir != "/repo/sub" || string(fake.applyRq.Content) != "proposal" {
					t.Errorf("apply request = %+v", fake.applyRq)
				}
				wantAccept := strings.Contains(strings.Join(tt.args, " "), "--accept-failed")
				if fake.applyRq.AcceptFailed != wantAccept || fake.applyRq.Replace {
					t.Errorf("apply flags = %+v", fake.applyRq)
				}
			}
			assertJSON(t, stdout.Bytes(), tt.want)
		})
	}
}
