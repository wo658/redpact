package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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
	tests := []struct {
		name       string
		explorer   fakeExplorer
		path       string
		body       string
		wantStatus int
		wantCall   string
		wantActive *bool
		wantErr    string
		wantMsg    string
	}{
		{name: "state", explorer: fakeExplorer{active: true}, path: "/api/agent/explorations/state", body: `{"dir":"/wt"}`, wantStatus: http.StatusOK, wantCall: "active /wt", wantActive: new(true)},
		{name: "state without a session", path: "/api/agent/explorations/state", body: `{"dir":"/wt"}`, wantStatus: http.StatusOK, wantCall: "active /wt", wantActive: new(false)},
		{name: "start", path: "/api/agent/explorations/start", body: `{"dir":"/wt","title":"waiting list"}`, wantStatus: http.StatusOK, wantCall: "start /wt waiting list"},
		{name: "a request", path: "/api/agent/explorations/requests", body: `{"dir":"/wt","request":{"method":"POST","path":"/wait","status":"409"}}`, wantStatus: http.StatusOK, wantCall: "add /wt"},
		{name: "finish", path: "/api/agent/explorations/finish", body: `{"dir":"/wt","result":"fail","note":"twice"}`, wantStatus: http.StatusOK, wantCall: "finish /wt fail twice"},
		{
			name: "outside a worktree", explorer: fakeExplorer{err: &runner.ExploreError{Code: runner.ExploreNoWorktree, Err: errors.New("run redpact explore inside a git worktree: no")}},
			path: "/api/agent/explorations/state", body: `{"dir":"/tmp"}`, wantStatus: http.StatusBadRequest, wantCall: "active /tmp",
			wantErr: "no_worktree", wantMsg: "run redpact explore inside a git worktree: no",
		},
		{
			name: "start twice", explorer: fakeExplorer{err: &runner.ExploreError{Code: runner.ExploreActive, Err: errors.New("finish the active exploration first")}},
			path: "/api/agent/explorations/start", body: `{"dir":"/wt","title":"two"}`, wantStatus: http.StatusConflict, wantCall: "start /wt two",
			wantErr: "active", wantMsg: "finish the active exploration first",
		},
		{
			name: "finish without a session", explorer: fakeExplorer{err: &runner.ExploreError{Code: runner.ExploreNotActive, Err: errors.New("start an exploration first")}},
			path: "/api/agent/explorations/finish", body: `{"dir":"/wt","result":"pass"}`, wantStatus: http.StatusConflict, wantCall: "finish /wt pass ",
			wantErr: "not_active", wantMsg: "start an exploration first",
		},
		{
			name: "the store fails", explorer: fakeExplorer{err: errors.New("disk full")},
			path: "/api/agent/explorations/requests", body: `{"dir":"/wt","request":{"method":"GET","path":"/"}}`, wantStatus: http.StatusInternalServerError, wantCall: "add /wt",
			wantErr: "internal", wantMsg: "disk full",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			*s.explorer = tt.explorer
			resp := s.do(t, http.MethodPost, tt.path, tt.body, nil)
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

func TestExplorationsNeedAnAbsoluteFolder(t *testing.T) {
	for _, path := range []string{"/api/agent/explorations/state", "/api/agent/explorations/start", "/api/agent/explorations/requests", "/api/agent/explorations/finish"} {
		s := newServer(t, nil)
		resp := s.do(t, http.MethodPost, path, `{"dir":"wt","title":"t","result":"pass","request":{"method":"GET"}}`, nil)
		if body := readBody(t, resp); resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, "invalid_request") {
			t.Fatalf("%s: status %d: %s", path, resp.StatusCode, body)
		}
		if len(s.explorer.calls) != 0 {
			t.Fatalf("%s: asked the explorer %q", path, s.explorer.calls)
		}
	}
}

func TestClientExplorations(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		body     string
		call     func(Client) (ExploreOutput, error)
		wantPath string
		wantReq  string
		wantErr  string
		callErr  bool
	}{
		{
			name: "state", status: 200, body: `{"ok":true,"active":true}`,
			call:     func(c Client) (ExploreOutput, error) { return c.ExplorationState(context.Background(), "/wt") },
			wantPath: "/api/agent/explorations/state", wantReq: `{"dir":"/wt"}`,
		},
		{
			name: "start", status: 200, body: `{"ok":true}`,
			call:     func(c Client) (ExploreOutput, error) { return c.StartExploration(context.Background(), "/wt", "one") },
			wantPath: "/api/agent/explorations/start", wantReq: `{"dir":"/wt","title":"one"}`,
		},
		{
			name: "a request", status: 200, body: `{"ok":true}`,
			call: func(c Client) (ExploreOutput, error) {
				return c.AddExploredRequest(context.Background(), "/wt", evidence.Exchange{Method: "GET", Path: "/", Status: "200", DurationMS: 3})
			},
			wantPath: "/api/agent/explorations/requests", wantReq: `{"dir":"/wt","request":{"method":"GET","path":"/","status":"200","request":"","response":"","durationMs":3}}`,
		},
		{
			name: "finish refused is an answer", status: 409, body: `{"ok":false,"error":{"code":"not_active","message":"start an exploration first"}}`,
			call: func(c Client) (ExploreOutput, error) {
				return c.FinishExploration(context.Background(), "/wt", "pass", "n")
			},
			wantPath: "/api/agent/explorations/finish", wantReq: `{"dir":"/wt","result":"pass","note":"n"}`, wantErr: "not_active",
		},
		{
			name: "no JSON is an error", status: 502, body: `bad gateway`,
			call:     func(c Client) (ExploreOutput, error) { return c.ExplorationState(context.Background(), "/wt") },
			wantPath: "/api/agent/explorations/state", wantReq: `{"dir":"/wt"}`, callErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var raw json.RawMessage
				_ = json.NewDecoder(r.Body).Decode(&raw)
				got = string(raw)
				if r.Method != http.MethodPost || r.URL.Path != tt.wantPath {
					t.Errorf("%s %s", r.Method, r.URL.Path)
				}
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()
			out, err := tt.call(Client{Addr: strings.TrimPrefix(srv.URL, "http://"), Token: token})
			if got != tt.wantReq {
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
