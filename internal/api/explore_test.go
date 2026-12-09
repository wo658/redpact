package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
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

func TestExplorationsOfAnUnknownCheckout(t *testing.T) {
	const at = "/api/v1/agent/checkouts/bbbbbbbbbbbb/exploration"
	for _, tt := range []struct{ method, path string }{{"GET", at}, {"POST", at + ":start"}, {"POST", at + ":addRequest"}, {"POST", at + ":finish"}} {
		s := newServer(t, nil)
		resp := s.do(t, tt.method, tt.path, `{"title":"t","result":"pass","request":{"method":"GET"}}`, nil)
		if body := readBody(t, resp); resp.StatusCode != http.StatusNotFound || !strings.Contains(body, `"not_found"`) {
			t.Fatalf("%s %s: status %d: %s", tt.method, tt.path, resp.StatusCode, body)
		}
		if len(s.explorer.calls) != 0 {
			t.Fatalf("%s: asked the explorer %q", tt.path, s.explorer.calls)
		}
	}
}

// The client finds the checkout holding its folder, then asks about its
// exploration.
func TestClientExplorations(t *testing.T) {
	const at = "/api/v1/agent/checkouts/abc/exploration"
	tests := []struct {
		name      string
		dir       string
		status    int
		body      string
		call      func(Client, string) (ExploreOutput, error)
		wantPaths []string
		wantReq   string
		wantErr   string
		callErr   bool
	}{
		{
			name: "state", dir: "/wt", status: 200, body: `{"ok":true,"active":true}`,
			call: func(c Client, dir string) (ExploreOutput, error) {
				return c.ExplorationState(context.Background(), dir)
			},
			wantPaths: []string{"POST /api/v1/checkouts", "GET " + at}, wantReq: `null`,
		},
		{
			name: "start", dir: "/wt", status: 200, body: `{"ok":true}`,
			call: func(c Client, dir string) (ExploreOutput, error) {
				return c.StartExploration(context.Background(), dir, "one")
			},
			wantPaths: []string{"POST /api/v1/checkouts", "POST " + at + ":start"}, wantReq: `{"title":"one"}`,
		},
		{
			name: "a request", dir: "/wt", status: 200, body: `{"ok":true}`,
			call: func(c Client, dir string) (ExploreOutput, error) {
				return c.AddExploredRequest(context.Background(), dir, evidence.Exchange{Method: "GET", Path: "/", Status: "200", DurationMS: 3})
			},
			wantPaths: []string{"POST /api/v1/checkouts", "POST " + at + ":addRequest"},
			wantReq:   `{"request":{"durationMs":3,"method":"GET","path":"/","request":"","response":"","status":"200"}}`,
		},
		{
			name: "finish refused is an answer", dir: "/wt", status: 409, body: `{"ok":false,"error":{"code":"not_active","message":"start an exploration first"}}`,
			call: func(c Client, dir string) (ExploreOutput, error) {
				return c.FinishExploration(context.Background(), dir, "pass", "n")
			},
			wantPaths: []string{"POST /api/v1/checkouts", "POST " + at + ":finish"}, wantReq: `{"note":"n","result":"pass"}`, wantErr: "not_active",
		},
		{
			name: "a folder outside a repository", dir: "/tmp",
			call: func(c Client, dir string) (ExploreOutput, error) {
				return c.StartExploration(context.Background(), dir, "one")
			},
			wantPaths: []string{"POST /api/v1/checkouts"}, wantReq: `null`, wantErr: "no_worktree",
		},
		{
			name: "a git that cannot run", dir: "/nogit",
			call: func(c Client, dir string) (ExploreOutput, error) {
				return c.ExplorationState(context.Background(), dir)
			},
			wantPaths: []string{"POST /api/v1/checkouts"}, wantReq: `null`, wantErr: "git_missing",
		},
		{
			name: "no JSON is an error", dir: "/wt", status: 502, body: `bad gateway`,
			call: func(c Client, dir string) (ExploreOutput, error) {
				return c.ExplorationState(context.Background(), dir)
			},
			wantPaths: []string{"POST /api/v1/checkouts", "GET " + at}, wantReq: `null`, callErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt := &setupRuntime{status: tt.status, body: tt.body}
			out, err := tt.call(rt.start(t), tt.dir)
			if !slices.Equal(rt.paths, tt.wantPaths) {
				t.Errorf("paths %q, want %q", rt.paths, tt.wantPaths)
			}
			if got, _ := json.Marshal(rt.sent); string(got) != tt.wantReq {
				t.Fatalf("request = %s, want %s", got, tt.wantReq)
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
			if (tt.wantErr == "" && !out.OK) || (tt.wantErr != "" && (out.Error == nil || out.Error.Code != tt.wantErr)) {
				t.Fatalf("output %+v", out)
			}
		})
	}
}
