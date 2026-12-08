package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/scope"
	"github.com/wo658/redpact/internal/domain/testdef"
)

const root = "/repo"

const unitSettings = `{"tests": {"unit": {"mode": "in-process", "command": "go test"}}}`

func TestTestRejectsRequest(t *testing.T) {
	tests := []struct {
		name     string
		worktree error
		settings string
		names    []string
		want     Code
	}{
		{name: "outside a worktree", worktree: errors.New("not a git repository"), want: NoWorktree},
		{name: "no settings file", want: NotSetup},
		{name: "invalid settings", settings: `{"tests": {}}`, want: SettingsInvalid},
		{name: "unknown test", settings: unitSettings, names: []string{"e2e"}, want: NoTestsMatched},
		{
			name:     "out-of-process test",
			settings: `{"tests": {"api": {"mode": "out-of-process", "command": "x"}}}`,
			names:    []string{"api"},
			want:     NotSupported,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := fakeFiles{}
			if tt.settings != "" {
				files[root+"/"+scope.SettingsFile] = []byte(tt.settings)
			}
			s := Service{
				Worktree: fakeWorktree{root: root, err: tt.worktree},
				Files:    files,
				Executor: &fakeExecutor{t: t},
			}
			_, err := s.Test(context.Background(), Request{Dir: root + "/sub", Names: tt.names})
			var rerr *Error
			if !errors.As(err, &rerr) || rerr.Code != tt.want {
				t.Fatalf("err = %v, want code %s", err, tt.want)
			}
		})
	}
}

func TestTestRuns(t *testing.T) {
	tests := []struct {
		name        string
		exitCode    int
		wantStatus  Status
		wantVerdict evidence.Verdict
	}{
		{
			name: "exit 0 passes", exitCode: 0,
			wantStatus: Passed, wantVerdict: evidence.Verdict{State: evidence.Ready, Reasons: []evidence.Reason{}},
		},
		{
			name: "exit 1 fails", exitCode: 1,
			wantStatus: Failed, wantVerdict: evidence.Verdict{State: evidence.Unverified, Reasons: []evidence.Reason{evidence.NotCompared}},
		},
		{
			name: "any other non-zero exit fails", exitCode: 2,
			wantStatus: Failed, wantVerdict: evidence.Verdict{State: evidence.Unverified, Reasons: []evidence.Reason{evidence.NotCompared}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := fakeFiles{root + "/" + scope.SettingsFile: []byte(unitSettings)}
			exec := &fakeExecutor{t: t, run: func(dir, line string, out io.Writer) int {
				fmt.Fprintln(out, "command output")
				return tt.exitCode
			}}
			obs := &fakeObserver{}
			s := Service{Worktree: fakeWorktree{root: root}, Files: files, Executor: exec}

			got, err := s.Test(context.Background(), Request{Dir: root + "/sub", Observer: obs})
			if err != nil {
				t.Fatalf("Test: %v", err)
			}
			if exec.dir != root || exec.line != "go test" {
				t.Fatalf("ran %q in %q, want %q in %q", exec.line, exec.dir, "go test", root)
			}
			if len(got.Tests) != 1 {
				t.Fatalf("tests = %+v, want one", got.Tests)
			}
			run := got.Tests[0]
			if run.Name != "unit" || run.Mode != testdef.InProcess || run.ExitCode != tt.exitCode || run.Status != tt.wantStatus || run.Detail != "" {
				t.Fatalf("run = %+v, want name unit, exit %d, status %s and no detail", run, tt.exitCode, tt.wantStatus)
			}
			if !reflect.DeepEqual(evidence.Decide(got.Facts), tt.wantVerdict) {
				t.Fatalf("facts %+v do not give verdict %+v", got.Facts, tt.wantVerdict)
			}
			if !reflect.DeepEqual(got.Verdict, tt.wantVerdict) {
				t.Fatalf("verdict = %+v, want %+v", got.Verdict, tt.wantVerdict)
			}
			if got.Root != root {
				t.Fatalf("root = %q, want %q", got.Root, root)
			}
			if obs.started != "unit go test" || obs.output.String() != "unit: command output\n" || obs.finished.Status != tt.wantStatus {
				t.Fatalf("observer saw started %q, output %q, finished %+v; want the test, its output and its result", obs.started, obs.output.String(), obs.finished)
			}
		})
	}
}

