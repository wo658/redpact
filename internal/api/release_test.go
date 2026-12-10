package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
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
			// A release that went says so in its lists; a refusal points
			// at the manual's table of the codes.
			next, _ := out["next"].(map[string]any)
			if (tt.wantErr == "") != (next == nil) || (next != nil && next["guide"] != GuideErrors) {
				t.Errorf("next = %v with error %q", out["next"], tt.wantErr)
			}
		})
	}
}
