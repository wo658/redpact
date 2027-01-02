package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/runner"
)

func passedRun() evidence.Run {
	zero, dur := 0, int64(20)
	return evidence.Run{
		Info: evidence.Info{
			ID: "20261201-153045-a1b2c3", CheckoutID: "816fc349d3fa", Worktree: "/repo",
			Status: evidence.StatusFinished, Result: evidence.ResultPassed,
			Verdict:    evidence.Verdict{State: evidence.StateReady, Reasons: []evidence.Reason{}},
			StartedAt:  time.Date(2026, 12, 1, 15, 30, 45, 0, time.UTC),
			FinishedAt: time.Date(2026, 12, 1, 15, 31, 0, 0, time.UTC),
			Source:     &evidence.Source{Start: &evidence.SourceState{Commit: "abc"}, End: &evidence.SourceState{Commit: "abc"}},
		},
		Tests: []evidence.Test{{
			Name: "unit", Mode: "in-process", Command: "go test", Status: evidence.StatusFinished, Result: "passed", ExitCode: &zero, DurationMs: &dur,
		}},
	}
}

func TestTestRefusal(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "a coded error from the runtime",
			err:  &Error{Code: "settings_invalid", Message: "bad"},
			want: `{"ok":false,"error":{"code":"settings_invalid","message":"bad"}}`,
		},
		{
			name: "runtime mismatch",
			err:  &Error{Code: "runtime_mismatch", Message: "old runtime"},
			want: `{"ok":false,"error":{"code":"runtime_mismatch","message":"old runtime"}}`,
		},
		{
			name: "an API code test does not list",
			err:  &Error{Code: "shutting_down", Message: "closing"},
			want: `{"ok":false,"error":{"code":"internal","message":"closing"}}`,
		},
		{
			name: "unexpected",
			err:  errors.New("disk on fire"),
			want: `{"ok":false,"error":{"code":"internal","message":"disk on fire"}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sameJSON(t, TestRefusal(tt.err), tt.want)
		})
	}
}

func TestInterrupted(t *testing.T) {
	const link = "http://127.0.0.1:1/#/runs/20261201-153045-a1b2c3"
	tests := []struct {
		name  string
		runID string
		link  string
		want  string
	}{
		{
			name: "run in the runtime", runID: "20261201-153045-a1b2c3", link: link,
			want: `{"ok":false,"link":"` + link + `",
				"error":{"code":"interrupted","message":"interrupted while waiting for run 20261201-153045-a1b2c3"}}`,
		},
		{
			name: "before the runtime confirmed a run",
			want: `{"ok":false,
				"error":{"code":"interrupted","message":"interrupted before the runtime confirmed a run"}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sameJSON(t, Interrupted(tt.runID, tt.link), tt.want)
		})
	}
}

