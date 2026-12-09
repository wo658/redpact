package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/runner"
)

type fakeSessionServices struct {
	got      []string
	services map[string]map[int]string
	err      error
}

func (f *fakeSessionServices) List(_ context.Context, root string) (map[string]map[int]string, error) {
	f.got = append(f.got, root)
	return f.services, f.err
}

// The runtime reads the worktree's settings, its stored report and its
// session's services, and writes the whole answer `redpact status` prints.
func TestStatusRoute(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	// fakeReports.Stored says the worktree holds this code now.
	code := evidence.SourceState{Commit: "c1", Tree: "t1"}
	const root = "/repo"
	id := evidence.CheckoutID(root)
	tests2 := map[string]config.Def{"unit": {}, "api": {}}
	valid := runner.Loaded{Root: root, Settings: config.Settings{Tests: tests2}}
	inReview := report.Report{Version: 2, Summary: &report.Summary{Text: "s", At: at, Source: code}, SubmittedAt: at, UpdatedAt: at}
	asked := report.Report{Version: 1, ChangeRequests: []report.ChangeRequest{{ID: 1, Body: "rename it", At: at, Open: true}, {ID: 2, Body: "add a test", At: at, Open: true}}}
	askedOnce := report.Report{Version: 1, ChangeRequests: []report.ChangeRequest{{ID: 1, Body: "rename it", At: at, Open: true}}}
	settings := `"settings":{"found":true,"valid":true,"tests":["api","unit"],"warnings":[]}`
	runTest := `"next":"Run ` + "`redpact test`" + ` to run the tests your changes touch."`
	tests := []struct {
		name      string
		loaded    runner.Loaded
		loadErr   error
		stored    report.Report
		storedErr error
		services  fakeSessionServices
		want      string
		wantList  []string
	}{
		{name: "valid settings", loaded: valid, want: `{"ok":true,"worktree":"/repo",` + settings + `,` + runTest + `}`},
		{
			name:   "valid settings with warnings",
			loaded: runner.Loaded{Root: root, Settings: valid.Settings, Warnings: []string{"w"}},
			want:   `{"ok":true,"worktree":"/repo","settings":{"found":true,"valid":true,"tests":["api","unit"],"warnings":["w"]},` + runTest + `}`,
		},
		{
			name: "a report in review", loaded: valid, stored: inReview,
			want: `{"ok":true,"worktree":"/repo",` + settings + `,"report":{"state":"review","version":2,"changeRequests":[]},` + runTest + `}`,
		},
		{
			name: "open change requests come first", loaded: valid, stored: asked,
			want: `{"ok":true,"worktree":"/repo",` + settings + `,"report":{"state":"draft","version":1,"changeRequests":["rename it","add a test"]},
				"next":"A person asked for changes: \"rename it\"; \"add a test\". Make them, then run ` + "`redpact test --full`" + ` and submit a new summary with ` + SummaryHint + `.` + howToWrite + `"}`,
		},
		{
			name:   "the repository says how to write the report",
			loaded: runner.Loaded{Root: root, Settings: config.Settings{Tests: tests2, Report: config.Report{Language: "ko", Format: config.FormatHTML}}}, stored: askedOnce,
			want: `{"ok":true,"worktree":"/repo",` + settings + `,"report":{"state":"draft","version":1,"changeRequests":["rename it"]},
				"next":"A person asked for changes: \"rename it\". Make them, then run ` + "`redpact test --full`" + ` and submit a new summary with ` + SummaryHint + `. Write the report in Korean (ko), as one HTML page that helps a person understand the work, made as ` + "`redpact guide report`" + ` says."}`,
		},
		{name: "a report that cannot be read is left out", loaded: valid, storedErr: errors.New("disk on fire"), want: `{"ok":true,"worktree":"/repo",` + settings + `,` + runTest + `}`},
		{
			name: "change requests come before a settings problem", loaded: runner.Loaded{Root: root}, loadErr: &runner.Error{Code: runner.SettingsInvalid, Err: errors.New("bad key")}, stored: askedOnce,
			want: `{"ok":false,"worktree":"/repo","settings":{"found":true,"valid":false,"tests":[],"warnings":[]},
				"report":{"state":"draft","version":1,"changeRequests":["rename it"]},
				"error":{"code":"settings_invalid","message":"bad key"},
				"next":"A person asked for changes: \"rename it\". Fix .redpact/settings.json as error.message says, then run ` + "`redpact status`" + ` again."}`,
		},
		{
			name: "no settings file: no report either", loaded: runner.Loaded{Root: root}, loadErr: &runner.Error{Code: runner.NotSetup, Err: errors.New("missing")}, stored: askedOnce,
			want: `{"ok":false,"worktree":"/repo","settings":{"found":false,"valid":false,"tests":[],"warnings":[]},
				"error":{"code":"not_setup","message":"missing"},
				"next":"Redpact is not set up here. Tell the user; set it up only if they ask, as ` + "`redpact guide setup`" + ` describes."}`,
		},
		{
			name: "outside a worktree", loadErr: &runner.Error{Code: runner.NoWorktree, Err: errors.New("not a git repository")},
			want: `{"ok":false,"error":{"code":"no_worktree","message":"not a git repository"},"next":"Run redpact inside a git worktree."}`,
		},
		{
			name: "git cannot run", loadErr: &runner.Error{Code: runner.GitMissing, Err: errors.New("git cannot run")},
			want: `{"ok":false,"error":{"code":"git_missing","message":"git cannot run"},"next":"` + GitMissingNext + `"}`,
		},
		{name: "unexpected error", loadErr: errors.New("disk on fire"), want: `{"ok":false,"error":{"code":"internal","message":"disk on fire"}}`},
		{
			name:   "a workspace kept for the run only has no session services",
			loaded: runner.Loaded{Root: root, Settings: config.Settings{Tests: tests2, Workspace: &config.Workspace{Keep: config.KeepRun}}},
			want:   `{"ok":true,"worktree":"/repo",` + settings + `,` + runTest + `}`,
		},
		{
			name:     "a workspace kept for the session",
			loaded:   runner.Loaded{Root: root, Settings: config.Settings{Tests: tests2, Workspace: &config.Workspace{Keep: config.KeepSession}}},
			services: fakeSessionServices{services: map[string]map[int]string{"db": {5432: "127.0.0.1:49153"}}},
			want:     `{"ok":true,"worktree":"/repo",` + settings + `,"services":{"db":{"5432":"127.0.0.1:49153"}},` + runTest + `}`,
			wantList: []string{root},
		},
		{
			name:     "services that cannot be listed are a warning",
			loaded:   runner.Loaded{Root: root, Settings: config.Settings{Tests: tests2, Workspace: &config.Workspace{Keep: config.KeepSession}}},
			services: fakeSessionServices{err: errors.New("engine hung")},
			want:     `{"ok":true,"worktree":"/repo",` + settings + `,` + runTest + `,"warning":"cannot list session services: engine hung"}`,
			wantList: []string{root},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			s.worktrees.loaded, s.worktrees.err = tt.loaded, tt.loadErr
			if !tt.stored.IsZero() {
				s.reports.stored = map[string]report.Report{id: tt.stored}
			}
			s.reports.storedErr = tt.storedErr
			*s.services = tt.services
			resp := s.do(t, http.MethodGet, "/api/v1/checkouts/aaaaaaaaaaaa/status", "", nil)
			body := readBody(t, resp)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status %d: %s", resp.StatusCode, body)
			}
			sameJSON(t, json.RawMessage(body), tt.want)
			if !slices.Equal(s.worktrees.asked, []string{"/wt/a"}) {
				t.Fatalf("settings read for %v, want the checkout's path", s.worktrees.asked)
			}
			if !slices.Equal(s.services.got, tt.wantList) {
				t.Fatalf("services listed for %v, want %v", s.services.got, tt.wantList)
			}
		})
	}
}

