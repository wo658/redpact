package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/runner"
)

func TestRunCommands(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantOut  string
	}{
		{name: "prints version", args: []string{"version"}, wantCode: ExitPassed, wantOut: "1.2.3\n"},
		{name: "rejects missing command", args: nil, wantCode: ExitInput},
		{name: "rejects unknown command", args: []string{"nope"}, wantCode: ExitInput},
		{name: "rejects unknown flag", args: []string{"test", "--fast"}, wantCode: ExitInput},
		{name: "rejects --full with names", args: []string{"test", "--full", "unit"}, wantCode: ExitInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(context.Background(), tt.args, Env{Stdout: &stdout, Stderr: &stderr, Version: "1.2.3", Tester: &fakeTester{}})
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}
			if stdout.String() != tt.wantOut {
				t.Fatalf("stdout = %q, want %q", stdout.String(), tt.wantOut)
			}
		})
	}
}

func TestRunSuggestsCorrectionsForTypos(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "transposed command letters", args: []string{"stauts"}, want: "status"},
		{name: "short command", args: []string{"tset"}, want: "test"},
		{name: "test flag", args: []string{"test", "--ful"}, want: "--full"},
		{name: "doctor flag", args: []string{"doctor", "--jsno"}, want: "--json"},
		{name: "result flag with a value", args: []string{"result", "--sumary=example"}, want: "--summary"},
		{name: "skills flag", args: []string{"skills", "install", "--scoep", "repo"}, want: "--scope"},
		{name: "setup flag", args: []string{"setup", "apply", "--relpace", "settings.json"}, want: "--replace"},
		{name: "project flag", args: []string{"project", "save", "--relpace", "website"}, want: "--replace"},
		{name: "project check has no replace option", args: []string{"project", "check", "--relpace"}},
		{name: "unrelated command", args: []string{"totally-unrelated"}},
		{name: "unrelated flag", args: []string{"test", "--totally-unrelated"}},
		{name: "unexpected argument", args: []string{"open", "extra"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(context.Background(), tt.args, Env{Stdout: &stdout, Stderr: &stderr})
			if code != ExitInput || stdout.Len() != 0 {
				t.Fatalf("exit code = %d, stdout = %q, want exit %d and empty stdout", code, &stdout, ExitInput)
			}
			lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
			if len(lines) < 2 || len(lines) > 3 || !strings.Contains(lines[len(lines)-1], "redpact help") {
				t.Fatalf("want short error and help pointer, got %q", &stderr)
			}
			suggestion := strings.Contains(stderr.String(), "did you mean")
			if tt.want == "" && suggestion ||
				tt.want != "" && !strings.Contains(stderr.String(), "did you mean \""+tt.want+"\"?") {
				t.Fatalf("want suggestion %q, got %q", tt.want, &stderr)
			}
		})
	}
}

func TestRunTestPassesRequest(t *testing.T) {
	tests := []struct {
		args      []string
		wantNames []string
		wantScope config.Scope
	}{
		{args: []string{"test"}, wantScope: config.Change},
		{args: []string{"test", "--full"}, wantScope: config.Full},
		{args: []string{"test", "unit", "integration"}, wantNames: []string{"unit", "integration"}, wantScope: config.Change},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			tester := &fakeTester{run: passedRun()}
			var stdout, stderr bytes.Buffer
			Run(context.Background(), tt.args, Env{Dir: "/repo/sub", Stdout: &stdout, Stderr: &stderr, Tester: tester})
			if tester.req.Dir != "/repo/sub" || !reflect.DeepEqual(tester.req.Names, tt.wantNames) || tester.req.Scope != tt.wantScope {
				t.Fatalf("request = %+v, want dir /repo/sub, names %v and scope %s", tester.req, tt.wantNames, tt.wantScope)
			}
		})
	}
}

