package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/runner"
)

type fakeReleaser struct {
	got      string
	released runner.Released
	err      error
}

func (f *fakeReleaser) Release(_ context.Context, dir string) (runner.Released, error) {
	f.got = dir
	return f.released, f.err
}

func TestRelease(t *testing.T) {
	tests := []struct {
		name       string
		releaser   fakeReleaser
		wantStatus int
		wantErr    string
		wantNext   string
	}{
		{
			name:       "removes the volume",
			releaser:   fakeReleaser{released: runner.Released{Worktree: "/wt", Checkout: "c1", Volumes: []string{"redpact-h-c1-ws"}}},
			wantStatus: http.StatusOK,
			wantNext:   "fresh copy",
		},
		{
			name:       "nothing to remove",
			releaser:   fakeReleaser{released: runner.Released{Worktree: "/wt", Checkout: "c1"}},
			wantStatus: http.StatusOK,
			wantNext:   "nothing to release",
		},
		{
			name:       "a run is using it",
			releaser:   fakeReleaser{err: &runner.ReleaseError{Code: runner.ReleaseBusy, Err: errors.New("in use")}},
			wantStatus: http.StatusConflict,
			wantErr:    "busy",
			wantNext:   "Wait for the run",
		},
		{
			name: "removes some, not all",
			releaser: fakeReleaser{
				released: runner.Released{Worktree: "/wt", Checkout: "c1", Containers: []string{"b"},
					Failed: []runner.Failure{{Name: "a", Err: errors.New("engine said no")}, {Name: "redpact-h-c1-ws", Err: errors.New("in use")}}},
				err: &runner.ReleaseError{Code: runner.ReleasePartial, Err: errors.New("could not remove 2")},
			},
			wantStatus: http.StatusInternalServerError,
			wantErr:    "partial",
			wantNext:   "again",
		},
		{
			name:       "outside a worktree",
			releaser:   fakeReleaser{err: &runner.ReleaseError{Code: runner.ReleaseNoWorktree, Err: errors.New("not a git repository")}},
			wantStatus: http.StatusBadRequest,
			wantErr:    "no_worktree",
		},
		{
			name:       "docker is not running",
			releaser:   fakeReleaser{err: &runner.ReleaseError{Code: runner.ReleaseEngineFailed, Err: errors.New("cannot connect")}},
			wantStatus: http.StatusServiceUnavailable,
			wantErr:    "docker_unavailable",
			wantNext:   "start Docker",
		},
		{
			name:       "anything else",
			releaser:   fakeReleaser{err: errors.New("disk full")},
			wantStatus: http.StatusInternalServerError,
			wantErr:    "internal",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			*s.releaser = tt.releaser
			resp := s.do(t, http.MethodPost, "/api/releases", `{"dir":"/wt/sub"}`, nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status %d, want %d: %s", resp.StatusCode, tt.wantStatus, body)
			}
			if s.releaser.got != "/wt/sub" {
				t.Errorf("released %q", s.releaser.got)
			}
			var out map[string]any
			if err := json.Unmarshal([]byte(body), &out); err != nil {
				t.Fatal(err)
			}
			if tt.wantErr != "" {
				e, _ := out["error"].(map[string]any)
				if out["ok"] != false || e["code"] != tt.wantErr {
					t.Fatalf("output %v, want error %s", out, tt.wantErr)
				}
			} else if out["ok"] != true || out["worktree"] != "/wt" || out["checkoutId"] != "c1" || out["volumes"] == nil {
				t.Fatalf("output %v", out)
			}
			if tt.wantErr == "partial" {
				failed, _ := out["failed"].([]any)
				var first map[string]any
				if len(failed) > 0 {
					first, _ = failed[0].(map[string]any)
				}
				containers, _ := out["containers"].([]any)
				if len(failed) != 2 || first["name"] != "a" || first["message"] != "engine said no" ||
					out["worktree"] != "/wt" || len(containers) != 1 || out["volumes"] == nil {
					t.Fatalf("a partial release does not say what it did: %v", out)
				}
			}
			next, _ := out["next"].(string)
			if !strings.Contains(next, tt.wantNext) {
				t.Errorf("next = %q, want %q in it", next, tt.wantNext)
			}
		})
	}
}