func TestStatusOfAnUnknownCheckout(t *testing.T) {
	s := newServer(t, nil)
	resp := s.do(t, http.MethodGet, "/api/v1/checkouts/bbbbbbbbbbbb/status", "", nil)
	if body := readBody(t, resp); resp.StatusCode != http.StatusNotFound || !strings.Contains(body, `"not_found"`) {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	if len(s.worktrees.asked) != 0 || len(s.services.got) != 0 {
		t.Fatalf("settings read for %v, services listed for %v", s.worktrees.asked, s.services.got)
	}
}

func TestStoredStatus(t *testing.T) {
	if got := storedStatus(report.Report{}, evidence.SourceState{}); got.Report != nil || got.AskedByRedpact != nil {
		t.Fatalf("a report nobody wrote to = %+v, want none", got)
	}
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	code := evidence.SourceState{Commit: "c1", Tree: "t1"}
	moved := evidence.SourceState{Commit: "c2", Tree: "t2"}
	stored := report.Report{
		Version: 1, Summary: &report.Summary{Text: "s", At: at, Source: code},
		Delivery: &evidence.Delivery{State: evidence.DeliveryStateConflict, How: evidence.HowMerge, Into: "main", Head: "c1", Version: 1},
	}
	if got := storedStatus(stored, moved); got.Report == nil || got.Report.Delivery != nil || got.Report.State != evidence.ReportStateReview || got.Report.ChangeRequests == nil {
		t.Fatalf("once the code moved: %+v, want review without the delivery", got.Report)
	}
}

// The answer status prints is the one schema/status-output.schema.json
// declares, report and delivery and all.
func TestStatusOutputFollowsItsSchema(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	code := evidence.SourceState{Commit: "c1", Tree: "t1"}
	stored := report.Report{
		Version: 1, Summary: &report.Summary{Text: "s", At: at, Source: code}, SubmittedAt: at, UpdatedAt: at,
		Delivery: &evidence.Delivery{State: evidence.DeliveryStatePROpen, How: evidence.HowPR, Into: "main", Head: "c1", Version: 1, At: at, URL: "https://example.com/pr/1"},
	}
	known := storedStatus(stored, code)
	known.Services = map[string]map[int]string{"db": {5432: "127.0.0.1:1"}}
	loaded := runner.Loaded{Root: "/repo", Settings: config.Settings{Tests: map[string]config.Def{"unit": {}}}}
	s, got := schemaAndOutput(t, "status-output.schema.json", statusOf(loaded, nil, known, defaultStyle))
	declares(t, "status", s, got)
	props := s["properties"].(map[string]any)
	declares(t, "status settings", props["settings"].(map[string]any), got["settings"].(map[string]any))
	declares(t, "status report", props["report"].(map[string]any), got["report"].(map[string]any))
	declares(t, "status delivery", s["$defs"].(map[string]any)["delivery"].(map[string]any), got["report"].(map[string]any)["delivery"].(map[string]any))

	// Every error code status answers with is one the schema lists.
	codes := props["error"].(map[string]any)["properties"].(map[string]any)["code"].(map[string]any)["enum"].([]any)
	for _, code := range []runner.Code{runner.NoWorktree, runner.GitMissing, runner.NotSetup, runner.SettingsInvalid} {
		out := statusOf(runner.Loaded{}, &runner.Error{Code: code, Err: errors.New("x")}, statusKnown{}, defaultStyle)
		if !slices.Contains(codes, any(out.Error.Code)) {
			t.Errorf("status: error code %q is not in the schema", out.Error.Code)
		}
	}
	if out := statusOf(runner.Loaded{}, errors.New("x"), statusKnown{}, defaultStyle); !slices.Contains(codes, any(out.Error.Code)) {
		t.Errorf("status: error code %q is not in the schema", out.Error.Code)
	}
}

// declares checks that a schema declares every key of an output object and
// that the output has every key the schema requires.
func declares(t *testing.T, where string, schema, output map[string]any) {
	t.Helper()
	props := schema["properties"].(map[string]any)
	for key := range output {
		if _, ok := props[key]; !ok {
			t.Errorf("%s: the output has %q, which the schema does not declare", where, key)
		}
	}
	required, _ := schema["required"].([]any)
	for _, key := range required {
		if _, ok := output[key.(string)]; !ok {
			t.Errorf("%s: the schema requires %q, which the output lacks", where, key)
		}
	}
}

func TestClientStatus(t *testing.T) {
	asked := []string{"POST /api/v1/checkouts", "GET /api/v1/checkouts/abc/status"}
	tests := []struct {
		name      string
		dir       string
		status    int
		body      string
		want      StatusAnswer
		wantPaths []string
		callErr   bool
	}{
		{
			name: "an answer", dir: "/wt", status: 200, body: `{"ok":true,"worktree":"/wt","report":{"state":"review","version":1,"changeRequests":[]},"warning":"cannot list session services: x"}`,
			want:      StatusAnswer{StatusOutput: StatusOutput{OK: true, Worktree: "/wt", Report: &StatusReport{State: evidence.ReportStateReview, Version: 1, ChangeRequests: []string{}}}, Warning: "cannot list session services: x"},
			wantPaths: asked,
		},
		{
			name: "a refusal is an answer too", dir: "/wt", status: 404, body: `{"error":{"code":"not_found","message":"unknown checkout"}}`,
			want:      StatusAnswer{StatusOutput: StatusOutput{Error: &Problem{Code: "not_found", Message: "unknown checkout"}}},
			wantPaths: asked,
		},
		{
			name: "a folder outside a repository", dir: "/tmp",
			want:      StatusAnswer{StatusOutput: StatusOutput{Error: &Problem{Code: "no_worktree", Message: "no git repository at /tmp"}, Next: "Run redpact inside a git worktree."}},
			wantPaths: []string{"POST /api/v1/checkouts"},
		},
		{
			name: "a git that cannot run", dir: "/nogit",
			want:      StatusAnswer{StatusOutput: StatusOutput{Error: &Problem{Code: "git_missing", Message: "git cannot run"}, Next: GitMissingNext}},
			wantPaths: []string{"POST /api/v1/checkouts"},
		},
		{name: "no JSON is an error", dir: "/wt", status: 502, body: `bad gateway`, callErr: true, wantPaths: asked},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt := &setupRuntime{status: tt.status, body: tt.body}
			out, err := rt.start(t).Status(context.Background(), tt.dir)
			if !slices.Equal(rt.paths, tt.wantPaths) {
				t.Errorf("paths %q, want %q", rt.paths, tt.wantPaths)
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
			want, _ := json.Marshal(tt.want)
			sameJSON(t, out, string(want))
		})
	}
}
