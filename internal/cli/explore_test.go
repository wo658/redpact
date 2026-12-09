package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/evidence"
)

func TestHelpListsExplore(t *testing.T) {
	var output bytes.Buffer
	Run(context.Background(), []string{"help"}, Env{Stdout: &output})
	if !strings.Contains(output.String(), "explore start") {
		t.Fatal("help must explain how to start recording exploratory HTTP requests")
	}
}

// fakeRecords answers as the runtime would and remembers what it was
// asked.
type fakeRecords struct {
	active bool
	// refuse answers every call but the state with this error.
	refuse *api.Problem
	// state answers the state request instead, when set.
	state *api.ExploreOutput
	err   error
	calls []string
	added []evidence.Exchange
}

func (f *fakeRecords) State(_ context.Context, dir string) (api.ExploreOutput, error) {
	f.calls = append(f.calls, "state "+dir)
	if f.state != nil {
		return *f.state, f.err
	}
	return api.ExploreOutput{OK: true, Active: &f.active}, f.err
}

func (f *fakeRecords) answer(call string) (api.ExploreOutput, error) {
	f.calls = append(f.calls, call)
	if f.refuse != nil {
		return api.ExploreOutput{Error: f.refuse}, nil
	}
	return api.ExploreOutput{OK: true}, nil
}

func (f *fakeRecords) Start(_ context.Context, dir, title string) (api.ExploreOutput, error) {
	return f.answer("start " + dir + " " + title)
}

func (f *fakeRecords) Add(_ context.Context, dir string, entry evidence.Exchange) (api.ExploreOutput, error) {
	f.added = append(f.added, entry)
	return f.answer("add " + dir)
}

func (f *fakeRecords) Finish(_ context.Context, dir, result, note string) (api.ExploreOutput, error) {
	return f.answer("finish " + dir + " " + result + " " + note)
}

func TestExplorerSendsTheRequestAndHandsOverTheRecord(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte("already waiting"))
	}))
	defer server.Close()
	ctx := context.Background()
	var out bytes.Buffer
	records := &fakeRecords{}
	e := Explorer{Records: records}
	if err := e.Run(ctx, "/wt", []string{"start", "waiting list"}, &out); err != nil {
		t.Fatal(err)
	}
	records.active = true
	for _, args := range [][]string{
		{"curl", "-X", "POST", "-H", "Authorization: Bearer tok", server.URL + "/wait?token=s3cret"},
		{"finish", "--result", "fail", "--note", "twice"},
	} {
		if err := e.Run(ctx, "/wt", args, &out); err != nil {
			t.Fatalf("explore %v: %v", args, err)
		}
	}
	want := []string{"state /wt", "start /wt waiting list", "state /wt", "add /wt", "state /wt", "finish /wt fail twice"}
	if strings.Join(records.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls = %q, want %q", records.calls, want)
	}
	if out.String() != "already waiting" {
		t.Fatalf("terminal %q, want the response body", out.String())
	}
	got := records.added[0]
	if got.Method != "POST" || got.Status != "409" || got.Path != "/wait" {
		t.Fatalf("request = %+v", got)
	}
	// Headers and query strings stay out of the record.
	if all := got.Path + got.Request + got.Response + got.Error; strings.Contains(all, "s3cret") || strings.Contains(all, "tok") {
		t.Fatalf("record holds a header or query: %+v", got)
	}
}

func TestExplorerRecordsAFailedRequest(t *testing.T) {
	records := &fakeRecords{active: true}
	err := Explorer{Records: records}.Run(context.Background(), "/wt", []string{"curl", "http://127.0.0.1:1/"}, io.Discard)
	if err == nil || errors.As(err, new(InputError)) {
		t.Fatalf("err = %v, want the request's own failure", err)
	}
	if len(records.added) != 1 || records.added[0].Method != "GET" {
		t.Fatalf("added = %+v, want the failed request kept", records.added)
	}
}