func TestReleaseNeedsAnAbsoluteFolder(t *testing.T) {
	s := newServer(t, nil)
	resp := s.do(t, http.MethodPost, "/api/releases", `{"dir":"wt"}`, nil)
	if body := readBody(t, resp); resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, "invalid_request") {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	if s.releaser.got != "" {
		t.Fatalf("released %q", s.releaser.got)
	}
}

func TestReleaseOutputFollowsItsSchema(t *testing.T) {
	cases := map[string]fakeReleaser{
		"released": {released: runner.Released{Worktree: "/wt", Checkout: "c1", Volumes: []string{"v"}}},
		"error":    {err: errors.New("x")},
		"partial": {
			released: runner.Released{Worktree: "/wt", Checkout: "c1", Failed: []runner.Failure{{Name: "v", Err: errors.New("in use")}}},
			err:      &runner.ReleaseError{Code: runner.ReleasePartial, Err: errors.New("could not remove 1")},
		},
	}
	for name, f := range cases {
		_, out := releaseAnswer(f.released, f.err)
		s, got := schemaAndOutput(t, "release-output.schema.json", out)
		props := s["properties"].(map[string]any)
		for key := range got {
			if _, ok := props[key]; !ok {
				t.Errorf("%s: the output has %q, which the schema does not declare", name, key)
			}
		}
		if name == "released" {
			then, _ := s["then"].(map[string]any)
			for _, key := range then["required"].([]any) {
				if _, present := got[key.(string)]; !present {
					t.Errorf("released: the schema requires %q, which the output lacks", key)
				}
			}
		}
		if name == "partial" {
			item := props["failed"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
			for key := range got["failed"].([]any)[0].(map[string]any) {
				if _, ok := item[key]; !ok {
					t.Errorf("partial: a failed item has %q, which the schema does not declare", key)
				}
			}
		}
	}
	s, _ := schemaAndOutput(t, "release-output.schema.json", nil)
	codes := s["properties"].(map[string]any)["error"].(map[string]any)["properties"].(map[string]any)["code"].(map[string]any)["enum"].([]any)
	for _, code := range ReleaseCodes {
		if !slices.Contains(codes, any(code)) {
			t.Errorf("error code %q is not in the schema", code)
		}
	}
	if len(codes) != len(ReleaseCodes) {
		t.Errorf("the schema lists %d error codes, the API knows %d", len(codes), len(ReleaseCodes))
	}
}

func TestClientRelease(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantOK  bool
		wantErr string
		callErr bool
	}{
		{name: "released", status: 200, body: `{"ok":true,"worktree":"/wt"}`, wantOK: true},
		{name: "a release error is an answer", status: 409, body: `{"ok":false,"error":{"code":"busy","message":"in use"},"next":"Wait"}`, wantErr: "busy"},
		{name: "a refusal is an answer too", status: 401, body: `{"error":{"code":"unauthorized","message":"no"}}`, wantErr: "unauthorized"},
		{name: "no JSON is an error", status: 502, body: `bad gateway`, callErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var dir string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct{ Dir string }
				_ = json.NewDecoder(r.Body).Decode(&req)
				dir = req.Dir
				if r.Method != http.MethodPost || r.URL.Path != "/api/releases" {
					t.Errorf("%s %s", r.Method, r.URL.Path)
				}
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()
			c := Client{Addr: strings.TrimPrefix(srv.URL, "http://"), Token: token}
			out, err := c.Release(context.Background(), "/wt")
			if tt.callErr {
				if err == nil {
					t.Fatalf("no error: %+v", out)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if dir != "/wt" || out.OK != tt.wantOK || (tt.wantErr != "" && (out.Error == nil || out.Error.Code != tt.wantErr)) {
				t.Fatalf("dir %q, output %+v", dir, out)
			}
		})
	}
}
