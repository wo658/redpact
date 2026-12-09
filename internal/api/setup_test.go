package api

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/setup"
)

func (f *fakeQuestions) Setup(_ context.Context, checkoutID, session, message string) (evidence.AgentRecord, error) {
	f.calls = append(f.calls, "setup "+checkoutID+" "+session+" "+message)
	if f.err != nil {
		return evidence.AgentRecord{}, f.err
	}
	return evidence.AgentRecord{ID: "20261203-090000-000002", Checkout: checkoutID, Role: evidence.RoleSetup, State: evidence.AgentStateRunning, Session: "s2", Message: message}, nil
}

// fakeSetup remembers what it was asked and answers with err, or with
// checked when it is set. A check tells its observer about one test; a
// scan answers scanned.
type fakeSetup struct {
	calls   []string
	err     error
	checked *setup.CheckResult
	scanned setup.ScanResult
}

func (f *fakeSetup) Scan(_ context.Context, dir string) (setup.ScanResult, error) {
	f.calls = append(f.calls, "scan "+dir)
	return f.scanned, f.err
}

func (f *fakeSetup) Check(_ context.Context, req setup.CheckRequest) (setup.CheckResult, error) {
	f.calls = append(f.calls, "check "+req.Dir+" "+string(req.Content)+" "+reqEnv(req.Env))
	if f.err != nil {
		return setup.CheckResult{}, f.err
	}
	if req.Observer != nil {
		req.Observer.TestStarted("unit", "go test ./...")
		req.Observer.TestOutput("unit", []byte("FAIL\n"))
		req.Observer.TestFinished(runner.TestRun{Name: "unit", Status: runner.Failed, ExitCode: 1})
	}
	if f.checked != nil {
		return *f.checked, nil
	}
	return setup.CheckResult{Root: req.Dir, State: setup.StateFailing, Tests: []setup.Checked{
		{Name: "unit", Command: "go test ./...", Status: runner.Status("failed"), ExitCode: 1, LogTail: "FAIL"},
	}}, nil
}

func (f *fakeSetup) Apply(_ context.Context, req setup.ApplyRequest) (setup.ApplyResult, error) {
	call := "apply " + req.Dir + " " + string(req.Content)
	if req.AcceptFailed {
		call += " accept-failed"
	}
	if req.Replace {
		call += " replace"
	}
	f.calls = append(f.calls, call)
	if f.err != nil {
		return setup.ApplyResult{}, f.err
	}
	return setup.ApplyResult{Path: req.Dir + "/.redpact/settings.json", Action: setup.Created}, nil
}

var askError = report.Error{Code: "agent_running", Err: errors.New("busy")}

func reqEnv(env []string) string {
	if len(env) == 0 {
		return "no-env"
	}
	return env[0]
}

