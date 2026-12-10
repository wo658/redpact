package cli

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/api"
)

type fakeReleaser struct {
	got string
	out api.ReleaseOutput
	err error
}

func (f *fakeReleaser) Release(_ context.Context, dir string) (api.ReleaseOutput, error) {
	f.got = dir
	return f.out, f.err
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
			name:     "prints the runtime's answer",
			releaser: &fakeReleaser{out: api.ReleaseOutput{OK: true, Worktree: "/wt", CheckoutID: "c1", Volumes: &[]string{"v"}, Next: &api.Next{Guide: "Released"}}},
			wantNext: "Released",
		},
		{
			name:     "a refusal exits as the environment",
			releaser: &fakeReleaser{out: api.ReleaseOutput{Error: &api.Problem{Code: "busy", Message: "in use"}, Next: &api.Next{Guide: "Wait"}}},
			wantCode: ExitEnv,
			wantErr:  "busy",
			wantNext: "Wait",
		},
		{
			name:     "outside a worktree is an input problem",
			releaser: &fakeReleaser{out: api.ReleaseOutput{Error: &api.Problem{Code: "no_worktree", Message: "not a git repository"}}},
			wantCode: ExitInput,
			wantErr:  "no_worktree",
		},
		{
			name:     "the runtime cannot be reached",
			releaser: &fakeReleaser{err: errors.New("cannot reach the runtime")},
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
			var stdout, stderr strings.Builder
			code := Run(context.Background(), args, Env{Dir: "/wt/sub", Stdout: &stdout, Stderr: &stderr, Releaser: tt.releaser})
			if code != tt.wantCode {
				t.Fatalf("exit %d, want %d: %s", code, tt.wantCode, stdout.String())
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
			nextObj, _ := out["next"].(map[string]any)
			next, _ := nextObj["guide"].(string)
			if !strings.Contains(next, tt.wantNext) {
				t.Errorf("next = %q, want %q in it", next, tt.wantNext)
			}
		})
	}
}

func TestReleaseWithoutADataFolder(t *testing.T) {
	var stdout, stderr strings.Builder
	if code := Run(context.Background(), []string{"release"}, Env{Dir: "/wt", Stdout: &stdout, Stderr: &stderr}); code != ExitEnv || !strings.Contains(stdout.String(), `"internal"`) {
		t.Fatalf("without a releaser: %d %s", code, stdout.String())
	}
}
