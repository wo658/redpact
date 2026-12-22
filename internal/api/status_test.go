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
	started  []string
	services runner.KeptServices
	err      error
}

func (f *fakeSessionServices) List(_ context.Context, root string) (runner.KeptServices, error) {
	f.got = append(f.got, root)
	return f.services, f.err
}

func (f *fakeSessionServices) Start(_ context.Context, root string) (runner.KeptServices, error) {
	f.started = append(f.started, root)
	return f.services, f.err
}

func TestStartServices(t *testing.T) {
	refused := func(code runner.SessionCode) error { return &runner.SessionError{Code: code, Err: errors.New("why")} }
	tests := []struct {
		name       string
		services   fakeSessionServices
		wantStatus int
		want       string
	}{
		{
			name:       "answers the addresses read after the start",
			services:   fakeSessionServices{services: runner.KeptServices{Running: map[string]map[int]string{"db": {5432: "127.0.0.1:49200"}}}},
			wantStatus: http.StatusOK, want: `{"services":{"db":{"5432":"127.0.0.1:49200"}}}`,
		},
		{name: "a run holds the session", services: fakeSessionServices{err: refused(runner.SessionBusy)}, wantStatus: http.StatusConflict, want: `{"error":{"code":"busy","message":"why"}}`},
		{name: "docker is not running", services: fakeSessionServices{err: refused(runner.SessionEngineFailed)}, wantStatus: http.StatusServiceUnavailable, want: `{"error":{"code":"docker_unavailable","message":"why"}}`},
		{name: "a service does not get ready", services: fakeSessionServices{err: refused(runner.SessionNotReady)}, wantStatus: http.StatusInternalServerError, want: `{"error":{"code":"not_ready","message":"why"}}`},
		{name: "anything else", services: fakeSessionServices{err: errors.New("why")}, wantStatus: http.StatusInternalServerError, want: `{"error":{"code":"internal","message":"why"}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			*s.services = tt.services
			resp := s.do(t, http.MethodPost, "/api/v1/checkouts/aaaaaaaaaaaa/services:start", "", nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status %d, want %d: %s", resp.StatusCode, tt.wantStatus, body)
			}
			sameJSON(t, json.RawMessage(body), tt.want)
			if !slices.Equal(s.services.started, []string{"/wt/a"}) {
				t.Fatalf("started for %v, want the checkout's path", s.services.started)
			}
		})
	}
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
		{name: "valid settings", loaded: valid, want: `{"ok":true,"worktree":"/repo",` + settings + `}`},
		{
			name:   "valid settings with warnings",
			loaded: runner.Loaded{Root: root, Settings: valid.Settings, Warnings: []string{"w"}},
			want:   `{"ok":true,"worktree":"/repo","settings":{"found":true,"valid":true,"tests":["api","unit"],"warnings":["w"]}}`,
		},
		{
			name: "a report in review", loaded: valid, stored: inReview,
			want: `{"ok":true,"worktree":"/repo",` + settings + `,"report":{"state":"review","version":2,"changeRequests":[]}}`,
		},
		{
			name: "open change requests come first", loaded: valid, stored: asked,
			want: `{"ok":true,"worktree":"/repo",` + settings + `,"report":{"state":"draft","version":1,"changeRequests":["rename it","add a test"]}}`,
		},
		{
			name:   "the repository says how to write the report",
			loaded: runner.Loaded{Root: root, Settings: config.Settings{Tests: tests2, Report: config.Report{Language: "ko", Format: config.FormatHTML}}}, stored: askedOnce,
			want: `{"ok":true,"worktree":"/repo",` + settings + `,"report":{"state":"draft","version":1,"changeRequests":["rename it"]}}`,
		},
		{name: "a report that cannot be read is left out", loaded: valid, storedErr: errors.New("disk on fire"), want: `{"ok":true,"worktree":"/repo",` + settings + `}`},
		{
			name: "change requests come before a settings problem", loaded: runner.Loaded{Root: root}, loadErr: &runner.Error{Code: runner.SettingsInvalid, Err: errors.New("bad key")}, stored: askedOnce,
			want: `{"ok":false,"worktree":"/repo","settings":{"found":true,"valid":false,"tests":[],"warnings":[]},
				"report":{"state":"draft","version":1,"changeRequests":["rename it"]},
				"error":{"code":"settings_invalid","message":"bad key"}}`,
		},
		{
			name: "no settings file: no report either", loaded: runner.Loaded{Root: root}, loadErr: &runner.Error{Code: runner.NotSetup, Err: errors.New("missing")}, stored: askedOnce,
			want: `{"ok":false,"worktree":"/repo","settings":{"found":false,"valid":false,"tests":[],"warnings":[]},
				"error":{"code":"not_setup","message":"missing"}}`,
		},
		{
			name: "outside a worktree", loadErr: &runner.Error{Code: runner.NoWorktree, Err: errors.New("not a git repository")},
			want: `{"ok":false,"error":{"code":"no_worktree","message":"not a git repository"}}`,
		},
		{
			name: "git cannot run", loadErr: &runner.Error{Code: runner.GitMissing, Err: errors.New("git cannot run")},
			want: `{"ok":false,"error":{"code":"git_missing","message":"git cannot run"}}`,
		},
		{name: "unexpected error", loadErr: errors.New("disk on fire"), want: `{"ok":false,"error":{"code":"internal","message":"disk on fire"}}`},
		{
			name:   "a workspace kept for the run only has no session services",
			loaded: runner.Loaded{Root: root, Settings: config.Settings{Tests: tests2, Workspace: &config.Workspace{Keep: config.KeepRun}}},
			want:   `{"ok":true,"worktree":"/repo",` + settings + `}`,
		},
		{
			name:     "a workspace kept for the session",
			loaded:   runner.Loaded{Root: root, Settings: config.Settings{Tests: tests2, Workspace: &config.Workspace{Keep: config.KeepSession}}},
			services: fakeSessionServices{services: runner.KeptServices{Running: map[string]map[int]string{"db": {5432: "127.0.0.1:49153"}}, Stopped: []string{"redis"}}},
			want:     `{"ok":true,"worktree":"/repo",` + settings + `,"services":{"db":{"5432":"127.0.0.1:49153"}},"stoppedServices":["redis"]}`,
			wantList: []string{root},
		},
		{
			name:     "services that cannot be listed are a warning",
			loaded:   runner.Loaded{Root: root, Settings: config.Settings{Tests: tests2, Workspace: &config.Workspace{Keep: config.KeepSession}}},
			services: fakeSessionServices{err: errors.New("engine hung")},
			want:     `{"ok":true,"worktree":"/repo",` + settings + `,"warning":"cannot list session services: engine hung"}`,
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
	if got := storedStatus(report.Report{}, evidence.SourceState{}); got.Report != nil {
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