// The runtime checks the settings and names only the variables the
// selected tests pass through, so the CLI sends no more.
func TestPlanTestsRoute(t *testing.T) {
	unit := config.Def{Name: "unit", Env: config.Env{Passthrough: []string{"DATABASE_URL", "NPM_TOKEN"}}}
	lint := config.Def{Name: "lint", Env: config.Env{Passthrough: []string{"NPM_TOKEN"}}}
	tests := []struct {
		name    string
		id      string
		body    string
		plan    runner.Plan
		planErr error
		want    int
		wantOut string
		wantReq *runner.Request
	}{
		{
			name: "passthrough of every selected test", body: `{"names":["unit","lint"],"scope":"change"}`,
			plan: runner.Plan{Tests: []config.Def{unit, lint}}, want: 200,
			wantOut: `{"passthrough":["DATABASE_URL","NPM_TOKEN"]}`,
			wantReq: &runner.Request{Dir: "/wt/a", Names: []string{"unit", "lint"}, Scope: config.ScopeChange},
		},
		{name: "no passthrough", body: `{"scope":"full"}`, plan: runner.Plan{Tests: []config.Def{{Name: "vet"}}}, want: 200, wantOut: `{"passthrough":[]}`, wantReq: &runner.Request{Dir: "/wt/a", Scope: config.ScopeFull}},
		{
			name: "not set up", body: `{"scope":"change"}`, planErr: &runner.Error{Code: runner.NotSetup, Err: errors.New("no settings")}, want: 422,
			wantOut: `{"passthrough":null,"refused":{"ok":false,"error":{"code":"not_setup","message":"no settings"}}}`,
		},
		{
			name: "git cannot run", body: `{}`, planErr: &runner.Error{Code: runner.GitMissing, Err: errors.New("git cannot run")}, want: 503,
			wantOut: `{"passthrough":null,"refused":{"ok":false,"error":{"code":"git_missing","message":"git cannot run"}}}`,
		},
		{name: "bad json", body: `{`, want: 400, wantOut: `{"error":{"code":"invalid_request","message":"unexpected EOF"}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			s.worktrees.plan, s.worktrees.planErr = tt.plan, tt.planErr
			id := tt.id
			if id == "" {
				id = "aaaaaaaaaaaa"
			}
			resp := s.do(t, http.MethodPost, "/api/v1/checkouts/"+id+":planTests", tt.body, nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.want {
				t.Fatalf("status %d, want %d: %s", resp.StatusCode, tt.want, body)
			}
			var got any
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatal(err)
			}
			sameJSON(t, got, tt.wantOut)
			if tt.wantReq != nil && !reflect.DeepEqual(s.worktrees.planned, []runner.Request{*tt.wantReq}) {
				t.Fatalf("planned %+v, want %+v", s.worktrees.planned, *tt.wantReq)
			}
		})
	}
}

// The runtime writes the whole answer for a run, with the run's page on
// this runtime.
func TestRunAnswerRoute(t *testing.T) {
	s := newServer(t, nil)
	run := passedRun()
	run.ID, run.Worktree, run.Scope = "r1", "/wt/a", config.ScopeFull
	s.runs.run = &run
	resp := s.do(t, http.MethodGet, "/api/v1/runs/r1/testOutput", "", nil)
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	var got any
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(TestAnswer(run, s.URL+"/#/runs/r1"))
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, got, string(want))
	if resp := s.do(t, http.MethodGet, "/api/v1/runs/missing/testOutput", "", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing run: status %d, want 404", resp.StatusCode)
	}
}

// noWorktree finds no worktree anywhere.
type noWorktree struct{}

func (noWorktree) Repo(context.Context, string) (string, error) {
	return "", errors.New("not a git repository")
}

func (noWorktree) Root(context.Context, string) (string, error) {
	return "", errors.New("not a git repository")
}

// Without a runtime, the tests run here and the answer is the runtime's.
func TestLocalTesterRefuses(t *testing.T) {
	l := LocalTester{Recorder: runner.Recorder{Runner: runner.Tester{Worktree: noWorktree{}}}}
	out, err := l.Test(context.Background(), TestRequest{Dir: "/tmp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Error == nil || out.Error.Code != "no_worktree" {
		t.Fatalf("answer = %+v, want no_worktree", out)
	}
}

func TestClientTest(t *testing.T) {
	home := t.TempDir()
	rt := startRuntime(t, home, "v1")
	rt.events = []evidence.Event{
		{Type: evidence.RunQueued, RunID: "r1"},
		{Type: evidence.TestLog, RunID: "r1", Text: "hello\n"},
		{Type: evidence.RunFinished, RunID: "r1", Result: "passed"},
	}
	rt.run = evidence.Run{Info: evidence.Info{ID: "r1", Status: evidence.StatusFinished, Result: evidence.ResultPassed, Scope: config.ScopeChange}}
	rt.passthrough = []string{"DATABASE_URL"}
	client, err := Connector{Home: home, Version: "v1"}.Connect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var seen []evidence.EventType
	environ := []string{"PATH=/bin", "DATABASE_URL=postgres://db", "GITHUB_TOKEN=secret", "UNLISTED=x"}
	out, err := client.Test(context.Background(), TestRequest{Dir: "/wt", Names: []string{"unit"}, Scope: config.ScopeChange}, environ, func(e evidence.Event) {
		seen = append(seen, e.Type)
	})
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	want, _ := json.Marshal(TestAnswer(rt.run, "LINK"))
	sameJSON(t, out, string(want))
	if want := []evidence.EventType{evidence.RunQueued, evidence.TestLog, evidence.RunFinished}; !reflect.DeepEqual(seen, want) {
		t.Fatalf("events = %v, want %v", seen, want)
	}
	if want := (TestRequest{Dir: "/wt", Names: []string{"unit"}, Scope: config.ScopeChange}); !reflect.DeepEqual(rt.planned, want) {
		t.Fatalf("planned %+v, want %+v", rt.planned, want)
	}
	// Only the variables the plan names, and those every test gets, leave
	// this process.
	want2 := map[string]any{"checkout": "wt", "names": []any{"unit"}, "scope": "change", "env": []any{"PATH=/bin", "DATABASE_URL=postgres://db"}}
	if !reflect.DeepEqual(rt.posted, want2) {
		t.Fatalf("posted %v, want %v: the checkout, names, scope and only the listed env", rt.posted, want2)
	}
	if got := client.Link("r1"); got != "http://"+client.Addr+"/#/runs/r1" {
		t.Fatalf("Link = %q", got)
	}
}

func TestClientTestRefusals(t *testing.T) {
	home := t.TempDir()
	rt := startRuntime(t, home, "v1")
	client, err := Connector{Home: home, Version: "v1"}.Connect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		dir  string
		want string
	}{
		{
			name: "a folder outside a repository", dir: "/tmp",
			want: `{"ok":false,"error":{"code":"no_worktree","message":"no git repository at /tmp"}}`,
		},
		{
			name: "a git that cannot run", dir: "/nogit",
			want: `{"ok":false,"error":{"code":"git_missing","message":"git cannot run"}}`,
		},
		{name: "the plan is refused", dir: "/unset", want: `{"ok":false,"error":{"code":"not_setup","message":"no settings"}}`},
		{
			name: "the settings broke after the plan", dir: "/bad",
			want: `{"ok":false,"error":{"code":"settings_invalid","message":"bad settings"}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt.posted = nil
			out, err := client.Test(context.Background(), TestRequest{Dir: tt.dir, Scope: config.ScopeChange}, []string{"SECRET=s"}, nil)
			if err != nil {
				t.Fatalf("Test: %v", err)
			}
			sameJSON(t, out, tt.want)
			if tt.dir != "/bad" && rt.posted != nil {
				t.Fatalf("a refusal still started a run: %v", rt.posted)
			}
		})
	}
}