func TestTestReturnsWarnings(t *testing.T) {
	files := fakeFiles{root + "/" + scope.SettingsFile: []byte(`{"tests": {"unit": {"command": "go test"}}}`)}
	s := Service{
		Worktree: fakeWorktree{root: root},
		Files:    files,
		Executor: &fakeExecutor{t: t, run: func(string, string, io.Writer) int { return 0 }},
	}
	got, err := s.Test(context.Background(), Request{Dir: root})
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	if len(got.Warnings) != 1 {
		t.Fatalf("warnings = %v, want one about the missing mode", got.Warnings)
	}
}

func TestTestRunsInDir(t *testing.T) {
	files := fakeFiles{root + "/" + scope.SettingsFile: []byte(`{"tests": {"unit": {"mode": "in-process", "dir": "services/api", "command": "go test"}}}`)}
	exec := &fakeExecutor{t: t, run: func(string, string, io.Writer) int { return 0 }}
	s := Service{
		Worktree: fakeWorktree{root: root},
		Files:    files,
		Executor: exec,
	}
	got, err := s.Test(context.Background(), Request{Dir: root})
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	if exec.dir != root+"/services/api" {
		t.Fatalf("ran in %q, want %q", exec.dir, root+"/services/api")
	}
	if got.Tests[0].Status != Passed {
		t.Fatalf("run = %+v, want passed", got.Tests[0])
	}
}

func TestCheckPlansWithoutRunning(t *testing.T) {
	files := fakeFiles{root + "/" + scope.SettingsFile: []byte(`{"tests": {"unit": {"command": "go test"}}}`)}
	s := Service{
		Worktree: fakeWorktree{root: root},
		Files:    files,
		Executor: &fakeExecutor{t: t},
	}
	plan, err := s.Check(context.Background(), Request{Dir: root + "/sub"})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if plan.Root != root || len(plan.Tests) != 1 || plan.Tests[0].Name != "unit" || len(plan.Warnings) != 1 {
		t.Fatalf("plan = %+v, want root %s, test unit and one warning", plan, root)
	}

	_, err = s.Check(context.Background(), Request{Dir: root, Names: []string{"e2e"}})
	var rerr *Error
	if !errors.As(err, &rerr) || rerr.Code != NoTestsMatched {
		t.Fatalf("err = %v, want %s", err, NoTestsMatched)
	}
}

func TestTestPassesEnv(t *testing.T) {
	const withEnv = `{"tests": {"unit": {"mode": "in-process", "command": "go test",
	  "env": {"passthrough": ["DATABASE_URL", "NPM_TOKEN"], "set": {"APP_ENV": "test"}}}}}`
	tests := []struct {
		name     string
		settings string
		env      []string
		want     []string
	}{
		{name: "nil inherits", settings: unitSettings, env: nil, want: nil},
		{
			name:     "filters to the allow list",
			settings: unitSettings,
			env:      []string{"PATH=/bin", "GITHUB_TOKEN=x", "EDITOR=vim"},
			want:     []string{"PATH=/bin", "REDPACT_BASE=", "REDPACT_CHANGED_FILES=", "REDPACT_SCOPE=full"},
		},
		{
			name:     "adds passthrough and set",
			settings: withEnv,
			env:      []string{"PATH=/bin", "NPM_TOKEN=n", "DATABASE_URL=d", "APP_ENV=prod", "EDITOR=vim"},
			want:     []string{"PATH=/bin", "NPM_TOKEN=n", "DATABASE_URL=d", "APP_ENV=test", "REDPACT_BASE=", "REDPACT_CHANGED_FILES=", "REDPACT_SCOPE=full"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := fakeFiles{root + "/" + scope.SettingsFile: []byte(tt.settings)}
			exec := &envExecutor{files: files}
			s := Service{
				Worktree: fakeWorktree{root: root},
				Files:    files,
				Executor: exec,
			}
			if _, err := s.Test(context.Background(), Request{Dir: root, Env: tt.env}); err != nil {
				t.Fatalf("Test: %v", err)
			}
			if !reflect.DeepEqual(exec.env, tt.want) {
				t.Fatalf("env = %v, want %v", exec.env, tt.want)
			}
		})
	}
}

