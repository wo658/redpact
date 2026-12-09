package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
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
		{name: "schema command", args: []string{"schme"}, want: "schema"},
		{name: "schema name", args: []string{"schema", "settigns"}, want: "settings"},
		{name: "a second schema name", args: []string{"schema", "settings", "stack"}},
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
		{args: []string{"test"}, wantScope: config.ScopeChange},
		{args: []string{"test", "--full"}, wantScope: config.ScopeFull},
		{args: []string{"test", "unit", "integration"}, wantNames: []string{"unit", "integration"}, wantScope: config.ScopeChange},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			tester := &fakeTester{answer: passed()}
			var stdout, stderr bytes.Buffer
			Run(context.Background(), tt.args, Env{Dir: "/repo/sub", Stdout: &stdout, Stderr: &stderr, Tester: tester})
			want := api.TestRequest{Dir: "/repo/sub", Names: tt.wantNames, Scope: tt.wantScope}
			if !reflect.DeepEqual(tester.req, want) {
				t.Fatalf("request = %+v, want %+v", tester.req, want)
			}
		})
	}
}

func TestRunTestLogsProgressToStderr(t *testing.T) {
	tester := &fakeTester{
		answer: passed(),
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

// The answer is printed as it came; whether the run passed, or its error
// code, sets the exit code.
func TestRunTestPrintsTheAnswer(t *testing.T) {
	failed := passed()
	failedInfo := *failed.Info
	failedInfo.Result = evidence.ResultFailed
	failed.Info = &failedInfo
	running := passed()
	runningInfo := *running.Info
	runningInfo.Status = evidence.StatusRunning
	running.Info = &runningInfo
	tests := []struct {
		name     string
		answer   api.TestOutput
		wantCode int
	}{
		{name: "passed", answer: passed(), wantCode: ExitPassed},
		{name: "failed", answer: failed, wantCode: ExitFailed},
		{name: "not finished", answer: running, wantCode: ExitFailed},
		{name: "not set up", answer: api.TestOutput{Error: &api.Problem{Code: "not_setup", Message: "no settings"}, Next: "Tell the user."}, wantCode: ExitInput},
		{name: "no such test", answer: api.TestOutput{Error: &api.Problem{Code: "no_tests_matched", Message: "nope"}}, wantCode: ExitInput},
		{name: "git cannot run", answer: api.TestOutput{Error: &api.Problem{Code: "git_missing", Message: "git cannot run"}}, wantCode: ExitEnv},
		{name: "the runtime failed", answer: api.TestOutput{Error: &api.Problem{Code: "internal", Message: "disk on fire"}}, wantCode: ExitEnv},
		{name: "interrupted", answer: api.Interrupted("r1", "LINK"), wantCode: ExitInterrupted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(context.Background(), []string{"test"}, Env{Stdout: &stdout, Stderr: &stderr, Tester: &fakeTester{answer: tt.answer}})
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d", code, tt.wantCode)
			}
			want, err := json.Marshal(tt.answer)
			if err != nil {
				t.Fatal(err)
			}
			assertJSON(t, stdout.Bytes(), string(want))
		})
	}
}

// A tester that gives no answer, such as a runtime that cannot be reached
// or a Ctrl-C before the runtime confirmed a run, still prints one.
func TestRunTestWithoutAnAnswer(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name     string
		ctx      context.Context
		err      error
		wantCode int
		want     api.TestOutput
	}{
		{name: "unreachable", ctx: context.Background(), err: errors.New("cannot reach the runtime"), wantCode: ExitEnv, want: api.TestRefusal(errors.New("cannot reach the runtime"))},
		{name: "a coded error", ctx: context.Background(), err: codedError{code: "runtime_mismatch", message: "old"}, wantCode: ExitEnv, want: api.TestRefusal(codedError{code: "runtime_mismatch", message: "old"})},
		{name: "interrupted", ctx: canceled, err: context.Canceled, wantCode: ExitInterrupted, want: api.Interrupted("", "")},
		{name: "an error that lost the cancellation", ctx: canceled, err: errors.New("cannot reach the runtime"), wantCode: ExitInterrupted, want: api.Interrupted("", "")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tt.ctx, []string{"test"}, Env{Stdout: &stdout, Stderr: &stderr, Tester: &fakeTester{err: tt.err}})
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d", code, tt.wantCode)
			}
			want, err := json.Marshal(tt.want)
			if err != nil {
				t.Fatal(err)
			}
			assertJSON(t, stdout.Bytes(), string(want))
		})
	}
}

func passed() api.TestOutput {
	return api.TestOutput{
		OK:    true,
		Info:  &evidence.Info{ID: "r1", Worktree: "/repo", Status: evidence.StatusFinished, Result: evidence.ResultPassed, Verdict: evidence.Verdict{State: evidence.StateReady, Reasons: []evidence.Reason{}}},
		Tests: []evidence.Test{{Name: "unit", Mode: "in-process", Command: "go test", Status: evidence.StatusFinished, Result: "passed"}},
		Next:  "Keep working.",
		Link:  "LINK",
	}
}

type fakeTester struct {
	answer   api.TestOutput
	err      error
	progress func(func(evidence.Event))
	req      api.TestRequest
}

func (f *fakeTester) Test(_ context.Context, req api.TestRequest, progress func(evidence.Event)) (api.TestOutput, error) {
	f.req = req
	if f.progress != nil {
		f.progress(progress)
	}
	return f.answer, f.err
}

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