func TestClientTestFallsBackToPolling(t *testing.T) {
	home := t.TempDir()
	rt := startRuntime(t, home, "v1")
	// The stream never says run.finished, but the run is done.
	rt.events = []evidence.Event{{Type: evidence.RunQueued, RunID: "r1"}}
	rt.run = evidence.Run{Info: evidence.Info{ID: "r1", Status: evidence.StatusFinished}}
	client, _ := Connector{Home: home, Version: "v1"}.Connect(context.Background())
	client.Poll = 10 * time.Millisecond
	out, err := client.Test(context.Background(), TestRequest{Dir: "/wt", Scope: config.ScopeChange}, nil, func(evidence.Event) {})
	if err != nil || out.Info == nil || out.Status != evidence.StatusFinished {
		t.Fatalf("Test = %+v, %v; want the finished run", out, err)
	}
}

// Ctrl-C after the run was queued stops waiting; the answer points at the
// run, which goes on in the runtime.
func TestClientTestInterrupted(t *testing.T) {
	home := t.TempDir()
	rt := startRuntime(t, home, "v1")
	rt.events = []evidence.Event{{Type: evidence.RunQueued, RunID: "r1"}}
	rt.run = evidence.Run{Info: evidence.Info{ID: "r1", Status: evidence.StatusRunning}}
	client, _ := Connector{Home: home, Version: "v1"}.Connect(context.Background())
	ctx, cancel := context.WithCancel(context.Background())
	out, err := client.Test(ctx, TestRequest{Dir: "/wt", Scope: config.ScopeChange}, nil, func(e evidence.Event) {
		if e.Type == evidence.RunQueued {
			cancel()
		}
	})
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	if want := Interrupted("r1", client.Link("r1")); !reflect.DeepEqual(out, want) {
		t.Fatalf("answer = %+v, want %+v", out, want)
	}
}