func TestRunTestNextAfterPassing(t *testing.T) {
	tests := []struct {
		name    string
		scope   config.Scope
		style   config.Report
		reasons []evidence.Reason
		want    string
	}{
		{name: "full while the code changed", scope: config.Full, reasons: []evidence.Reason{evidence.SourceChanged}, want: "Every test passed, but the code changed while they ran, so the result does not cover it. Run `redpact test --full` again without editing meanwhile."},
		{name: "full", scope: config.Full, want: "Every test passed. Write the work report to a file and submit it with `redpact result --summary-file <file>`. Write the report as one HTML page that helps a person understand the work, made as `redpact guide report` says."},
		{name: "full in Korean", scope: config.Full, style: config.Report{Language: "ko"}, want: "Every test passed. Write the work report to a file and submit it with `redpact result --summary-file <file>`. Write the report in Korean (ko), as one HTML page that helps a person understand the work, made as `redpact guide report` says."},
		{name: "before scopes", want: ""},
		{name: "change", scope: config.Change, want: "Only the tests your changes touch ran. Keep working with `redpact test`; when the work is done, run `redpact test --full` before you report it."},
		{name: "named", scope: config.Named, want: "Only the named tests ran. When the work is done, run `redpact test --full` before you report it."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run := passedRun()
			run.Scope = tt.scope
			if tt.reasons != nil {
				run.Verdict = evidence.Verdict{State: evidence.Unverified, Reasons: tt.reasons}
			}
			var stdout, stderr bytes.Buffer
			style := func(context.Context, string) config.Report { return tt.style }
			Run(context.Background(), []string{"test"}, Env{Stdout: &stdout, Stderr: &stderr, Tester: &fakeTester{run: run}, ReportStyle: style})
			var out struct{ Next string }
			if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			if out.Next != tt.want {
				t.Fatalf("next = %q, want %q", out.Next, tt.want)
			}
		})
	}
}

func TestRunTestLogsProgressToStderr(t *testing.T) {
	tester := &fakeTester{
		run: passedRun(),
		progress: func(p func(evidence.Event)) {
			p(evidence.Event{Type: evidence.RunStarted})
			p(evidence.Event{Type: evidence.TestStarted, Test: "unit", Command: "go test"})
			p(evidence.Event{Type: evidence.TestLog, Test: "unit", Text: "ok  example.com/calc\n"})
			p(evidence.Event{Type: evidence.TestFinished, Test: "unit", Result: "passed"})
		},
	}
	var stdout, stderr bytes.Buffer
	Run(context.Background(), []string{"test"}, Env{Stdout: &stdout, Stderr: &stderr, Tester: tester})
	want := "redpact: unit: go test\nok  example.com/calc\nredpact: unit: passed\n"
	if stderr.String() != want {
		t.Fatalf("stderr = %q, want %q", stderr.String(), want)
	}
}

