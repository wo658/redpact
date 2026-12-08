package cli

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/runner"
)

type fakeStatus struct {
	answer api.StatusAnswer
	err    error
	asked  []api.StatusRequest
}

func (f *fakeStatus) Status(_ context.Context, req api.StatusRequest) (api.StatusAnswer, error) {
	f.asked = append(f.asked, req)
	return f.answer, f.err
}

// Status shows the report the runtime keeps; open change requests come
// first in next.
func TestStatusReport(t *testing.T) {
	valid := runner.Loaded{Root: "/repo", Settings: config.Settings{Tests: map[string]config.Def{"unit": {}}}}
	settings := `"settings":{"found":true,"valid":true,"tests":["unit"],"warnings":[]}`
	tests := []struct {
		name       string
		loaded     runner.Loaded
		err        error
		runtime    *fakeStatus
		wantCode   int
		want       string
		wantStderr string
		wantAsked  []api.StatusRequest
	}{
		{
			name:      "no report stored",
			loaded:    valid,
			runtime:   &fakeStatus{answer: api.StatusAnswer{OK: true}},
			want:      `{"ok":true,"worktree":"/repo",` + settings + `,"next":"Run ` + "`redpact test`" + ` to run the tests your changes touch."}`,
			wantAsked: []api.StatusRequest{{Dir: "/repo"}},
		},
		{
			name:    "a report in review",
			loaded:  valid,
			runtime: &fakeStatus{answer: api.StatusAnswer{OK: true, Report: &api.StatusReport{State: report.Review, Version: 2, ChangeRequests: []string{}}}},
			want: `{"ok":true,"worktree":"/repo",` + settings + `,"report":{"state":"review","version":2,"changeRequests":[]},
				"next":"Run ` + "`redpact test`" + ` to run the tests your changes touch."}`,
			wantAsked: []api.StatusRequest{{Dir: "/repo"}},
		},
		{
			name:    "open change requests",
			loaded:  valid,
			runtime: &fakeStatus{answer: api.StatusAnswer{OK: true, Report: &api.StatusReport{State: report.Draft, Version: 1, ChangeRequests: []string{"rename it", "add a test"}}}},
			want: `{"ok":true,"worktree":"/repo",` + settings + `,"report":{"state":"draft","version":1,"changeRequests":["rename it","add a test"]},
				"next":"A person asked for changes: \"rename it\"; \"add a test\". Make them, then run ` + "`redpact test --full`" + ` and submit a new summary with ` + "`redpact result --summary-file <file>`" + `. Write the report as one HTML page that helps a person understand the work, made as ` + "`redpact guide report`" + ` says."}`,
			wantAsked: []api.StatusRequest{{Dir: "/repo"}},
		},
		{
			name:     "change requests come before a settings problem",
			loaded:   runner.Loaded{Root: "/repo"},
			err:      &runner.Error{Code: runner.SettingsInvalid, Err: errors.New("bad key")},
			runtime:  &fakeStatus{answer: api.StatusAnswer{OK: true, Report: &api.StatusReport{State: report.Draft, Version: 1, ChangeRequests: []string{"rename it"}}}},
			wantCode: ExitInput,
			want: `{"ok":false,"worktree":"/repo","settings":{"found":true,"valid":false,"tests":[],"warnings":[]},
				"report":{"state":"draft","version":1,"changeRequests":["rename it"]},
				"error":{"code":"settings_invalid","message":"bad key"},
				"next":"A person asked for changes: \"rename it\". Fix .redpact/settings.json as error.message says, then run ` + "`redpact status`" + ` again."}`,
			wantAsked: []api.StatusRequest{{Dir: "/repo"}},
		},
		{
			name:     "a worktree not set up never starts the runtime",
			loaded:   runner.Loaded{Root: "/repo"},
			err:      &runner.Error{Code: runner.NotSetup, Err: errors.New("missing")},
			runtime:  &fakeStatus{err: errors.New("must not be asked")},
			wantCode: ExitInput,
			want: `{"ok":false,"worktree":"/repo","settings":{"found":false,"valid":false,"tests":[],"warnings":[]},
				"error":{"code":"not_setup","message":"missing"},
				"next":"Redpact is not set up here. Tell the user; set it up only if they ask, as ` + "`redpact guide setup`" + ` describes."}`,
		},
		{
			name:     "a folder outside a worktree never starts the runtime",
			err:      &runner.Error{Code: runner.NoWorktree, Err: errors.New("not a git repository")},
			runtime:  &fakeStatus{err: errors.New("must not be asked")},
			wantCode: ExitInput,
			want:     `{"ok":false,"error":{"code":"no_worktree","message":"not a git repository"},"next":"Run redpact inside a git worktree."}`,
		},
		{
			name:    "a runtime that cannot be reached leaves the settings standing",
			loaded:  valid,
			runtime: &fakeStatus{err: errors.New("connection refused")},
			want: `{"ok":true,"worktree":"/repo",` + settings + `,
				"next":"The Redpact runtime could not tell this worktree's work report or session services (see stderr), so none are shown. Run ` + "`redpact test`" + ` to run the tests your changes touch."}`,
			wantStderr: "redpact: cannot read the work report and session services from the runtime: connection refused\n",
			wantAsked:  []api.StatusRequest{{Dir: "/repo"}},
		},
		{
			name:    "a refusal from the runtime is one too",
			loaded:  valid,
			runtime: &fakeStatus{answer: api.StatusAnswer{Error: &api.Problem{Code: "invalid_request", Message: "dir must be an absolute path"}}},
			want: `{"ok":true,"worktree":"/repo",` + settings + `,
				"next":"The Redpact runtime could not tell this worktree's work report or session services (see stderr), so none are shown. Run ` + "`redpact test`" + ` to run the tests your changes touch."}`,
			wantStderr: "redpact: cannot read the work report and session services from the runtime: dir must be an absolute path\n",
			wantAsked:  []api.StatusRequest{{Dir: "/repo"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			env := Env{Dir: "/repo/sub", Stdout: &stdout, Stderr: &stderr, Settings: &fakeSettings{loaded: tt.loaded, err: tt.err}, Status: tt.runtime}
			if code := Run(context.Background(), []string{"status"}, env); code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}
			assertJSON(t, stdout.Bytes(), tt.want)
			if stderr.String() != tt.wantStderr {
				t.Fatalf("stderr = %q, want %q", stderr.String(), tt.wantStderr)
			}
			if !reflect.DeepEqual(tt.runtime.asked, tt.wantAsked) {
				t.Fatalf("asked the runtime %+v, want %+v", tt.runtime.asked, tt.wantAsked)
			}
		})
	}
}

