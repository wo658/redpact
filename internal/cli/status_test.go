package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/api"
)

type fakeStatus struct {
	answer api.StatusAnswer
	err    error
	asked  []string
}

func (f *fakeStatus) Status(_ context.Context, dir string) (api.StatusAnswer, error) {
	f.asked = append(f.asked, dir)
	return f.answer, f.err
}

// The runtime's answer is printed as it came, but for what it says on
// stderr; its error code sets the exit code.
func TestStatus(t *testing.T) {
	settings := &api.StatusSettings{Found: true, Valid: true, Tests: []string{"unit"}, Warnings: []string{}}
	tests := []struct {
		name       string
		answer     api.StatusOutput
		err        error
		wantCode   int
		want       string
		wantStderr string
		warning    string
	}{
		{
			name:   "valid settings and a report",
			answer: api.StatusOutput{OK: true, Worktree: "/repo", Settings: settings, Report: &api.StatusReport{State: "draft", Version: 1, ChangeRequests: []string{"x"}}, Next: &api.Next{Guide: "Make them."}},
			want: `{"ok":true,"worktree":"/repo","settings":{"found":true,"valid":true,"tests":["unit"],"warnings":[]},
				"report":{"state":"draft","version":1,"changeRequests":["x"]},"next":{"guide":"Make them."}}`,
		},
		{
			name:       "services that cannot be listed are told on stderr",
			answer:     api.StatusOutput{OK: true, Worktree: "/repo", Settings: settings, Next: &api.Next{Guide: "Run."}},
			warning:    "cannot list session services: engine hung",
			want:       `{"ok":true,"worktree":"/repo","settings":{"found":true,"valid":true,"tests":["unit"],"warnings":[]},"next":{"guide":"Run."}}`,
			wantStderr: "redpact: cannot list session services: engine hung\n",
		},
		{
			name:     "not set up",
			answer:   api.StatusOutput{Worktree: "/repo", Error: &api.Problem{Code: "not_setup", Message: "missing"}, Next: &api.Next{Guide: "Tell the user."}},
			wantCode: ExitInput,
			want:     `{"ok":false,"worktree":"/repo","error":{"code":"not_setup","message":"missing"},"next":{"guide":"Tell the user."}}`,
		},
		{
			name:     "invalid settings",
			answer:   api.StatusOutput{Error: &api.Problem{Code: "settings_invalid", Message: "bad key"}},
			wantCode: ExitInput,
			want:     `{"ok":false,"error":{"code":"settings_invalid","message":"bad key"}}`,
		},
		{
			name:     "outside a worktree",
			answer:   api.StatusOutput{Error: &api.Problem{Code: "no_worktree", Message: "not a git repository"}},
			wantCode: ExitInput,
			want:     `{"ok":false,"error":{"code":"no_worktree","message":"not a git repository"}}`,
		},
		{
			name:     "git cannot run",
			answer:   api.StatusOutput{Error: &api.Problem{Code: "git_missing", Message: "git cannot run"}},
			wantCode: ExitEnv,
			want:     `{"ok":false,"error":{"code":"git_missing","message":"git cannot run"}}`,
		},
		{
			name:     "the runtime failed",
			answer:   api.StatusOutput{Error: &api.Problem{Code: "internal", Message: "disk on fire"}},
			wantCode: ExitEnv,
			want:     `{"ok":false,"error":{"code":"internal","message":"disk on fire"}}`,
		},
		{
			name:     "a runtime that cannot be reached",
			err:      errors.New("cannot reach the runtime: connection refused"),
			wantCode: ExitEnv,
			want:     `{"ok":false,"error":{"code":"internal","message":"cannot reach the runtime: connection refused"}}`,
		},
		{
			name:     "a code status does not list",
			err:      codedError{code: "runtime_mismatch", message: "old runtime"},
			wantCode: ExitEnv,
			want:     `{"ok":false,"error":{"code":"internal","message":"old runtime"}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runtime := &fakeStatus{answer: api.StatusAnswer{StatusOutput: tt.answer, Warning: tt.warning}, err: tt.err}
			var stdout, stderr bytes.Buffer
			code := Run(context.Background(), []string{"status"}, Env{Dir: "/repo/sub", Stdout: &stdout, Stderr: &stderr, Status: runtime})
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}
			if !reflect.DeepEqual(runtime.asked, []string{"/repo/sub"}) {
				t.Fatalf("asked about %v, want /repo/sub", runtime.asked)
			}
			assertJSON(t, stdout.Bytes(), tt.want)
			if stderr.String() != tt.wantStderr {
				t.Fatalf("stderr = %q, want %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}

func TestStatusRejectsArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer
	runtime := &fakeStatus{}
	code := Run(context.Background(), []string{"status", "unit"}, Env{Stdout: &stdout, Stderr: &stderr, Status: runtime})
	if code != ExitInput || stdout.Len() != 0 || len(runtime.asked) != 0 {
		t.Fatalf("exit code = %d, stdout %q, asked %v; want %d and nothing", code, stdout.String(), runtime.asked, ExitInput)
	}
}

func TestStatusWithoutARuntime(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if exit := Run(context.Background(), []string{"status"}, Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr}); exit != ExitEnv {
		t.Fatalf("exit code = %d, want %d", exit, ExitEnv)
	}
}

func assertJSON(t *testing.T, got []byte, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, got)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("bad want JSON: %v", err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Fatalf("stdout =\n%s\nwant\n%s", got, want)
	}
}