func TestRunTestOutput(t *testing.T) {
	one, dur := 1, int64(20)
	tests := []struct {
		name     string
		run      evidence.Run
		link     string
		err      error
		wantCode int
		want     string
	}{
		{
			name:     "passed",
			run:      passedRun(),
			link:     "http://127.0.0.1:1/#/runs/20261201-153045-a1b2c3",
			wantCode: ExitPassed,
			want: `{"ok":true,"link":"http://127.0.0.1:1/#/runs/20261201-153045-a1b2c3","id":"20261201-153045-a1b2c3","checkoutId":"816fc349d3fa","worktree":"/repo","status":"finished","result":"passed",
				"verdict":{"state":"ready","reasons":[]},"startedAt":"2026-12-01T15:30:45Z","finishedAt":"2026-12-01T15:31:00Z",
				"source":{"start":{"commit":"abc","changes":""},"end":{"commit":"abc","changes":""}},
				"tests":[{"name":"unit","mode":"in-process","command":"go test","status":"finished","result":"passed","exitCode":0,"durationMs":20}]}`,
		},
		{
			name: "failed",
			run: evidence.Run{
				Info: evidence.Info{
					Worktree: "/repo", Status: evidence.Finished, Result: evidence.Failed,
					Verdict:  evidence.Verdict{State: evidence.Unverified, Reasons: []evidence.Reason{evidence.NotCompared}},
					Warnings: []string{"w"},
				},
				Tests: []evidence.Test{{
					Name: "unit", Mode: "in-process", Command: "go test", Status: evidence.Finished, Result: "failed", ExitCode: &one, DurationMs: &dur,
				}},
			},
			wantCode: ExitFailed,
			want: `{"ok":true,"worktree":"/repo","status":"finished","result":"failed","verdict":{"state":"unverified","reasons":["not_compared"]},
				"tests":[{"name":"unit","mode":"in-process","command":"go test","status":"finished","result":"failed","exitCode":1,"durationMs":20}],
				"warnings":["w"],
				"next":"Fix what failed in unit (see its log on stderr) and run ` + "`redpact test`" + ` again."}`,
		},
		{
			name: "runner failed",
			run: evidence.Run{
				Info: evidence.Info{
					Worktree: "/repo", Status: evidence.Finished, Result: evidence.Failed,
					Verdict: evidence.Verdict{State: evidence.Unverified, Reasons: []evidence.Reason{evidence.NotRun}},
				},
				Tests: []evidence.Test{{
					Name: "unit", Mode: "in-process", Command: "go test", Status: evidence.Finished, Result: "runner_failed", ExitCode: &one, DurationMs: &dur,
					Detail: "timed out after 30m0s",
				}},
			},
			wantCode: ExitFailed,
			want: `{"ok":true,"worktree":"/repo","status":"finished","result":"failed","verdict":{"state":"unverified","reasons":["not_run"]},
				"tests":[{"name":"unit","mode":"in-process","command":"go test","status":"finished","result":"runner_failed","exitCode":1,"durationMs":20,"detail":"timed out after 30m0s"}],
				"next":"unit did not finish (see detail). Fix that and run ` + "`redpact test`" + ` again."}`,
		},
		{
			name: "failures compared with the base",
			run: evidence.Run{
				Info: evidence.Info{
					Worktree: "/repo", Status: evidence.Finished, Result: evidence.Failed,
					Verdict: evidence.Verdict{State: evidence.Blocked, Reasons: []evidence.Reason{evidence.NewFailures}},
					Base:    &evidence.BaseRef{Branch: "main", Commit: "b1"},
				},
				Tests: []evidence.Test{
					{Name: "unit", Mode: "in-process", Command: "go test", Status: evidence.Finished, Result: "failed", ExitCode: &one, State: evidence.NewFailure, Runs: 1, Base: &evidence.BaseTest{Result: "passed"}},
					{Name: "lint", Mode: "in-process", Command: "lint", Status: evidence.Finished, Result: "failed", ExitCode: &one, State: evidence.BrokenOnBase, Runs: 1, Base: &evidence.BaseTest{Result: "failed", ExitCode: &one}},
					{Name: "web", Mode: "in-process", Command: "npm test", Status: evidence.Finished, Result: "failed", ExitCode: &one, State: evidence.FlakyTest, Runs: 3},
					{Name: "vet", Mode: "in-process", Command: "go vet", Status: evidence.Finished, Result: "passed", State: evidence.Healthy, Runs: 1},
				},
			},
			wantCode: ExitFailed,
			want: `{"ok":true,"worktree":"/repo","status":"finished","result":"failed","verdict":{"state":"blocked","reasons":["new_failures"]},
				"base":{"branch":"main","commit":"b1"},
				"tests":[
					{"name":"unit","mode":"in-process","command":"go test","status":"finished","result":"failed","exitCode":1,"state":"new_failure","runs":1,"base":{"result":"passed"}},
					{"name":"lint","mode":"in-process","command":"lint","status":"finished","result":"failed","exitCode":1,"state":"broken_on_base","runs":1,"base":{"result":"failed","exitCode":1}},
					{"name":"web","mode":"in-process","command":"npm test","status":"finished","result":"failed","exitCode":1,"state":"flaky","runs":3},
					{"name":"vet","mode":"in-process","command":"go vet","status":"finished","result":"passed","state":"healthy","runs":1}],
				"next":"Fix what failed in unit (see its log on stderr): it passes on the base branch, so this worktree broke it. Then run ` + "`redpact test`" + ` again. web failed but has passed on this same code. Run ` + "`redpact test`" + ` again; if the result keeps changing, tell the user the test is flaky. lint fails on the base branch too, so this worktree did not break it. Tell the user; fix it only if that is your task."}`,
		},
		{
			name:     "request error",
			err:      &runner.Error{Code: runner.NotSetup, Err: errors.New("no settings")},
			wantCode: ExitInput,
			want: `{"ok":false,"error":{"code":"not_setup","message":"no settings"},
				"next":"Redpact is not set up here. Tell the user; set it up only if they ask, as ` + "`redpact guide setup`" + ` describes."}`,
		},
		{
			name:     "git cannot run",
			err:      &runner.Error{Code: runner.GitMissing, Err: errors.New("git cannot run")},
			wantCode: ExitEnv,
			want: `{"ok":false,"error":{"code":"git_missing","message":"git cannot run"},
				"next":"Git is missing or cannot run. Ask the user to run ` + "`redpact doctor`" + ` and install what it lists."}`,
		},
		{
			name:     "git cannot run in the runtime",
			err:      codedErr{"git_missing"},
			wantCode: ExitEnv,
			want: `{"ok":false,"error":{"code":"git_missing","message":"coded git_missing"},
				"next":"Git is missing or cannot run. Ask the user to run ` + "`redpact doctor`" + ` and install what it lists."}`,
		},
		{
			name:     "runtime input error",
			err:      codedErr{"settings_invalid"},
			wantCode: ExitInput,
			want:     `{"ok":false,"error":{"code":"settings_invalid","message":"coded settings_invalid"},"next":"Fix .redpact/settings.json and run ` + "`redpact test`" + ` again."}`,
		},
		{
			name:     "runtime mismatch",
			err:      codedErr{"runtime_mismatch"},
			wantCode: ExitEnv,
			want:     `{"ok":false,"error":{"code":"runtime_mismatch","message":"coded runtime_mismatch"}}`,
		},
		{
			name:     "api code outside the schema",
			err:      codedErr{"shutting_down"},
			wantCode: ExitEnv,
			want:     `{"ok":false,"error":{"code":"internal","message":"coded shutting_down"}}`,
		},
		{
			name:     "unexpected error",
			err:      errors.New("disk on fire"),
			wantCode: ExitEnv,
			want:     `{"ok":false,"error":{"code":"internal","message":"disk on fire"}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(context.Background(), []string{"test"}, Env{Stdout: &stdout, Stderr: &stderr, Tester: &fakeTester{run: tt.run, link: tt.link, err: tt.err}})
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d", code, tt.wantCode)
			}
			var got, want any
			if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
			}
			if err := json.Unmarshal([]byte(tt.want), &want); err != nil {
				t.Fatalf("bad want JSON: %v", err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("stdout =\n%s\nwant\n%s", stdout.String(), tt.want)
			}
		})
	}
}

func passedRun() evidence.Run {
	zero, dur := 0, int64(20)
	return evidence.Run{
		Info: evidence.Info{
			ID: "20261201-153045-a1b2c3", CheckoutID: "816fc349d3fa", Worktree: "/repo",
			Status: evidence.Finished, Result: evidence.Passed,
			Verdict:    evidence.Verdict{State: evidence.Ready, Reasons: []evidence.Reason{}},
			StartedAt:  time.Date(2026, 12, 1, 15, 30, 45, 0, time.UTC),
			FinishedAt: time.Date(2026, 12, 1, 15, 31, 0, 0, time.UTC),
			Source:     &evidence.Source{Start: &evidence.SourceState{Commit: "abc"}, End: &evidence.SourceState{Commit: "abc"}},
		},
		Tests: []evidence.Test{{
			Name: "unit", Mode: "in-process", Command: "go test", Status: evidence.Finished, Result: "passed", ExitCode: &zero, DurationMs: &dur,
		}},
	}
}

// Ctrl-C stops waiting for the runtime; the run goes on there.
func TestRunTestInterrupted(t *testing.T) {
	const link = "http://127.0.0.1:1/#/runs/20261201-153045-a1b2c3"
	queued := evidence.Run{Info: evidence.Info{ID: "20261201-153045-a1b2c3", Status: evidence.Queued}}
	tests := []struct {
		name     string
		tester   *fakeTester
		wantCode int
		want     string
	}{
		{
			name:     "run in the runtime",
			tester:   &fakeTester{run: queued, link: link, err: context.Canceled},
			wantCode: ExitInterrupted,
			want: `{"ok":false,"link":"` + link + `",
				"error":{"code":"interrupted","message":"interrupted while waiting for run 20261201-153045-a1b2c3"},
				"next":"Run 20261201-153045-a1b2c3 is still running in the runtime; interrupting redpact test does not cancel it. See its result at ` + link + `."}`,
		},
		{
			name:     "error that lost the cancellation",
			tester:   &fakeTester{run: queued, link: link, err: codedErr{"internal"}},
			wantCode: ExitInterrupted,
			want: `{"ok":false,"link":"` + link + `",
				"error":{"code":"interrupted","message":"interrupted while waiting for run 20261201-153045-a1b2c3"},
				"next":"Run 20261201-153045-a1b2c3 is still running in the runtime; interrupting redpact test does not cancel it. See its result at ` + link + `."}`,
		},
		{
			name:     "before the runtime confirmed a run",
			tester:   &fakeTester{err: context.Canceled},
			wantCode: ExitInterrupted,
			want: `{"ok":false,
				"error":{"code":"interrupted","message":"interrupted before the runtime confirmed a run"},
				"next":"If a run had started, it goes on in the runtime: see it with ` + "`redpact open`" + `. Otherwise run ` + "`redpact test`" + ` again."}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			var stdout, stderr bytes.Buffer
			code := Run(ctx, []string{"test"}, Env{Stdout: &stdout, Stderr: &stderr, Tester: tt.tester})
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d", code, tt.wantCode)
			}
			var got, want any
			if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
			}
			if err := json.Unmarshal([]byte(tt.want), &want); err != nil {
				t.Fatalf("bad want JSON: %v", err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("stdout =\n%s\nwant\n%s", stdout.String(), tt.want)
			}
		})
	}
}

