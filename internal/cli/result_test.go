package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/api"
)

type fakeReporter struct {
	answer api.ResultOutput
	err    error
	req    api.ResultRequest
	n      int
}

func (f *fakeReporter) Result(_ context.Context, req api.ResultRequest) (api.ResultOutput, error) {
	f.req = req
	f.n++
	return f.answer, f.err
}

type codedError struct{ code, message string }

func (e codedError) Error() string     { return e.message }
func (e codedError) ErrorCode() string { return e.code }

func TestResultRequest(t *testing.T) {
	files := map[string]string{"/repo/sub/notes.md": "from a file\n", "/abs/notes.md": "absolute\n", "/repo/sub/report.html": "<h1>Done</h1>\n"}
	tests := []struct {
		name     string
		args     []string
		want     api.ResultRequest
		wantCode int
	}{
		{name: "read only", args: nil, want: api.ResultRequest{Dir: "/repo/sub"}},
		{name: "summary text", args: []string{"--summary", "what and why"}, want: api.ResultRequest{Dir: "/repo/sub", Submit: true, Summary: "what and why"}},
		{name: "summary with an equals sign", args: []string{"--summary=what and why"}, want: api.ResultRequest{Dir: "/repo/sub", Submit: true, Summary: "what and why"}},
		{name: "an empty summary is the runtime's to refuse", args: []string{"--summary", ""}, want: api.ResultRequest{Dir: "/repo/sub", Submit: true}},
		{name: "summary file, relative to the folder", args: []string{"--summary-file", "notes.md"}, want: api.ResultRequest{Dir: "/repo/sub", Submit: true, Summary: "from a file\n", File: "notes.md"}},
		{name: "summary file, absolute", args: []string{"--summary-file=/abs/notes.md"}, want: api.ResultRequest{Dir: "/repo/sub", Submit: true, Summary: "absolute\n", File: "notes.md"}},
		{name: "html file", args: []string{"--summary-file", "report.html"}, want: api.ResultRequest{Dir: "/repo/sub", Submit: true, Summary: "<h1>Done</h1>\n", File: "report.html"}},
		{name: "summary file that cannot be read is the runtime's to refuse", args: []string{"--summary-file", "missing.md"}, want: api.ResultRequest{Dir: "/repo/sub", Submit: true, File: "missing.md", FileError: "file does not exist"}},
		{name: "both flags", args: []string{"--summary", "s", "--summary-file", "notes.md"}, wantCode: ExitInput},
		{name: "a flag without its value", args: []string{"--summary"}, wantCode: ExitInput},
		{name: "an unknown flag", args: []string{"--approve"}, wantCode: ExitInput},
		{name: "an argument", args: []string{"notes.md"}, wantCode: ExitInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reporter := &fakeReporter{answer: api.ResultOutput{OK: true}}
			var stdout, stderr bytes.Buffer
			env := Env{Dir: "/repo/sub", Stdout: &stdout, Stderr: &stderr, Reporter: reporter, ReadFile: func(path string) ([]byte, error) {
				data, ok := files[path]
				if !ok {
					return nil, fs.ErrNotExist
				}
				return []byte(data), nil
			}}
			code := Run(context.Background(), append([]string{"result"}, tt.args...), env)
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}
			if tt.wantCode == ExitPassed {
				if reporter.req != tt.want {
					t.Fatalf("request = %+v, want %+v", reporter.req, tt.want)
				}
				return
			}
			if reporter.n != 0 {
				t.Fatalf("the runtime was asked %+v, want no request", reporter.req)
			}
			if stdout.Len() != 0 || !strings.Contains(stderr.String(), "redpact result") {
				t.Fatalf("stdout %q, stderr %q; want only a usage error", stdout.String(), stderr.String())
			}
		})
	}
}

// A summary file that cannot be read is read here, where the file is, but
// the runtime refuses it, the way it tells other bad summaries.
func TestResultUnreadableSummaryFile(t *testing.T) {
	refused := api.ResultOutput{Error: &api.Problem{Code: "invalid_request", Message: "cannot read the summary file: file does not exist"}, Next: &api.Next{Guide: "Write it."}}
	reporter := &fakeReporter{answer: refused}
	var stdout, stderr bytes.Buffer
	env := Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Reporter: reporter, ReadFile: func(string) ([]byte, error) { return nil, fs.ErrNotExist }}
	if code := Run(context.Background(), []string{"result", "--summary-file", "notes.md"}, env); code != ExitInput {
		t.Fatalf("exit code = %d, want %d", code, ExitInput)
	}
	if want := (api.ResultRequest{Dir: "/repo", File: "notes.md", FileError: "file does not exist", Submit: true}); reporter.req != want {
		t.Fatalf("request = %+v, want %+v", reporter.req, want)
	}
	assertJSON(t, stdout.Bytes(), `{"ok": false, "error": {"code": "invalid_request", "message": "cannot read the summary file: file does not exist"}, "next":{"guide":"Write it."}}`)
}

