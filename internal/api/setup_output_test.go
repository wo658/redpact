package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/setup"
)

func TestSetupCheckAnswer(t *testing.T) {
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
		{name: "a stream that ends without an answer is an error", dir: "/wt", status: 200, body: `{"progress":{"step":"started","test":"unit"}}` + "\n", wantSteps: []string{"started"}, callErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt := &commandRuntime{status: tt.status, body: tt.body}
			c := rt.start(t)
			var steps []string
			var output []byte
			out, err := c.CheckSetup(context.Background(), SetupCheckRequest{Dir: tt.dir, Settings: "{}", File: "p.json", Env: tt.env}, func(p SetupProgress) {
				steps = append(steps, string(p.Step))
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