type fakeTester struct {
	run      evidence.Run
	link     string
	err      error
	progress func(func(evidence.Event))
	req      TestRequest
}

func (f *fakeTester) Test(_ context.Context, req TestRequest) (Tested, error) {
	f.req = req
	if f.progress != nil {
		f.progress(req.Progress)
	}
	return Tested{Run: f.run, Link: f.link}, f.err
}

type codedErr struct{ code string }

func (e codedErr) Error() string     { return "coded " + e.code }
func (e codedErr) ErrorCode() string { return e.code }

func TestServiceCommands(t *testing.T) {
	var served, opened int
	env := Env{
		Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{},
		Serve: func(context.Context) error { served++; return nil },
		Open:  func(context.Context) error { opened++; return errors.New("no browser") },
	}
	if code := Run(context.Background(), []string{"serve"}, env); code != ExitPassed || served != 1 {
		t.Fatalf("serve: exit %d, calls %d", code, served)
	}
	if code := Run(context.Background(), []string{"open"}, env); code != ExitEnv || opened != 1 {
		t.Fatalf("open: exit %d, calls %d; want exit 3 after the error", code, opened)
	}
	if code := Run(context.Background(), []string{"serve", "x"}, env); code != ExitInput {
		t.Fatalf("serve x: exit %d, want 2", code)
	}
}
