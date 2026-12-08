package cli

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/setup"
)

type fakeScanner struct {
	scan setup.ScanResult
	err  error
	dir  string
}

func (f *fakeScanner) Scan(_ context.Context, dir string) (setup.ScanResult, error) {
	f.dir = dir
	return f.scan, f.err
}

// fakeSetup stands in for the runtime: it answers with out or fails with
// err, and a check reports one test's progress first.
type fakeSetup struct {
	out     api.SetupOutput
	err     error
	called  string
	checkRq api.SetupCheckRequest
	applyRq api.SetupApplyRequest
}

func (f *fakeSetup) Check(_ context.Context, req api.SetupCheckRequest, progress func(api.SetupProgress)) (api.SetupOutput, error) {
	f.called, f.checkRq = "check", req
	progress(api.SetupProgress{Step: api.SetupStarted, Test: "unit", Command: "go test ./..."})
	progress(api.SetupProgress{Step: api.SetupOutputs, Test: "unit", Output: []byte("ok\n")})
	progress(api.SetupProgress{Step: api.SetupFinished, Test: "unit", Result: "passed"})
	return f.out, f.err
}

func (f *fakeSetup) Apply(_ context.Context, req api.SetupApplyRequest) (api.SetupOutput, error) {
	f.called, f.applyRq = "apply", req
	return f.out, f.err
}

func readFake(path string) ([]byte, error) {
	if path == "/repo/sub/proposal.json" || path == "/tmp/p.json" {
		return []byte("proposal"), nil
	}
	return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
}

