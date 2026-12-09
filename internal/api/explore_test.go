package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/runner"
)

type fakeExplorer struct {
	active bool
	err    error
	// calls names each call and what it got.
	calls []string
	added evidence.Exchange
}

func (f *fakeExplorer) Active(_ context.Context, dir string) (bool, error) {
	f.calls = append(f.calls, "active "+dir)
	return f.active, f.err
}

func (f *fakeExplorer) Start(_ context.Context, dir, title string) error {
	f.calls = append(f.calls, "start "+dir+" "+title)
	return f.err
}

func (f *fakeExplorer) Add(_ context.Context, dir string, entry evidence.Exchange) error {
	f.calls = append(f.calls, "add "+dir)
	f.added = entry
	return f.err
}

func (f *fakeExplorer) Finish(_ context.Context, dir, result, note string) error {
	f.calls = append(f.calls, "finish "+dir+" "+result+" "+note)
	return f.err
}

func TestExplorations(t *testing.T) {
	const at = "/api/v1/agent/checkouts/aaaaaaaaaaaa/exploration"
	tests := []struct {
		name       string
		explorer   fakeExplorer
		method     string
		path       string
		body       string
		wantStatus int
		wantCall   string
		wantActive *bool
		wantErr    string
		wantMsg    string
	}{
		{name: "state", explorer: fakeExplorer{active: true}, method: "GET", path: at, wantStatus: http.StatusOK, wantCall: "active /wt/a", wantActive: new(true)},
		{name: "state without a session", method: "GET", path: at, wantStatus: http.StatusOK, wantCall: "active /wt/a", wantActive: new(false)},
		{name: "start", method: "POST", path: at + ":start", body: `{"title":"waiting list"}`, wantStatus: http.StatusOK, wantCall: "start /wt/a waiting list"},
		{name: "a request", method: "POST", path: at + ":addRequest", body: `{"request":{"method":"POST","path":"/wait","status":"409"}}`, wantStatus: http.StatusOK, wantCall: "add /wt/a"},
		{name: "finish", method: "POST", path: at + ":finish", body: `{"result":"fail","note":"twice"}`, wantStatus: http.StatusOK, wantCall: "finish /wt/a fail twice"},
		{
			name: "outside a worktree", explorer: fakeExplorer{err: &runner.ExploreError{Code: runner.ExploreNoWorktree, Err: errors.New("run redpact explore inside a git worktree: no")}},
			method: "GET", path: at, wantStatus: http.StatusBadRequest, wantCall: "active /wt/a",
			wantErr: "no_worktree", wantMsg: "run redpact explore inside a git worktree: no",
		},
		{
			name: "start twice", explorer: fakeExplorer{err: &runner.ExploreError{Code: runner.ExploreActive, Err: errors.New("finish the active exploration first")}},
			method: "POST", path: at + ":start", body: `{"title":"two"}`, wantStatus: http.StatusConflict, wantCall: "start /wt/a two",
			wantErr: "active", wantMsg: "finish the active exploration first",
		},
		{
			name: "finish without a session", explorer: fakeExplorer{err: &runner.ExploreError{Code: runner.ExploreNotActive, Err: errors.New("start an exploration first")}},
			method: "POST", path: at + ":finish", body: `{"result":"pass"}`, wantStatus: http.StatusConflict, wantCall: "finish /wt/a pass ",
			wantErr: "not_active", wantMsg: "start an exploration first",
		},
		{
			name: "the store fails", explorer: fakeExplorer{err: errors.New("disk full")},
			method: "POST", path: at + ":addRequest", body: `{"request":{"method":"GET","path":"/"}}`, wantStatus: http.StatusInternalServerError, wantCall: "add /wt/a",
			wantErr: "internal", wantMsg: "disk full",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			*s.explorer = tt.explorer
			resp := s.do(t, tt.method, tt.path, tt.body, nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status %d, want %d: %s", resp.StatusCode, tt.wantStatus, body)
			}
			if len(s.explorer.calls) != 1 || s.explorer.calls[0] != tt.wantCall {
				t.Fatalf("calls = %q, want %q", s.explorer.calls, tt.wantCall)
			}
			var out ExploreOutput
			if err := json.Unmarshal([]byte(body), &out); err != nil {
				t.Fatal(err)
			}
			if tt.wantErr != "" {
				if out.OK || out.Error == nil || out.Error.Code != tt.wantErr || out.Error.Message != tt.wantMsg {
					t.Fatalf("answer = %s, want %s %q", body, tt.wantErr, tt.wantMsg)
				}
				return
			}
			if !out.OK || (tt.wantActive == nil) != (out.Active == nil) || (out.Active != nil && *out.Active != *tt.wantActive) {
				t.Fatalf("answer = %s", body)
			}
		})
	}
}
