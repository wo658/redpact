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
			res: setup.CheckResult{Root: "/repo", State: setup.Passed, Tests: []setup.Checked{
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
			res: setup.CheckResult{Root: "/repo", State: setup.Failing, Warnings: []string{"w"}, Tests: []setup.Checked{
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
			res:        setup.CheckResult{Root: "/repo", State: setup.Broken},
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

func TestSetupCheckInAFolderStreamsProgress(t *testing.T) {
	s := newServer(t, nil)
	resp := s.do(t, http.MethodPost, "/api/setup/check", `{"dir":"/wt/a/sub","settings":"{}","file":"p.json","env":["HOME=/me"]}`, nil)
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/x-ndjson" {
		t.Fatalf("status %d, type %q: %s", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	if want := []string{"check /wt/a/sub {} HOME=/me"}; !reflect.DeepEqual(s.setup.calls, want) {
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

func TestSetupCheckInAFolderUsesTheRuntimeEnvironmentWithoutOne(t *testing.T) {
	s := newServer(t, nil)
	readBody(t, s.do(t, http.MethodPost, "/api/setup/check", `{"dir":"/wt/a","settings":"{}","file":"p.json"}`, nil))
	if want := []string{"check /wt/a {} PATH=/bin"}; !reflect.DeepEqual(s.setup.calls, want) {
		t.Fatalf("calls %q, want %q", s.setup.calls, want)
	}
}

func TestSetupCheckInAFolderRefusedBeforeAnyTest(t *testing.T) {
	s := newServer(t, nil)
	s.setup.err = &setup.Error{Code: setup.SettingsInvalid, Err: errors.New("bad")}
	resp := s.do(t, http.MethodPost, "/api/setup/check", `{"dir":"/wt/a","settings":"{","file":"p.json"}`, nil)
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	got := lines(t, body)
	answer, _ := got[0]["answer"].(map[string]any)
	if len(got) != 1 || answer["error"].(map[string]any)["code"] != "settings_invalid" {
		t.Fatalf("body %s", body)
	}
}

func TestSetupInAFolderNeedsAnAbsoluteFolder(t *testing.T) {
	for _, path := range []string{"/api/setup/check", "/api/setup/apply"} {
		s := newServer(t, nil)
		resp := s.do(t, http.MethodPost, path, `{"dir":"wt","settings":"{}"}`, nil)
		if body := readBody(t, resp); resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, "invalid_request") {
			t.Fatalf("%s: status %d: %s", path, resp.StatusCode, body)
		}
		if len(s.setup.calls) != 0 {
			t.Fatalf("%s: calls %q", path, s.setup.calls)
		}
	}
}

func TestSetupApplyInAFolder(t *testing.T) {
	s := newServer(t, nil)
	resp := s.do(t, http.MethodPost, "/api/setup/apply", `{"dir":"/wt/a","settings":"{}","acceptFailed":true}`, nil)
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"path":"/wt/a/.redpact/settings.json"`) {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	if want := []string{"apply /wt/a {} accept-failed"}; !reflect.DeepEqual(s.setup.calls, want) {
		t.Fatalf("calls %q, want %q", s.setup.calls, want)
	}
}

func TestSetupOutputFollowsItsSchema(t *testing.T) {
	outputs := map[string]SetupOutput{}
	_, outputs["check"] = setupCheckAnswer(setup.CheckResult{Root: "/r", State: setup.Failing, Warnings: []string{"w"}, Tests: []setup.Checked{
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

func TestClientCheckSetup(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		body      string
		wantSteps []string
		wantState string
		wantErr   string
		callErr   bool
	}{
		{
			name:   "progress, then the answer",
			status: 200,
			body: `{"progress":{"step":"started","test":"unit","command":"go test"}}` + "\n" +
				`{"progress":{"step":"output","test":"unit","output":"b2sK"}}` + "\n" +
				`{"answer":{"ok":true,"state":"passed"}}` + "\n",
			wantSteps: []string{"started", "output"},
			wantState: "passed",
		},
		{name: "a refusal is an answer", status: 400, body: `{"answer":{"ok":false,"error":{"code":"settings_invalid","message":"x"}}}` + "\n", wantErr: "settings_invalid"},
		{name: "so is a refusal outside the stream", status: 401, body: `{"error":{"code":"unauthorized","message":"no"}}` + "\n", wantErr: "unauthorized"},
		{name: "a stream that ends without an answer is an error", status: 200, body: `{"progress":{"step":"started","test":"unit"}}` + "\n", wantSteps: []string{"started"}, callErr: true},
		{name: "no JSON is an error", status: 502, body: `bad gateway`, callErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got SetupCheckRequest
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/api/setup/check" {
					t.Errorf("%s %s", r.Method, r.URL.Path)
				}
				_ = json.NewDecoder(r.Body).Decode(&got)
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()
			c := Client{Addr: strings.TrimPrefix(srv.URL, "http://"), Token: token}
			var steps []string
			var output []byte
			out, err := c.CheckSetup(context.Background(), SetupCheckRequest{Dir: "/wt", Settings: "{}", File: "p.json"}, func(p SetupProgress) {
				steps = append(steps, p.Step)
				output = append(output, p.Output...)
			})
			if !slices.Equal(steps, tt.wantSteps) {
				t.Errorf("steps %v, want %v", steps, tt.wantSteps)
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
			if got.Dir != "/wt" || got.File != "p.json" || out.State != tt.wantState || (tt.wantErr != "" && (out.Error == nil || out.Error.Code != tt.wantErr)) {
				t.Fatalf("request %+v, output %+v", got, out)
			}
			if tt.wantState == "passed" && string(output) != "ok\n" {
				t.Errorf("output %q", output)
			}
		})
	}
}

func TestClientApplySetup(t *testing.T) {
	var got SetupApplyRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/setup/apply" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"ok":false,"error":{"code":"not_checked","message":"x"},"next":"n"}`))
	}))
	defer srv.Close()
	c := Client{Addr: strings.TrimPrefix(srv.URL, "http://"), Token: token}
	out, err := c.ApplySetup(context.Background(), SetupApplyRequest{Dir: "/wt", Settings: "{}", Replace: true})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Replace || got.Dir != "/wt" || out.Error == nil || out.Error.Code != "not_checked" || out.Next != "n" {
		t.Fatalf("request %+v, output %+v", got, out)
	}
}