func TestSetupRoutes(t *testing.T) {
	const id = "aaaaaaaaaaaa"
	refusedSetup := func(code setup.Code) error { return &setup.Error{Code: code, Err: errors.New("why")} }
	tests := []struct {
		name      string
		path      string
		body      string
		err       error
		want      int
		wantCode  string
		wantCall  string
		wantBody  string
		wantAgent bool
	}{
		{name: "ask the setup agent", path: "/api/v1/checkouts/" + id + "/setupQuestions", body: `{"message": "set it up"}`, want: 202, wantAgent: true, wantCall: "setup " + id + "  set it up",
			wantBody: `{"id":"20261203-090000-000002","checkoutId":"aaaaaaaaaaaa","role":"setup","cli":"","signIn":"","state":"running","startedAt":"0001-01-01T00:00:00Z","endedAt":null,"exitCode":null,"session":"s2","message":"set it up"}`},
		{name: "follow up", path: "/api/v1/checkouts/" + id + "/setupQuestions", body: `{"message": "and?", "session": "s2"}`, want: 202, wantAgent: true, wantCall: "setup " + id + " s2 and?"},
		{name: "setup agent running", path: "/api/v1/checkouts/" + id + "/setupQuestions", body: `{"message": "q"}`, err: &askError, want: 409, wantAgent: true, wantCode: "agent_running", wantCall: "setup " + id + "  q"},
		{name: "check", path: "/api/v1/checkouts/" + id + ":checkSettings", body: `{"settings": "{\"tests\":[]}"}`, want: 200, wantCall: "check /wt/a {\"tests\":[]} PATH=/bin",
			wantBody: `{"ok":true,"repo":"/wt/a","state":"failing","tests":[{"name":"unit","command":"go test ./...","result":"failed","exitCode":1,"logTail":"FAIL"}],"warnings":[],"next":"Some tests failed. If a command is wrong, fix the proposal and check again. If the code itself fails, show the user which tests fail and why; only if they agree to keep those tests, run ` + "`redpact setup apply <file> --accept-failed`" + `."}`},
		{name: "check with an environment", path: "/api/v1/checkouts/" + id + ":checkSettings", body: `{"settings": "{}", "env": ["HOME=/me"]}`, want: 200, wantCall: "check /wt/a {} HOME=/me"},
		{name: "check an unknown checkout", path: "/api/v1/checkouts/bbbbbbbbbbbb:checkSettings", body: `{"settings": "{}"}`, want: 404, wantCode: "not_found"},
		{name: "check without settings", path: "/api/v1/checkouts/" + id + ":checkSettings", body: `{"settings": " "}`, err: refusedSetup(setup.SettingsInvalid), want: 400, wantCode: "settings_invalid", wantCall: "check /wt/a   PATH=/bin"},
		{name: "check invalid settings", path: "/api/v1/checkouts/" + id + ":checkSettings", body: `{"settings": "{"}`, err: refusedSetup(setup.SettingsInvalid), want: 400, wantCode: "settings_invalid", wantCall: "check /wt/a { PATH=/bin"},
		{name: "apply", path: "/api/v1/checkouts/" + id + ":applySettings", body: `{"settings": "{}", "acceptFailed": true}`, want: 200, wantCall: "apply /wt/a {} accept-failed",
			wantBody: `{"ok":true,"path":"/wt/a/.redpact/settings.json","action":"created","next":"Commit .redpact/settings.json. From now on run ` + "`redpact test`" + `."}`},
		{name: "apply an unknown checkout", path: "/api/v1/checkouts/bbbbbbbbbbbb:applySettings", body: `{"settings": "{}"}`, want: 404, wantCode: "not_found"},
		{name: "apply replacing", path: "/api/v1/checkouts/" + id + ":applySettings", body: `{"settings": "{}", "replace": true}`, want: 200, wantCall: "apply /wt/a {} replace"},
		{name: "apply unchecked", path: "/api/v1/checkouts/" + id + ":applySettings", body: `{"settings": "{}"}`, err: refusedSetup(setup.NotChecked), want: 409, wantCode: "not_checked", wantCall: "apply /wt/a {}"},
		{name: "apply over settings", path: "/api/v1/checkouts/" + id + ":applySettings", body: `{"settings": "{}"}`, err: refusedSetup(setup.SettingsExist), want: 409, wantCode: "settings_exist", wantCall: "apply /wt/a {}"},
		{name: "apply after a failed check", path: "/api/v1/checkouts/" + id + ":applySettings", body: `{"settings": "{}"}`, err: refusedSetup(setup.CheckFailed), want: 409, wantCode: "check_failed", wantCall: "apply /wt/a {}"},
		{name: "apply with a broken disk", path: "/api/v1/checkouts/" + id + ":applySettings", body: `{"settings": "{}"}`, err: errors.New("disk"), want: 500, wantCode: "internal", wantCall: "apply /wt/a {}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			calls := &s.setup.calls
			if tt.wantAgent {
				s.questions.err = tt.err
				calls = &s.questions.calls
			} else {
				s.setup.err = tt.err
			}
			resp := s.do(t, "POST", tt.path, tt.body, nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.want {
				t.Fatalf("status = %d, want %d: %s", resp.StatusCode, tt.want, body)
			}
			var wantCalls []string
			if tt.wantCall != "" {
				wantCalls = []string{tt.wantCall}
			}
			if !reflect.DeepEqual(*calls, wantCalls) {
				t.Fatalf("service calls = %q, want %q", *calls, wantCalls)
			}
			if tt.wantCode != "" {
				var out struct {
					Error struct{ Code, Message string }
				}
				if err := json.Unmarshal([]byte(body), &out); err != nil || out.Error.Code != tt.wantCode || out.Error.Message == "" {
					t.Fatalf("error body = %s, want code %s with a message", body, tt.wantCode)
				}
				return
			}
			if tt.wantBody != "" && body != tt.wantBody+"\n" {
				t.Fatalf("body =\n%s\nwant\n%s", body, tt.wantBody)
			}
		})
	}
}
