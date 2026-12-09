package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/setup"
)

func TestSetupCheckAnswer(t *testing.T) {
	refused := func(code setup.Code) error { return &setup.Error{Code: code, Err: errors.New("why")} }
	tests := []struct {
		name       string
		res        setup.CheckResult
		err        error
		wantStatus int
		want       string
	}{
		{
			name: "passes",
			res: setup.CheckResult{Root: "/repo", State: setup.StatePassed, Tests: []setup.Checked{
				{Name: "unit", Command: "go test ./...", Status: runner.Passed, LogTail: "ok\n"},
			}},
			wantStatus: http.StatusOK,
			want: `{"ok":true,"repo":"/repo","state":"passed",
				"tests":[{"name":"unit","command":"go test ./...","result":"passed","exitCode":0,"logTail":"ok\n"}],
				"warnings":[],
				"next":"Show the user the proposed settings and this result, and ask whether to write them. Only after they agree, run ` + "`redpact setup apply proposal.json`" + `."}`,
		},
		{
			name: "finds failing tests",
			res: setup.CheckResult{Root: "/repo", State: setup.StateFailing, Warnings: []string{"w"}, Tests: []setup.Checked{
				{Name: "web", Dir: "web", Command: "npm test", Status: runner.Failed, ExitCode: 1, LogTail: "FAIL"},
			}},
			wantStatus: http.StatusOK,
			want: `{"ok":true,"repo":"/repo","state":"failing",
				"tests":[{"name":"web","dir":"web","command":"npm test","result":"failed","exitCode":1,"logTail":"FAIL"}],
				"warnings":["w"],
				"next":"Some tests failed. If a command is wrong, fix the proposal and check again. If the code itself fails, show the user which tests fail and why; only if they agree to keep those tests, run ` + "`redpact setup apply proposal.json --accept-failed`" + `."}`,
		},
		{
			name:       "finds commands that cannot run",
			res:        setup.CheckResult{Root: "/repo", State: setup.StateBroken},
			wantStatus: http.StatusOK,
			want: `{"ok":true,"repo":"/repo","state":"broken","tests":[],"warnings":[],
				"next":"Some commands could not run: not found, not executable, timed out or canceled. Fix the proposal, or ask the user to install what is missing, then check again."}`,
		},
		{
			name:       "invalid proposal",
			err:        &setup.Error{Code: setup.SettingsInvalid, Err: errors.New("tests: at least one test is required")},
			wantStatus: http.StatusBadRequest,
			want: `{"ok":false,"error":{"code":"settings_invalid","message":"tests: at least one test is required"},
				"next":"Fix the proposal as error.message says, then check it again."}`,
		},
		{
			name:       "outside a worktree",
			err:        refused(setup.NoWorktree),
			wantStatus: http.StatusNotFound,
			want:       `{"ok":false,"error":{"code":"no_worktree","message":"why"},"next":"Run redpact inside the git repository you are setting up."}`,
		},
		{
			name:       "anything else",
			err:        errors.New("disk full"),
			wantStatus: http.StatusInternalServerError,
			want:       `{"ok":false,"error":{"code":"internal","message":"disk full"}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, out := setupCheckAnswer(tt.res, tt.err, "proposal.json")
			if status != tt.wantStatus {
				t.Errorf("status %d, want %d", status, tt.wantStatus)
			}
			sameJSON(t, out, tt.want)
		})
	}
}

func TestSetupApplyAnswer(t *testing.T) {
	refused := func(code setup.Code) error { return &setup.Error{Code: code, Err: errors.New("why")} }
	tests := []struct {
		name       string
		res        setup.ApplyResult
		err        error
		wantStatus int
		want       string
	}{
		{
			name:       "writes",
			res:        setup.ApplyResult{Path: "/repo/.redpact/settings.json", Action: setup.Created},
			wantStatus: http.StatusOK,
			want: `{"ok":true,"path":"/repo/.redpact/settings.json","action":"created",
				"next":"Commit .redpact/settings.json. From now on run ` + "`redpact test`" + `."}`,
		},
		{
			name:       "without a check",
			err:        refused(setup.NotChecked),
			wantStatus: http.StatusConflict,
			want:       `{"ok":false,"error":{"code":"not_checked","message":"why"},"next":"Run ` + "`redpact setup check`" + ` on exactly this file first."}`,
		},
		{
			name:       "over existing settings",
			err:        refused(setup.SettingsExist),
			wantStatus: http.StatusConflict,
			want:       `{"ok":false,"error":{"code":"settings_exist","message":"why"},"next":"The repository already has settings. Pass --replace only if the user asked to replace them."}`,
		},
		{
			name:       "after a failed check",
			err:        refused(setup.CheckFailed),
			wantStatus: http.StatusConflict,
			want:       `{"ok":false,"error":{"code":"check_failed","message":"why"},"next":"Read the last ` + "`redpact setup check`" + ` result: fix the proposal and check again, or pass --accept-failed only if the user agreed to keep failing tests."}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, out := setupApplyAnswer(tt.res, tt.err)
			if status != tt.wantStatus {
				t.Errorf("status %d, want %d", status, tt.wantStatus)
			}
			sameJSON(t, out, tt.want)
		})
	}
}