// The runtime's answer is printed as it came; its error code sets the
// exit code.
func TestResultPrintsTheAnswer(t *testing.T) {
	// The report arrives as JSON, so the test builds it from JSON too.
	var reported api.ResultOutput
	if err := json.Unmarshal([]byte(`{"ok":true,"id":"816fc349d3fa","checkoutId":"816fc349d3fa","state":"review","changeRequests":[],"versions":[],"next":{"guide":"Work report"},"link":"LINK"}`), &reported); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		answer   api.ResultOutput
		wantCode int
	}{
		{name: "a report", answer: reported, wantCode: ExitPassed},
		{name: "no run yet", answer: api.ResultOutput{Error: &api.Problem{Code: "not_tested", Message: "no run"}, Next: &api.Next{Guide: "Run `redpact test` first."}}, wantCode: ExitInput},
		{name: "a refused summary", answer: api.ResultOutput{Error: &api.Problem{Code: "invalid_request", Message: "the summary is empty"}, Next: &api.Next{Guide: "Write it."}}, wantCode: ExitInput},
		{name: "changes not committed", answer: api.ResultOutput{Error: &api.Problem{Code: "uncommitted", Message: "commit"}}, wantCode: ExitInput},
		{name: "outside a worktree", answer: api.ResultOutput{Error: &api.Problem{Code: "no_worktree", Message: "not a git repository"}}, wantCode: ExitInput},
		{name: "git cannot run", answer: api.ResultOutput{Error: &api.Problem{Code: "git_missing", Message: "git cannot run"}}, wantCode: ExitEnv},
		{name: "the runtime failed", answer: api.ResultOutput{Error: &api.Problem{Code: "internal", Message: "disk on fire"}}, wantCode: ExitEnv},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exit := Run(context.Background(), []string{"result"}, Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Reporter: &fakeReporter{answer: tt.answer}})
			if exit != tt.wantCode {
				t.Fatalf("exit code = %d, want %d", exit, tt.wantCode)
			}
			want, err := json.Marshal(tt.answer)
			if err != nil {
				t.Fatal(err)
			}
			assertJSON(t, stdout.Bytes(), string(want))
		})
	}
}

// A runtime that cannot be reached or started is an error answer too.
func TestResultWithoutARuntime(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode int
		want     string
	}{
		{name: "the runtime could not be replaced", err: codedError{code: "runtime_mismatch", message: "old runtime"}, wantCode: ExitEnv, want: `{"ok":false,"error":{"code":"runtime_mismatch","message":"old runtime"}}`},
		{name: "a code result does not list", err: codedError{code: "shutting_down", message: "the runtime is shutting down"}, wantCode: ExitEnv, want: `{"ok":false,"error":{"code":"internal","message":"the runtime is shutting down"}}`},
		{name: "no data folder", err: errors.New("no data folder"), wantCode: ExitEnv, want: `{"ok":false,"error":{"code":"internal","message":"no data folder"}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exit := Run(context.Background(), []string{"result"}, Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Reporter: &fakeReporter{err: tt.err}})
			if exit != tt.wantCode {
				t.Fatalf("exit code = %d, want %d", exit, tt.wantCode)
			}
			assertJSON(t, stdout.Bytes(), tt.want)
		})
	}
}

func TestResultInterrupted(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stdout, stderr bytes.Buffer
	exit := Run(ctx, []string{"result"}, Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Reporter: &fakeReporter{err: context.Canceled}})
	if exit != ExitInterrupted {
		t.Fatalf("exit code = %d, want %d", exit, ExitInterrupted)
	}
	assertJSON(t, stdout.Bytes(), `{"ok":false,"error":{"code":"interrupted","message":"interrupted while waiting for the runtime"},"next":{"guide":"Error codes"}}`)
}

func TestResultWithoutAReporter(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if exit := Run(context.Background(), []string{"result"}, Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr}); exit != ExitEnv {
		t.Fatalf("exit code = %d, want %d", exit, ExitEnv)
	}
}
