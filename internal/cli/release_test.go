package cli

import (
	"context"
	"errors"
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
		name     string
		releaser *fakeReleaser
		args     []string
		wantCode int
		wantErr  string
		wantNext string
	}{
		{
			name:     "removes the volume",
			releaser: &fakeReleaser{released: runner.Released{Worktree: "/wt", Checkout: "c1", Volumes: []string{"redpact-h-c1-ws"}}},
			wantNext: "fresh copy",
		},
		{
			name:     "nothing to remove",
			releaser: &fakeReleaser{released: runner.Released{Worktree: "/wt", Checkout: "c1", Volumes: []string{}}},
			wantNext: "nothing to release",
		},
		{
			name:     "a run is using it",
			releaser: &fakeReleaser{err: &runner.ReleaseError{Code: runner.ReleaseBusy, Err: errors.New("in use")}},
			wantCode: ExitEnv,
			wantErr:  "busy",
			wantNext: "Wait for the run",
		},
		{
			name: "removes some, not all",
			releaser: &fakeReleaser{
				released: runner.Released{Worktree: "/wt", Checkout: "c1", Containers: []string{"b"}, Volumes: []string{},
					Failed: []runner.Failure{{Name: "a", Err: errors.New("engine said no")}, {Name: "redpact-h-c1-ws", Err: errors.New("in use")}}},
				err: &runner.ReleaseError{Code: runner.ReleasePartial, Err: errors.New("could not remove 2")},
			},
			wantCode: ExitEnv,
			wantErr:  "partial",
			wantNext: "again",
		},
		{
			name:     "outside a worktree",
			releaser: &fakeReleaser{err: &runner.ReleaseError{Code: runner.ReleaseNoWorktree, Err: errors.New("not a git repository")}},
			wantCode: ExitInput,
			wantErr:  "no_worktree",
		},
		{
			name:     "docker is not running",
			releaser: &fakeReleaser{err: &runner.ReleaseError{Code: runner.ReleaseEngineFailed, Err: errors.New("cannot connect")}},
			wantCode: ExitEnv,
			wantErr:  "docker_unavailable",
			wantNext: "start Docker",
		},
		{
			name:     "anything else",
			releaser: &fakeReleaser{err: errors.New("disk full")},
			wantCode: ExitEnv,
			wantErr:  "internal",
		},
		{
			name:     "takes no arguments",
			releaser: &fakeReleaser{},
			args:     []string{"now"},
			wantCode: ExitInput,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"release"}, tt.args...)
			if tt.args != nil {
				var stdout, stderr strings.Builder
				code := Run(context.Background(), args, Env{Dir: "/wt/sub", Stdout: &stdout, Stderr: &stderr, Releaser: tt.releaser})
				if code != tt.wantCode || stdout.Len() != 0 || tt.releaser.got != "" {
					t.Fatalf("code %d, stdout %q, released %q", code, stdout.String(), tt.releaser.got)
				}
				return
			}
			out := outputOf(t, args, Env{Dir: "/wt/sub", Releaser: tt.releaser})
			if tt.releaser.got != "/wt/sub" {
				t.Errorf("released %q", tt.releaser.got)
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

func TestReleaseExitCodes(t *testing.T) {
	r := &fakeReleaser{err: &runner.ReleaseError{Code: runner.ReleaseBusy, Err: errors.New("in use")}}
	var stdout, stderr strings.Builder
	if code := Run(context.Background(), []string{"release"}, Env{Dir: "/wt", Stdout: &stdout, Stderr: &stderr, Releaser: r}); code != ExitEnv {
		t.Fatalf("busy exits %d", code)
	}
	var none strings.Builder
	if code := Run(context.Background(), []string{"release"}, Env{Dir: "/wt", Stdout: &none, Stderr: &stderr}); code != ExitEnv || !strings.Contains(none.String(), `"internal"`) {
		t.Fatalf("without a releaser: %d %s", code, none.String())
	}
}

func TestReleaseOutputFollowsItsSchema(t *testing.T) {
	s := schema(t, "release-output.schema.json")
	ok := outputOf(t, []string{"release"}, Env{Dir: "/wt", Releaser: &fakeReleaser{released: runner.Released{Worktree: "/wt", Checkout: "c1", Volumes: []string{"v"}}}})
	declared(t, "release", s, ok)
	then, _ := s["then"].(map[string]any)
	for _, key := range then["required"].([]any) {
		if _, present := ok[key.(string)]; !present {
			t.Errorf("release: the schema requires %q, which the output lacks", key)
		}
	}
	failed := outputOf(t, []string{"release"}, Env{Dir: "/wt", Releaser: &fakeReleaser{err: errors.New("x")}})
	declared(t, "release error", s, failed)
	partial := outputOf(t, []string{"release"}, Env{Dir: "/wt", Releaser: &fakeReleaser{
		released: runner.Released{Worktree: "/wt", Checkout: "c1", Containers: []string{}, Volumes: []string{}, Failed: []runner.Failure{{Name: "v", Err: errors.New("in use")}}},
		err:      &runner.ReleaseError{Code: runner.ReleasePartial, Err: errors.New("could not remove 1")},
	}})
	declared(t, "release partial", s, partial)
	if _, ok := partial["failed"]; !ok {
		t.Fatalf("partial output has no failed: %v", partial)
	}
	item := s["properties"].(map[string]any)["failed"].(map[string]any)["items"].(map[string]any)
	declared(t, "release failed item", item, partial["failed"].([]any)[0].(map[string]any))
	props := s["properties"].(map[string]any)
	codes := props["error"].(map[string]any)["properties"].(map[string]any)["code"].(map[string]any)["enum"].([]any)
	for _, code := range releaseCodes {
		if !slices.Contains(codes, any(code)) {
			t.Errorf("error code %q is not in the schema", code)
		}
	}
	if len(codes) != len(releaseCodes) {
		t.Errorf("the schema lists %d error codes, the command knows %d", len(codes), len(releaseCodes))
	}
}