// sameJSON compares a value's JSON with want, ignoring spacing.
func sameJSON(t *testing.T, v any, want string) {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var got, w any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("bad want JSON: %v", err)
	}
	if !reflect.DeepEqual(got, w) {
		t.Fatalf("output =\n%s\nwant\n%s", data, want)
	}
}

// lines splits a streamed answer into its JSON lines.
func lines(t *testing.T, body string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(body), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("line %q is not JSON: %v", line, err)
		}
		out = append(out, m)
	}
	return out
}

// streamed asks for a check's progress as it runs, as the CLI does.
var streamed = map[string]string{"Accept": "application/x-ndjson"}

func TestSetupCheckStreamsProgressWhenAsked(t *testing.T) {
	s := newServer(t, nil)
	resp := s.do(t, http.MethodPost, "/api/v1/checkouts/aaaaaaaaaaaa:checkSettings", `{"settings":"{}","file":"p.json","env":["HOME=/me"]}`, streamed)
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/x-ndjson" {
		t.Fatalf("status %d, type %q: %s", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	if want := []string{"check /wt/a {} HOME=/me"}; !reflect.DeepEqual(s.setup.calls, want) {
		t.Fatalf("calls %q, want %q", s.setup.calls, want)
	}
	got := lines(t, body)
	if len(got) != 4 {
		t.Fatalf("got %d lines, want 3 progress lines and the answer: %s", len(got), body)
	}
	var steps []string
	for _, l := range got[:3] {
		p, _ := l["progress"].(map[string]any)
		steps = append(steps, p["step"].(string))
	}
	if !slices.Equal(steps, []string{"started", "output", "finished"}) {
		t.Fatalf("steps %v", steps)
	}
	answer, _ := got[3]["answer"].(map[string]any)
	if answer["ok"] != true || answer["state"] != "failing" || !strings.Contains(answer["next"].(string), "redpact setup apply p.json --accept-failed") {
		t.Fatalf("answer %v", got[3])
	}
}

func TestSetupCheckAnswersOnceWithoutAskingForProgress(t *testing.T) {
	s := newServer(t, nil)
	resp := s.do(t, http.MethodPost, "/api/v1/checkouts/aaaaaaaaaaaa:checkSettings", `{"settings":"{}","file":"p.json"}`, nil)
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("status %d, type %q: %s", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	var out SetupOutput
	if err := json.Unmarshal([]byte(body), &out); err != nil || !out.OK || out.State != "failing" || !strings.Contains(out.Next, "redpact setup apply p.json --accept-failed") {
		t.Fatalf("body %s", body)
	}
	if want := []string{"check /wt/a {} PATH=/bin"}; !reflect.DeepEqual(s.setup.calls, want) {
		t.Fatalf("calls %q, want %q", s.setup.calls, want)
	}
}

func TestSetupCheckRefusedBeforeAnyTest(t *testing.T) {
	tests := []struct {
		name     string
		header   map[string]string
		wantType string
	}{
		{name: "streamed", header: streamed, wantType: "application/x-ndjson"},
		{name: "at once", wantType: "application/json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			s.setup.err = &setup.Error{Code: setup.SettingsInvalid, Err: errors.New("bad")}
			resp := s.do(t, http.MethodPost, "/api/v1/checkouts/aaaaaaaaaaaa:checkSettings", `{"settings":"{","file":"p.json"}`, tt.header)
			body := readBody(t, resp)
			if resp.StatusCode != http.StatusBadRequest || resp.Header.Get("Content-Type") != tt.wantType {
				t.Fatalf("status %d, type %q: %s", resp.StatusCode, resp.Header.Get("Content-Type"), body)
			}
			got := lines(t, body)
			answer := got[0]
			if tt.header != nil {
				answer, _ = got[0]["answer"].(map[string]any)
			}
			if len(got) != 1 || answer["error"].(map[string]any)["code"] != "settings_invalid" || answer["next"] == "" {
				t.Fatalf("body %s", body)
			}
		})
	}
}

func TestSetupOutputFollowsItsSchema(t *testing.T) {
	outputs := map[string]SetupOutput{}
	_, outputs["check"] = setupCheckAnswer(setup.CheckResult{Root: "/r", State: setup.StateFailing, Warnings: []string{"w"}, Tests: []setup.Checked{
		{Name: "t", Dir: "d", Command: "c", Status: runner.RunnerFailed, ExitCode: 127, Detail: "x", LogTail: "y"},
	}}, nil, "p.json")
	_, outputs["apply"] = setupApplyAnswer(setup.ApplyResult{Path: "/p", Action: setup.Replaced}, nil)
	_, outputs["error"] = setupApplyAnswer(setup.ApplyResult{}, &setup.Error{Code: setup.NotChecked, Err: errors.New("x")})
	outputs["scan"] = SetupOutput{OK: true, Repo: "/r", Settings: &SetupSettings{Path: "/p"}, Candidates: list([]SetupTest{{Name: "n", Dir: "d", Command: "c"}}), Next: "n"}
	for name, out := range outputs {
		s, got := schemaAndOutput(t, "setup-output.schema.json", out)
		props := s["properties"].(map[string]any)
		for key := range got {
			if _, ok := props[key]; !ok {
				t.Errorf("%s: the output has %q, which the schema does not declare", name, key)
			}
		}
	}
	s, got := schemaAndOutput(t, "setup-output.schema.json", outputs["check"])
	item := s["properties"].(map[string]any)["tests"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
	test := s["$defs"].(map[string]any)["test"].(map[string]any)["properties"].(map[string]any)
	for key := range got["tests"].([]any)[0].(map[string]any) {
		_, inItem := item[key]
		_, inTest := test[key]
		if !inItem && !inTest {
			t.Errorf("check: a test has %q, which the schema does not declare", key)
		}
	}
	codes := s["properties"].(map[string]any)["error"].(map[string]any)["properties"].(map[string]any)["code"].(map[string]any)["enum"].([]any)
	for _, code := range SetupCodes {
		if !slices.Contains(codes, any(code)) {
			t.Errorf("error code %q is not in the schema", code)
		}
	}
}

// setupRuntime answers the routes a client's settings request calls: it
// registers /wt as checkout abc, refuses any other folder as no
// repository, and answers the setup route with status and body.
type setupRuntime struct {
	status int
	body   string
	paths  []string
	accept string
	sent   map[string]any
}

func (f *setupRuntime) start(t *testing.T) Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.paths = append(f.paths, r.Method+" "+r.URL.Path)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path == "/api/v1/checkouts" {
			if body["dir"] == "/nogit" {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":{"code":"git_missing","message":"git cannot run"}}`))
				return
			}
			if body["dir"] != "/wt" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":{"code":"not_repository","message":"no git repository at /tmp"}}`))
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"abc","path":"/wt"}`))
			return
		}
		f.accept, f.sent = r.Header.Get("Accept"), body
		w.WriteHeader(f.status)
		_, _ = w.Write([]byte(f.body))
	}))
	t.Cleanup(srv.Close)
	return Client{Addr: strings.TrimPrefix(srv.URL, "http://"), Token: token}
}

func TestClientCheckoutOf(t *testing.T) {
	tests := []struct {
		name        string
		dir         string
		wantID      string
		wantProblem string
	}{
		{name: "registers the worktree", dir: "/wt", wantID: "abc"},
		{name: "a folder outside a repository is no worktree", dir: "/tmp", wantProblem: "no_worktree"},
		{name: "a git that cannot run is git_missing", dir: "/nogit", wantProblem: "git_missing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt := &setupRuntime{}
			c, problem, err := rt.start(t).checkoutOf(context.Background(), tt.dir)
			if err != nil {
				t.Fatal(err)
			}
			if c.ID != tt.wantID {
				t.Errorf("checkout %+v, want %q", c, tt.wantID)
			}
			if tt.wantProblem == "" && problem != nil {
				t.Fatalf("problem %+v", problem)
			}
			if tt.wantProblem != "" && (problem == nil || problem.Code != tt.wantProblem || problem.Message == "") {
				t.Fatalf("problem %+v, want %s with a message", problem, tt.wantProblem)
			}
			if want := []string{"POST /api/v1/checkouts"}; !slices.Equal(rt.paths, want) {
				t.Errorf("paths %q, want %q", rt.paths, want)
			}
		})
	}
}

func TestClientCheckoutOfFailsWhenTheRuntimeDoes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":"internal","message":"disk"}}`))
	}))
	defer srv.Close()
	c := Client{Addr: strings.TrimPrefix(srv.URL, "http://"), Token: token}
	if _, problem, err := c.checkoutOf(context.Background(), "/wt"); err == nil || problem != nil {
		t.Fatalf("problem %+v, err %v; want an error", problem, err)
	}
}