func TestExplorerRefuses(t *testing.T) {
	for _, tc := range []struct {
		name   string
		active bool
		args   []string
		want   string
	}{
		{name: "no subcommand", want: "expected explore start, curl or finish"},
		{name: "an unknown subcommand", args: []string{"stop"}, want: "expected explore start, curl or finish"},
		{name: "start twice", active: true, args: []string{"start", "two"}, want: "finish the active exploration first"},
		{name: "curl before start", args: []string{"curl", "http://127.0.0.1:1/"}, want: "start an exploration first"},
		{name: "finish before start", args: []string{"finish"}, want: "start an exploration first"},
		{name: "an option without its value", active: true, args: []string{"finish", "--note"}, want: "expected a value after --note"},
		{name: "an unknown option", active: true, args: []string{"finish", "--why", "x"}, want: "unknown option --why"},
		{name: "a curl argument it does not take", active: true, args: []string{"curl", "-o", "x", "http://127.0.0.1:1/"}, want: `unexpected curl argument "-o"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			records := &fakeRecords{active: tc.active}
			err := Explorer{Records: records}.Run(context.Background(), "/wt", tc.args, io.Discard)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("explore %v = %v, want %q", tc.args, err, tc.want)
			}
			// Each is a mistake in how explore was called, so it exits 2.
			if !errors.As(err, new(InputError)) {
				t.Fatalf("explore %v = %T, want an input error", tc.args, err)
			}
			for _, call := range records.calls {
				if !strings.HasPrefix(call, "state ") {
					t.Fatalf("changed the record: %q", records.calls)
				}
			}
		})
	}
}

// The runtime's refusals keep their message; only mistakes in the call
// exit 2.
func TestExplorerRuntimeAnswers(t *testing.T) {
	for _, tc := range []struct {
		name      string
		records   fakeRecords
		args      []string
		want      string
		wantInput bool
		// wantAsked is the change the runtime was asked for, if any must be.
		wantAsked string
	}{
		{
			name:    "outside a worktree",
			records: fakeRecords{state: &api.ExploreOutput{Error: &api.Problem{Code: "no_worktree", Message: "run redpact explore inside a git worktree: no"}}},
			args:    []string{"start", "one"}, want: "run redpact explore inside a git worktree: no", wantInput: true,
		},
		{
			name:    "start without a title",
			records: fakeRecords{refuse: &api.Problem{Code: "invalid_request", Message: "expected explore start <title>"}},
			args:    []string{"start", " "}, want: "expected explore start <title>", wantInput: true, wantAsked: "start /wt  ",
		},
		{
			name:    "a result that is not one",
			records: fakeRecords{active: true, refuse: &api.Problem{Code: "invalid_request", Message: "result must be pass, fail or observed"}},
			args:    []string{"finish", "--result", "maybe"}, want: "result must be pass, fail or observed", wantInput: true, wantAsked: "finish /wt maybe ",
		},
		{
			name:    "finished in between",
			records: fakeRecords{active: true, refuse: &api.Problem{Code: "not_active", Message: "start an exploration first"}},
			args:    []string{"finish"}, want: "start an exploration first", wantInput: true,
		},
		{
			name:    "before the first commit",
			records: fakeRecords{refuse: &api.Problem{Code: "internal", Message: "fatal: ambiguous argument 'HEAD'"}},
			args:    []string{"start", "one"}, want: "fatal: ambiguous argument 'HEAD'",
		},
		{
			name:    "no runtime",
			records: fakeRecords{err: errors.New("cannot reach the runtime: refused")},
			args:    []string{"start", "one"}, want: "cannot reach the runtime: refused",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := Explorer{Records: &tc.records}.Run(context.Background(), "/wt", tc.args, io.Discard)
			if err == nil || err.Error() != tc.want || errors.As(err, new(InputError)) != tc.wantInput {
				t.Fatalf("err = %v (%T), want %q (input %v)", err, err, tc.want, tc.wantInput)
			}
			// The runtime checks the title and result; the CLI does not
			// repeat it.
			if tc.wantAsked != "" && !slices.Contains(tc.records.calls, tc.wantAsked) {
				t.Fatalf("calls = %q, want %q", tc.records.calls, tc.wantAsked)
			}
		})
	}
}

// A request the agent can fix exits 2, like every other command's input
// problem; a request that ran and failed exits 1.
func TestExploreExitCodes(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{name: "recorded", want: ExitPassed},
		{name: "input", err: InputError{Err: errors.New("start an exploration first")}, want: ExitInput},
		{name: "request failed", err: errors.New("exit status 7"), want: ExitFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			explore := func(context.Context, string, []string, io.Writer) error { return tt.err }
			if got := Run(context.Background(), []string{"explore", "curl", "x"}, Env{Stdout: &stdout, Stderr: &stderr, Explore: explore}); got != tt.want {
				t.Fatalf("exit = %d, want %d", got, tt.want)
			}
			if tt.err != nil && !strings.Contains(stderr.String(), tt.err.Error()) {
				t.Fatalf("stderr = %q, want the error", stderr.String())
			}
		})
	}
}