func TestSetupScan(t *testing.T) {
	const settings = "/repo/.redpact/settings.json"
	tests := []struct {
		name     string
		scanner  fakeScanner
		wantCode int
		want     string
	}{
		{
			name: "guesses",
			scanner: fakeScanner{scan: setup.ScanResult{Root: "/repo", SettingsPath: settings, Candidates: []setup.Test{
				{Name: "go", Command: "go test ./..."}, {Name: "web", Dir: "web", Command: "npm test"},
			}}},
			wantCode: ExitPassed,
			want: `{"ok":true,"repo":"/repo","settings":{"path":"` + settings + `","found":false},
				"candidates":[{"name":"go","command":"go test ./..."},{"name":"web","dir":"web","command":"npm test"}],
				"next":"New settings run in a container by default. Set workspace.image to choose the image or workspace to null to run on the host. These are guesses from the build files. Check them against the project's README, scripts and CI, add what they miss (integration tests, linters, builds), write the proposal to a file outside .redpact/ and run ` + "`redpact setup check <file>`" + `."}`,
		},
		{
			name:     "finds nothing in a repository with settings",
			scanner:  fakeScanner{scan: setup.ScanResult{Root: "/repo", SettingsPath: settings, SettingsFound: true}},
			wantCode: ExitPassed,
			want: `{"ok":true,"repo":"/repo","settings":{"path":"` + settings + `","found":true},"candidates":[],
				"next":"These are guesses from the build files. Check them against the project's README, scripts and CI, add what they miss (integration tests, linters, builds), write the proposal to a file outside .redpact/ and run ` + "`redpact setup check <file>`" + `."}`,
		},
		{
			name:     "outside a worktree",
			scanner:  fakeScanner{err: &setup.Error{Code: setup.NoWorktree, Err: errors.New("not a git repository")}},
			wantCode: ExitInput,
			want:     `{"ok":false,"error":{"code":"no_worktree","message":"not a git repository"},"next":"Run redpact inside the git repository you are setting up."}`,
		},
		{
			name:     "a broken disk",
			scanner:  fakeScanner{err: errors.New("disk")},
			wantCode: ExitEnv,
			want:     `{"ok":false,"error":{"code":"internal","message":"disk"}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scanner := tt.scanner
			var stdout, stderr bytes.Buffer
			code := Run(context.Background(), []string{"setup", "scan"}, Env{Dir: "/repo/sub", Stdout: &stdout, Stderr: &stderr, SetupScanner: &scanner})
			if code != tt.wantCode || scanner.dir != "/repo/sub" {
				t.Fatalf("exit code = %d, want %d; scanned %q (stderr %q)", code, tt.wantCode, scanner.dir, stderr.String())
			}
			assertJSON(t, stdout.Bytes(), tt.want)
		})
	}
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
			name:     "a check that passes",
			args:     []string{"setup", "check", "proposal.json"},
			fake:     fakeSetup{out: api.SetupOutput{OK: true, Repo: "/repo", State: "passed", Tests: &[]api.SetupCheckedTest{}, Warnings: &[]string{}, Next: "apply it"}},
			wantCall: "check",
			wantCode: ExitPassed,
			want:     `{"ok":true,"repo":"/repo","state":"passed","tests":[],"warnings":[],"next":"apply it"}`,
		},
		{
			name:     "a check with failing tests",
			args:     []string{"setup", "check", "/tmp/p.json"},
			fake:     fakeSetup{out: api.SetupOutput{OK: true, Repo: "/repo", State: "failing", Next: "n"}},
			wantCall: "check",
			wantCode: ExitFailed,
			want:     `{"ok":true,"repo":"/repo","state":"failing","next":"n"}`,
		},
		{
			name:     "a check with commands that cannot run",
			args:     []string{"setup", "check", "proposal.json"},
			fake:     fakeSetup{out: api.SetupOutput{OK: true, Repo: "/repo", State: "broken", Next: "n"}},
			wantCall: "check",
			wantCode: ExitFailed,
			want:     `{"ok":true,"repo":"/repo","state":"broken","next":"n"}`,
		},
		{
			name:     "an invalid proposal",
			args:     []string{"setup", "check", "proposal.json"},
			fake:     fakeSetup{out: api.SetupOutput{Error: &api.Problem{Code: "settings_invalid", Message: "bad"}, Next: "fix it"}},
			wantCall: "check",
			wantCode: ExitInput,
			want:     `{"ok":false,"error":{"code":"settings_invalid","message":"bad"},"next":"fix it"}`,
		},
		{
			name:     "the runtime cannot be reached",
			args:     []string{"setup", "check", "proposal.json"},
			fake:     fakeSetup{err: errors.New("cannot reach the runtime")},
			wantCall: "check",
			wantCode: ExitEnv,
			want:     `{"ok":false,"error":{"code":"internal","message":"cannot reach the runtime"}}`,
		},
		{
			name:     "apply",
			args:     []string{"setup", "apply", "proposal.json", "--accept-failed"},
			fake:     fakeSetup{out: api.SetupOutput{OK: true, Path: settings, Action: "created", Next: "commit"}},
			wantCall: "apply",
			wantCode: ExitPassed,
			want:     `{"ok":true,"path":"` + settings + `","action":"created","next":"commit"}`,
		},
		{
			name:     "apply without a check",
			args:     []string{"setup", "apply", "proposal.json"},
			fake:     fakeSetup{out: api.SetupOutput{Error: &api.Problem{Code: "not_checked", Message: "differs"}, Next: "check it"}},
			wantCall: "apply",
			wantCode: ExitInput,
			want:     `{"ok":false,"error":{"code":"not_checked","message":"differs"},"next":"check it"}`,
		},
		{
			name:     "apply with a broken disk",
			args:     []string{"setup", "apply", "proposal.json", "--replace"},
			fake:     fakeSetup{out: api.SetupOutput{Error: &api.Problem{Code: "internal", Message: "disk"}}},
			wantCall: "apply",
			wantCode: ExitEnv,
			want:     `{"ok":false,"error":{"code":"internal","message":"disk"}}`,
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
			env := Env{Dir: "/repo/sub", Stdout: &stdout, Stderr: &stderr, Setup: &fake, SetupScanner: &fakeScanner{}, ReadFile: readFake, Environ: []string{"PATH=/bin"}}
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
			args := strings.Join(tt.args, " ")
			switch fake.called {
			case "check":
				rq := fake.checkRq
				if rq.Dir != "/repo/sub" || rq.Settings != "proposal" || rq.File != tt.args[2] || len(rq.Env) != 1 {
					t.Errorf("check request = %+v", rq)
				}
				if want := "redpact: checking unit: go test ./...\nok\nredpact: unit passed (exit 0)\n"; stderr.String() != want {
					t.Errorf("stderr = %q, want %q", stderr.String(), want)
				}
			case "apply":
				rq := fake.applyRq
				if rq.Dir != "/repo/sub" || rq.Settings != "proposal" {
					t.Errorf("apply request = %+v", rq)
				}
				if rq.AcceptFailed != strings.Contains(args, "--accept-failed") || rq.Replace != strings.Contains(args, "--replace") {
					t.Errorf("apply flags = %+v", rq)
				}
			}
			assertJSON(t, stdout.Bytes(), tt.want)
		})
	}
}