func TestClientCheckSetup(t *testing.T) {
	tests := []struct {
		name      string
		dir       string
		env       []string
		status    int
		body      string
		wantSteps []string
		wantState setup.State
		wantErr   string
		wantNext  string
		callErr   bool
		wantPaths []string
	}{
		{
			name:   "progress, then the answer",
			dir:    "/wt",
			env:    []string{"HOME=/me"},
			status: 200,
			body: `{"progress":{"step":"started","test":"unit","command":"go test"}}` + "\n" +
				`{"progress":{"step":"output","test":"unit","output":"b2sK"}}` + "\n" +
				`{"answer":{"ok":true,"state":"passed"}}` + "\n",
			wantSteps: []string{"started", "output"},
			wantState: "passed",
		},
		{name: "a refusal is an answer", dir: "/wt", status: 400, body: `{"answer":{"ok":false,"error":{"code":"settings_invalid","message":"x"}}}` + "\n", wantErr: "settings_invalid"},
		{name: "so is a refusal outside the stream", dir: "/wt", status: 401, body: `{"error":{"code":"unauthorized","message":"no"}}` + "\n", wantErr: "unauthorized"},
		{name: "a folder outside a repository is refused before any check", dir: "/tmp", wantErr: "no_worktree", wantNext: setupNext[setup.NoWorktree], wantPaths: []string{"POST /api/v1/checkouts"}},
		{name: "a stream that ends without an answer is an error", dir: "/wt", status: 200, body: `{"progress":{"step":"started","test":"unit"}}` + "\n", wantSteps: []string{"started"}, callErr: true},
		{name: "no JSON is an error", dir: "/wt", status: 502, body: `bad gateway`, callErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt := &setupRuntime{status: tt.status, body: tt.body}
			c := rt.start(t)
			var steps []string
			var output []byte
			out, err := c.CheckSetup(context.Background(), SetupCheckRequest{Dir: tt.dir, Settings: "{}", File: "p.json", Env: tt.env}, func(p SetupProgress) {
				steps = append(steps, p.Step)
				output = append(output, p.Output...)
			})
			if !slices.Equal(steps, tt.wantSteps) {
				t.Errorf("steps %v, want %v", steps, tt.wantSteps)
			}
			wantPaths := tt.wantPaths
			if wantPaths == nil {
				wantPaths = []string{"POST /api/v1/checkouts", "POST /api/v1/checkouts/abc:checkSettings"}
			}
			if !slices.Equal(rt.paths, wantPaths) {
				t.Errorf("paths %q, want %q", rt.paths, wantPaths)
			}
			if tt.callErr {
				if err == nil {
					t.Fatalf("no error: %+v", out)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if out.State != tt.wantState || (tt.wantErr != "" && (out.Error == nil || out.Error.Code != tt.wantErr)) || (tt.wantNext != "" && out.Next != tt.wantNext) {
				t.Fatalf("output %+v", out)
			}
			if tt.wantState == "passed" && string(output) != "ok\n" {
				t.Errorf("output %q", output)
			}
			if tt.wantPaths != nil {
				return
			}
			// The body names neither the folder nor more environment than
			// the caller gave.
			want := map[string]any{"settings": "{}", "file": "p.json"}
			if tt.env != nil {
				want["env"] = []any{"HOME=/me"}
			}
			if rt.accept != "application/x-ndjson" || !reflect.DeepEqual(rt.sent, want) {
				t.Fatalf("accept %q, body %v, want %v", rt.accept, rt.sent, want)
			}
		})
	}
}

func TestClientApplySetup(t *testing.T) {
	tests := []struct {
		name      string
		dir       string
		wantErr   string
		wantNext  string
		wantPaths []string
	}{
		{name: "asks the checkout", dir: "/wt", wantErr: "not_checked", wantNext: "n", wantPaths: []string{"POST /api/v1/checkouts", "POST /api/v1/checkouts/abc:applySettings"}},
		{name: "a folder outside a repository is refused", dir: "/tmp", wantErr: "no_worktree", wantNext: setupNext[setup.NoWorktree], wantPaths: []string{"POST /api/v1/checkouts"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt := &setupRuntime{status: http.StatusConflict, body: `{"ok":false,"error":{"code":"not_checked","message":"x"},"next":"n"}`}
			out, err := rt.start(t).ApplySetup(context.Background(), SetupApplyRequest{Dir: tt.dir, Settings: "{}", Replace: true})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(rt.paths, tt.wantPaths) {
				t.Errorf("paths %q, want %q", rt.paths, tt.wantPaths)
			}
			if out.Error == nil || out.Error.Code != tt.wantErr || out.Next != tt.wantNext {
				t.Fatalf("output %+v", out)
			}
			if rt.sent != nil && !reflect.DeepEqual(rt.sent, map[string]any{"settings": "{}", "acceptFailed": false, "replace": true}) {
				t.Fatalf("body %v", rt.sent)
			}
		})
	}
}
