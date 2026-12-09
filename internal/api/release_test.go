package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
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
			resp := s.do(t, http.MethodPost, "/api/v1/checkouts/aaaaaaaaaaaa:release", "", nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status %d, want %d: %s", resp.StatusCode, tt.wantStatus, body)
			}
			if s.releaser.got != "/wt/a" {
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

func TestReleaseOfAnUnknownCheckout(t *testing.T) {
	s := newServer(t, nil)
	resp := s.do(t, http.MethodPost, "/api/v1/checkouts/bbbbbbbbbbbb:release", "", nil)
	if body := readBody(t, resp); resp.StatusCode != http.StatusNotFound || !strings.Contains(body, `"not_found"`) {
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

// The CLI releases through the checkout holding its folder, as the web
// does through a checkout it shows.
func TestClientRelease(t *testing.T) {
	asked := []string{"POST /api/v1/checkouts", "POST /api/v1/checkouts/abc:release"}
	tests := []struct {
		name      string
		dir       string
		status    int
		body      string
		wantOK    bool
		wantErr   string
		wantNext  string
		wantPaths []string
		callErr   bool
	}{
		{name: "released", dir: "/wt", status: 200, body: `{"ok":true,"worktree":"/wt"}`, wantOK: true, wantPaths: asked},
		{name: "a release error is an answer", dir: "/wt", status: 409, body: `{"ok":false,"error":{"code":"busy","message":"in use"},"next":"Wait"}`, wantErr: "busy", wantPaths: asked},
		{name: "a refusal is an answer too", dir: "/wt", status: 401, body: `{"error":{"code":"unauthorized","message":"no"}}`, wantErr: "unauthorized", wantPaths: asked},
		{name: "a folder outside a repository", dir: "/tmp", wantErr: "no_worktree", wantNext: "inside the worktree", wantPaths: []string{"POST /api/v1/checkouts"}},
		{name: "a git that cannot run", dir: "/nogit", wantErr: "git_missing", wantNext: GitMissingNext, wantPaths: []string{"POST /api/v1/checkouts"}},
		{name: "no JSON is an error", dir: "/wt", status: 502, body: `bad gateway`, callErr: true, wantPaths: asked},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt := &setupRuntime{status: tt.status, body: tt.body}
			out, err := rt.start(t).Release(context.Background(), tt.dir)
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
			if out.OK != tt.wantOK || (tt.wantErr != "" && (out.Error == nil || out.Error.Code != tt.wantErr)) || !strings.Contains(out.Next, tt.wantNext) {
				t.Fatalf("output %+v", out)
			}
		})
	}
}