func TestTestStopsCommands(t *testing.T) {
	const slow = `{"tests": {"unit": {"mode": "in-process", "command": "go test", "timeout": "50ms"}}}`
	tests := []struct {
		name       string
		cancel     bool
		wantDetail string
	}{
		{name: "timeout", wantDetail: "timed out after 50ms; the command and its child processes were stopped"},
		{name: "cancel", cancel: true, wantDetail: "canceled; the command and its child processes were stopped"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := fakeFiles{root + "/" + scope.SettingsFile: []byte(slow)}
			s := Service{
				Worktree: fakeWorktree{root: root},
				Files:    files,
				Executor: blockingExecutor{},
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tt.cancel {
				go func() {
					time.Sleep(10 * time.Millisecond)
					cancel()
				}()
			}
			got, err := s.Test(ctx, Request{Dir: root})
			if err != nil {
				t.Fatalf("Test: %v", err)
			}
			if run := got.Tests[0]; run.Status != RunnerFailed || run.Detail != tt.wantDetail {
				t.Fatalf("run = %+v, want runner_failed with %q", run, tt.wantDetail)
			}
		})
	}
}

// blockingExecutor runs until its context is done, like a stopped command.
type blockingExecutor struct{}

func (blockingExecutor) Run(ctx context.Context, _, _ string, _ []string, _ io.Writer) (int, error) {
	<-ctx.Done()
	return -1, ctx.Err()
}

type envExecutor struct {
	files fakeFiles
	env   []string
}

func (e *envExecutor) Run(_ context.Context, dir, _ string, env []string, _ io.Writer) (int, error) {
	e.env = env
	return 0, nil
}

type fakeWorktree struct {
	root string
	err  error
}

func (w fakeWorktree) Root(context.Context, string) (string, error) { return w.root, w.err }

type fakeFiles map[string][]byte

func (f fakeFiles) ReadFile(path string) ([]byte, error) {
	data, ok := f[path]
	if !ok {
		return nil, fmt.Errorf("open %s: %w", path, fs.ErrNotExist)
	}
	return data, nil
}

func (f fakeFiles) Glob(pattern string) ([]string, error) {
	var out []string
	for name := range f {
		ok, err := path.Match(pattern, name)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out, nil
}

func (f fakeFiles) Remove(path string) error {
	delete(f, path)
	return nil
}

type fakeExecutor struct {
	t         *testing.T
	run       func(dir, line string, out io.Writer) int
	dir, line string
}

func (e *fakeExecutor) Run(_ context.Context, dir, line string, env []string, out io.Writer) (int, error) {
	e.dir, e.line = dir, line
	if env != nil {
		e.t.Errorf("env = %v, want nil so direct runs inherit the environment", env)
	}
	if e.run == nil {
		e.t.Fatal("no command should run")
	}
	return e.run(dir, line, out), nil
}

type fakeObserver struct {
	started  string
	output   bytes.Buffer
	finished TestRun
}

func (o *fakeObserver) TestStarted(name, command string) { o.started = name + " " + command }

func (o *fakeObserver) TestOutput(name string, p []byte) {
	o.output.WriteString(name + ": ")
	o.output.Write(p)
}

func (o *fakeObserver) TestFinished(run TestRun) { o.finished = run }

// A shell exits 126 for a command it cannot execute and 127 for one it
// cannot find. Neither says anything about the code under test.
func TestTestReportsCommandsTheShellCannotRun(t *testing.T) {
	const settings = `{"tests": {"web": {"mode": "in-process", "command": "npm run check"}}}`
	tests := []struct {
		code       int
		wantStatus Status
		wantDetail string
	}{
		{code: 126, wantStatus: RunnerFailed, wantDetail: "the shell could not run the command (exit 126): a program it calls is not executable; `redpact doctor` lists what is missing"},
		{code: 127, wantStatus: RunnerFailed, wantDetail: "the shell could not run the command (exit 127): a program it calls is not installed; `redpact doctor` lists what is missing"},
		{code: 1, wantStatus: Failed},
		{code: 125, wantStatus: Failed},
		{code: 128, wantStatus: Failed},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("exit %d", tt.code), func(t *testing.T) {
			files := fakeFiles{root + "/" + scope.SettingsFile: []byte(settings)}
			s := Service{
				Worktree: fakeWorktree{root: root},
				Files:    files,
				Executor: &fakeExecutor{t: t, run: func(string, string, io.Writer) int { return tt.code }},
			}
			got, err := s.Test(context.Background(), Request{Dir: root})
			if err != nil {
				t.Fatalf("Test: %v", err)
			}
			run := got.Tests[0]
			if run.Status != tt.wantStatus || run.Detail != tt.wantDetail || run.ExitCode != tt.code {
				t.Fatalf("run = %+v, want %s with detail %q", run, tt.wantStatus, tt.wantDetail)
			}
			wantNotRun := tt.wantStatus == RunnerFailed
			if got.Facts.NotRun != wantNotRun {
				t.Fatalf("facts = %+v, want NotRun %v", got.Facts, wantNotRun)
			}
		})
	}
}
