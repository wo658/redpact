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

func TestTestAnswer(t *testing.T) {
	one, dur := 1, int64(20)
	conflicted := passedRun()
	conflicted.Verdict = evidence.Verdict{State: evidence.StateBlocked, Reasons: []evidence.Reason{evidence.ReasonConflict}}
	conflicted.Base = &evidence.BaseRef{Branch: "main", Commit: "b1"}
	conflicted.Conflicts = []string{"a.txt", "dir/b.txt"}
	tests := []struct {
		name string
		run  evidence.Run
		link string
		want string
	}{
		{
			name: "passed",
			run:  passedRun(),
			link: "http://127.0.0.1:1/#/runs/20261201-153045-a1b2c3",
			want: `{"ok":true,"link":"http://127.0.0.1:1/#/runs/20261201-153045-a1b2c3","id":"20261201-153045-a1b2c3","checkoutId":"816fc349d3fa","worktree":"/repo","status":"finished","result":"passed",
				"verdict":{"state":"ready","reasons":[]},"startedAt":"2026-12-01T15:30:45Z","finishedAt":"2026-12-01T15:31:00Z",
				"source":{"start":{"commit":"abc","changes":""},"end":{"commit":"abc","changes":""}},
				"tests":[{"name":"unit","mode":"in-process","command":"go test","status":"finished","result":"passed","exitCode":0,"durationMs":20}]}`,
		},
		{
			name: "failed",
			run: evidence.Run{
				Info: evidence.Info{
					Worktree: "/repo", Status: evidence.StatusFinished, Result: evidence.ResultFailed,
					Verdict:  evidence.Verdict{State: evidence.StateUnverified, Reasons: []evidence.Reason{evidence.ReasonNotCompared}},
					Warnings: []string{"w"},
				},
				Tests: []evidence.Test{{
					Name: "unit", Mode: "in-process", Command: "go test", Status: evidence.StatusFinished, Result: "failed", ExitCode: &one, DurationMs: &dur,
				}},
			},
			want: `{"ok":true,"worktree":"/repo","status":"finished","result":"failed","verdict":{"state":"unverified","reasons":["not_compared"]},
				"tests":[{"name":"unit","mode":"in-process","command":"go test","status":"finished","result":"failed","exitCode":1,"durationMs":20}],
				"warnings":["w"],
				"next":"Fix what failed in unit (see its log on stderr) and run ` + "`redpact test`" + ` again."}`,
		},
		{
			name: "runner failed",
			run: evidence.Run{
				Info: evidence.Info{
					Worktree: "/repo", Status: evidence.StatusFinished, Result: evidence.ResultFailed,
					Verdict: evidence.Verdict{State: evidence.StateUnverified, Reasons: []evidence.Reason{evidence.ReasonNotRun}},
				},
				Tests: []evidence.Test{{
					Name: "unit", Mode: "in-process", Command: "go test", Status: evidence.StatusFinished, Result: "runner_failed", ExitCode: &one, DurationMs: &dur,
					Detail: "timed out after 30m0s",
				}},
			},
			want: `{"ok":true,"worktree":"/repo","status":"finished","result":"failed","verdict":{"state":"unverified","reasons":["not_run"]},
				"tests":[{"name":"unit","mode":"in-process","command":"go test","status":"finished","result":"runner_failed","exitCode":1,"durationMs":20,"detail":"timed out after 30m0s"}],
				"next":"unit did not finish (see detail). Fix that and run ` + "`redpact test`" + ` again."}`,
		},
		{
			name: "failures compared with the base",
			run: evidence.Run{
				Info: evidence.Info{
					Worktree: "/repo", Status: evidence.StatusFinished, Result: evidence.ResultFailed,
					Verdict: evidence.Verdict{State: evidence.StateBlocked, Reasons: []evidence.Reason{evidence.ReasonNewFailures}},
					Base:    &evidence.BaseRef{Branch: "main", Commit: "b1"},
				},
				Tests: []evidence.Test{
					{Name: "unit", Mode: "in-process", Command: "go test", Status: evidence.StatusFinished, Result: "failed", ExitCode: &one, State: evidence.TestStateNewFailure, Runs: 1, Base: &evidence.BaseTest{Result: "passed"}},
					{Name: "lint", Mode: "in-process", Command: "lint", Status: evidence.StatusFinished, Result: "failed", ExitCode: &one, State: evidence.TestStateBrokenOnBase, Runs: 1, Base: &evidence.BaseTest{Result: "failed", ExitCode: &one}},
					{Name: "web", Mode: "in-process", Command: "npm test", Status: evidence.StatusFinished, Result: "failed", ExitCode: &one, State: evidence.TestStateFlaky, Runs: 3},
					{Name: "vet", Mode: "in-process", Command: "go vet", Status: evidence.StatusFinished, Result: "passed", State: evidence.TestStateHealthy, Runs: 1},
				},
			},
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
			// Passing commands can still be blocked by a merge conflict.
			name: "conflicts with the base",
			run:  conflicted,
			want: `{"ok":true,"id":"20261201-153045-a1b2c3","checkoutId":"816fc349d3fa","worktree":"/repo","status":"finished","result":"passed",
				"verdict":{"state":"blocked","reasons":["conflict"]},"startedAt":"2026-12-01T15:30:45Z","finishedAt":"2026-12-01T15:31:00Z",
				"source":{"start":{"commit":"abc","changes":""},"end":{"commit":"abc","changes":""}},
				"base":{"branch":"main","commit":"b1"},"conflicts":["a.txt","dir/b.txt"],
				"tests":[{"name":"unit","mode":"in-process","command":"go test","status":"finished","result":"passed","exitCode":0,"durationMs":20}],
				"next":"Merging this branch into main conflicts in a.txt, dir/b.txt. Merge main into this branch, resolve the conflicts, commit and run ` + "`redpact test`" + ` again."}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sameJSON(t, TestAnswer(tt.run, tt.link, defaultStyle), tt.want)
		})
	}
}

func TestTestAnswerNextAfterPassing(t *testing.T) {
	tests := []struct {
		name    string
		scope   config.Scope
		style   config.Report
		reasons []evidence.Reason
		want    string
	}{
		{name: "full while the code changed", scope: config.ScopeFull, reasons: []evidence.Reason{evidence.ReasonSourceChanged}, want: "Every test passed, but the code changed while they ran, so the result does not cover it. Run `redpact test --full` again without editing meanwhile."},
		{name: "full", scope: config.ScopeFull, want: "Every test passed. Write the work report to a file and submit it with `redpact result --summary-file <file>`." + howToWrite},
		{name: "full in Korean", scope: config.ScopeFull, style: config.Report{Language: "ko"}, want: "Every test passed. Write the work report to a file and submit it with `redpact result --summary-file <file>`. Write the report in Korean (ko), as one HTML page that helps a person understand the work, made as `redpact guide report` says."},
		{name: "before scopes", want: ""},
		{name: "change", scope: config.ScopeChange, want: "Only the tests your changes touch ran. Keep working with `redpact test`; when the work is done, run `redpact test --full` before you report it."},
		{name: "named", scope: config.ScopeNamed, want: "Only the named tests ran. When the work is done, run `redpact test --full` before you report it."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run := passedRun()
			run.Scope = tt.scope
			if tt.reasons != nil {
				run.Verdict = evidence.Verdict{State: evidence.StateUnverified, Reasons: tt.reasons}
			}
			if got := TestAnswer(run, "", tt.style.Over(config.Report{})).Next; got != tt.want {
				t.Fatalf("next = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTestRefusal(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "settings missing",
			err:  &runner.Error{Code: runner.NotSetup, Err: errors.New("no settings")},
			want: `{"ok":false,"error":{"code":"not_setup","message":"no settings"},
				"next":"Redpact is not set up here. Tell the user; set it up only if they ask, as ` + "`redpact guide setup`" + ` describes."}`,
		},
		{
			name: "git cannot run",
			err:  &runner.Error{Code: runner.GitMissing, Err: errors.New("git cannot run")},
			want: `{"ok":false,"error":{"code":"git_missing","message":"git cannot run"},
				"next":"Git is missing or cannot run. Ask the user to run ` + "`redpact doctor`" + ` and install what it lists."}`,
		},
		{
			name: "outside a worktree",
			err:  &runner.Error{Code: runner.NoWorktree, Err: errors.New("not a git repository")},
			want: `{"ok":false,"error":{"code":"no_worktree","message":"not a git repository"},"next":"Run redpact inside a git worktree."}`,
		},
		{
			name: "no such test",
			err:  &runner.Error{Code: runner.NoTestsMatched, Err: errors.New("no test named nope")},
			want: `{"ok":false,"error":{"code":"no_tests_matched","message":"no test named nope"},"next":"Name a test from .redpact/settings.json, or run ` + "`redpact test`" + ` without names."}`,
		},
		{
			name: "a coded error from the runtime",
			err:  &Error{Code: "settings_invalid", Message: "bad"},
			want: `{"ok":false,"error":{"code":"settings_invalid","message":"bad"},"next":"Fix .redpact/settings.json and run ` + "`redpact test`" + ` again."}`,
		},
		{
			name: "runtime mismatch",
			err:  &Error{Code: "runtime_mismatch", Message: "old runtime"},
			want: `{"ok":false,"error":{"code":"runtime_mismatch","message":"old runtime"}}`,
		},
		{
			name: "an API code outside the schema",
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
				"error":{"code":"interrupted","message":"interrupted while waiting for run 20261201-153045-a1b2c3"},
				"next":"Run 20261201-153045-a1b2c3 is still running in the runtime; interrupting redpact test does not cancel it. See its result at ` + link + `."}`,
		},
		{
			name: "before the runtime confirmed a run",
			want: `{"ok":false,
				"error":{"code":"interrupted","message":"interrupted before the runtime confirmed a run"},
				"next":"If a run had started, it goes on in the runtime: see it with ` + "`redpact open`" + `. Otherwise run ` + "`redpact test`" + ` again."}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sameJSON(t, Interrupted(tt.runID, tt.link), tt.want)
		})
	}
}

func TestTestOutputPassed(t *testing.T) {
	failed := passedRun()
	failed.Result = evidence.ResultFailed
	tests := []struct {
		name string
		out  TestOutput
		want bool
	}{
		{name: "a passed run", out: TestAnswer(passedRun(), "", defaultStyle), want: true},
		{name: "a failed run", out: TestAnswer(failed, "", defaultStyle)},
		{name: "a refusal", out: TestRefusal(errors.New("x"))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.out.Passed(); got != tt.want {
				t.Fatalf("Passed = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTestOutputFollowsItsSchema(t *testing.T) {
	s, out := schemaAndOutput(t, "test-output.schema.json", TestRefusal(&runner.Error{Code: runner.NotSetup, Err: errors.New("x")}))
	declared(t, "refusal", s, out)
	codes := s["properties"].(map[string]any)["error"].(map[string]any)["properties"].(map[string]any)["code"].(map[string]any)["enum"].([]any)
	var listed []string
	for _, c := range codes {
		listed = append(listed, c.(string))
	}
	if !reflect.DeepEqual(listed, TestCodes) {
		t.Fatalf("schema codes %v, TestCodes %v", listed, TestCodes)
	}
	run, _ := schemaAndOutput(t, "run.schema.json", nil)
	runDef := run["$defs"].(map[string]any)["run"].(map[string]any)
	answer := TestAnswer(passedRun(), "LINK", defaultStyle)
	answer.Conflicts, answer.Base, answer.Purpose = []string{"a.txt"}, &evidence.BaseRef{}, evidence.PurposeMerge
	_, got := schemaAndOutput(t, "run.schema.json", answer.Info)
	for _, key := range []string{"conflicts", "purpose"} {
		if _, ok := got[key]; !ok {
			t.Errorf("a run with %s does not print it", key)
		}
	}
	declared(t, "run", runDef, got)
	if _, ok := asObject(t, evidence.Info{ID: "x"})["purpose"]; ok {
		t.Fatal("an ordinary run prints a purpose")
	}
}

// declared checks that the schema declares every key of an output object,
// so a field added to the output is added to the schema too.
func declared(t *testing.T, where string, schema, output map[string]any) {
	t.Helper()
	props, _ := schema["properties"].(map[string]any)
	for key := range output {
		if _, ok := props[key]; !ok {
			t.Errorf("%s: the output has %q, which the schema does not declare", where, key)
		}
	}
}

func asObject(t *testing.T, v any) map[string]any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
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
			wantOut: `{"passthrough":null,"refused":{"ok":false,"error":{"code":"not_setup","message":"no settings"},"next":"Redpact is not set up here. Tell the user; set it up only if they ask, as ` + "`redpact guide setup`" + ` describes."}}`,
		},
		{
			name: "git cannot run", body: `{}`, planErr: &runner.Error{Code: runner.GitMissing, Err: errors.New("git cannot run")}, want: 503,
			wantOut: `{"passthrough":null,"refused":{"ok":false,"error":{"code":"git_missing","message":"git cannot run"},"next":"` + GitMissingNext + `"}}`,
		},
		{name: "bad json", body: `{`, want: 400, wantOut: `{"error":{"code":"invalid_request","message":"unexpected EOF"}}`},
		{name: "unknown checkout", id: "bbbbbbbbbbbb", body: `{"scope":"full"}`, want: 404, wantOut: `{"error":{"code":"not_found","message":"unknown checkout"}}`},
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

// The runtime writes the whole answer for a run: next in the report style
// of the run's worktree and the run's page on this runtime.
func TestRunAnswerRoute(t *testing.T) {
	s := newServer(t, nil)
	run := passedRun()
	run.ID, run.Worktree, run.Scope = "r1", "/wt/a", config.ScopeFull
	s.runs.run = &run
	s.worktrees.loaded = runner.Loaded{Root: "/wt/a", Settings: config.Settings{Report: config.Report{Language: "ko"}}}
	s.machine = config.Local{Report: config.Report{Language: "en", Format: config.FormatHTML}}
	resp := s.do(t, http.MethodGet, "/api/v1/runs/r1/testOutput", "", nil)
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	var got any
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(TestAnswer(run, s.URL+"/#/runs/r1", config.Report{Language: "ko", Format: config.FormatHTML}.Over(config.Report{})))
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, got, string(want))
	if !reflect.DeepEqual(s.worktrees.asked, []string{"/wt/a"}) {
		t.Fatalf("settings read for %v, want the run's worktree", s.worktrees.asked)
	}
	if resp := s.do(t, http.MethodGet, "/api/v1/runs/missing/testOutput", "", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing run: status %d, want 404", resp.StatusCode)
	}
}

// noWorktree finds no worktree anywhere.
type noWorktree struct{}

func (noWorktree) Root(context.Context, string) (string, error) {
	return "", errors.New("not a git repository")
}

// Without a runtime, the tests run here and the answer is the runtime's.
func TestLocalTesterRefuses(t *testing.T) {
	l := LocalTester{Recorder: runner.Recorder{Runner: runner.Service{Worktree: noWorktree{}}}}
	out, err := l.Test(context.Background(), TestRequest{Dir: "/tmp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Error == nil || out.Error.Code != "no_worktree" || out.Next != "Run redpact inside a git worktree." {
		t.Fatalf("answer = %+v, want no_worktree with its next", out)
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
	want, _ := json.Marshal(TestAnswer(rt.run, "LINK", config.Report{}))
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
			want: `{"ok":false,"error":{"code":"no_worktree","message":"no git repository at /tmp"},"next":"Run redpact inside a git worktree."}`,
		},
		{
			name: "a git that cannot run", dir: "/nogit",
			want: `{"ok":false,"error":{"code":"git_missing","message":"git cannot run"},"next":"` + GitMissingNext + `"}`,
		},
		{name: "the plan is refused", dir: "/unset", want: `{"ok":false,"error":{"code":"not_setup","message":"no settings"},"next":"Set it up."}`},
		{
			name: "the settings broke after the plan", dir: "/bad",
			want: `{"ok":false,"error":{"code":"settings_invalid","message":"bad settings"},"next":"Fix .redpact/settings.json and run ` + "`redpact test`" + ` again."}`,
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
