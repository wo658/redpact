package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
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