// Only settings that keep a workspace past a run have session services, so
// only they ask for them.
func TestStatusServices(t *testing.T) {
	tests := []struct {
		name       string
		workspace  *config.Workspace
		answer     api.StatusAnswer
		want       string
		wantStderr string
		wantAsked  api.StatusRequest
	}{
		{
			name:      "no workspace",
			answer:    api.StatusAnswer{OK: true},
			want:      `{"ok":true,"worktree":"/repo","settings":{"found":true,"valid":true,"tests":["unit"],"warnings":[]},"next":"Run ` + "`redpact test`" + ` to run the tests your changes touch."}`,
			wantAsked: api.StatusRequest{Dir: "/repo"},
		},
		{
			name:      "a workspace kept for the run only",
			workspace: &config.Workspace{Keep: config.KeepRun},
			answer:    api.StatusAnswer{OK: true},
			want:      `{"ok":true,"worktree":"/repo","settings":{"found":true,"valid":true,"tests":["unit"],"warnings":[]},"next":"Run ` + "`redpact test`" + ` to run the tests your changes touch."}`,
			wantAsked: api.StatusRequest{Dir: "/repo"},
		},
		{
			name:      "a workspace kept for the session",
			workspace: &config.Workspace{Keep: config.KeepSession},
			answer:    api.StatusAnswer{OK: true, Services: map[string]map[int]string{"db": {5432: "127.0.0.1:49153"}}},
			want: `{"ok":true,"worktree":"/repo","settings":{"found":true,"valid":true,"tests":["unit"],"warnings":[]},
				"services":{"db":{"5432":"127.0.0.1:49153"}},"next":"Run ` + "`redpact test`" + ` to run the tests your changes touch."}`,
			wantAsked: api.StatusRequest{Dir: "/repo", Services: true},
		},
		{
			name:       "services that cannot be listed",
			workspace:  &config.Workspace{Keep: config.KeepSession},
			answer:     api.StatusAnswer{OK: true, ServicesError: "engine hung"},
			want:       `{"ok":true,"worktree":"/repo","settings":{"found":true,"valid":true,"tests":["unit"],"warnings":[]},"next":"Run ` + "`redpact test`" + ` to run the tests your changes touch."}`,
			wantStderr: "redpact: cannot list session services: engine hung\n",
			wantAsked:  api.StatusRequest{Dir: "/repo", Services: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runtime := &fakeStatus{answer: tt.answer}
			loaded := runner.Loaded{Root: "/repo", Settings: config.Settings{Tests: map[string]config.Def{"unit": {}}, Workspace: tt.workspace}}
			var stdout, stderr bytes.Buffer
			env := Env{Dir: "/repo", Stdout: &stdout, Stderr: &stderr, Settings: &fakeSettings{loaded: loaded}, Status: runtime}
			if code := Run(context.Background(), []string{"status"}, env); code != ExitPassed {
				t.Fatalf("exit code = %d (stderr %q)", code, stderr.String())
			}
			assertJSON(t, stdout.Bytes(), tt.want)
			if stderr.String() != tt.wantStderr {
				t.Fatalf("stderr = %q, want %q", stderr.String(), tt.wantStderr)
			}
			if len(runtime.asked) != 1 || runtime.asked[0] != tt.wantAsked {
				t.Fatalf("asked the runtime %+v, want %+v", runtime.asked, tt.wantAsked)
			}
		})
	}
}
