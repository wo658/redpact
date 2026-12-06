package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/testdef"
)

func TestStatus(t *testing.T) {
	valid := runner.Loaded{
		Root:     "/repo",
		Settings: config.Settings{Tests: map[string]testdef.Def{"unit": {}, "api": {}}},
	}
	tests := []struct {
		name     string
		args     []string
		loaded   runner.Loaded
		err      error
		wantCode int
		want     string
	}{
		{
			name:     "valid settings",
			loaded:   valid,
			wantCode: ExitPassed,
			want: `{"ok":true,"worktree":"/repo","settings":{"found":true,"valid":true,"tests":["api","unit"],"warnings":[]},
				"next":"Run ` + "`redpact test`" + ` to run the tests your changes touch."}`,
		},
		{
			name:     "valid settings with warnings",
			loaded:   runner.Loaded{Root: "/repo", Settings: valid.Settings, Warnings: []string{"w"}},
			wantCode: ExitPassed,
			want: `{"ok":true,"worktree":"/repo","settings":{"found":true,"valid":true,"tests":["api","unit"],"warnings":["w"]},
				"next":"Run ` + "`redpact test`" + ` to run the tests your changes touch."}`,
		},
		{
			name:     "no settings file",
			loaded:   runner.Loaded{Root: "/repo"},
			err:      &runner.Error{Code: runner.NotSetup, Err: errors.New("missing")},
			wantCode: ExitInput,
			want: `{"ok":false,"worktree":"/repo","settings":{"found":false,"valid":false,"tests":[],"warnings":[]},
				"error":{"code":"not_setup","message":"missing"},
				"next":"Redpact is not set up here. Tell the user; set it up only if they ask, as ` + "`redpact guide setup`" + ` describes."}`,
		},
		{
			name:     "invalid settings",
			loaded:   runner.Loaded{Root: "/repo"},
			err:      &runner.Error{Code: runner.SettingsInvalid, Err: errors.New("bad key")},
			wantCode: ExitInput,
			want: `{"ok":false,"worktree":"/repo","settings":{"found":true,"valid":false,"tests":[],"warnings":[]},
				"error":{"code":"settings_invalid","message":"bad key"},
				"next":"Fix .redpact/settings.json as error.message says, then run ` + "`redpact status`" + ` again."}`,
		},
		{
			name:     "outside a worktree",
			err:      &runner.Error{Code: runner.NoWorktree, Err: errors.New("not a git repository")},
			wantCode: ExitInput,
			want: `{"ok":false,"error":{"code":"no_worktree","message":"not a git repository"},
				"next":"Run redpact inside a git worktree."}`,
		},
		{
			name:     "git cannot run",
			err:      &runner.Error{Code: runner.GitMissing, Err: errors.New("git cannot run")},
			wantCode: ExitEnv,
			want: `{"ok":false,"error":{"code":"git_missing","message":"git cannot run"},
				"next":"Git is missing or cannot run. Ask the user to run ` + "`redpact doctor`" + ` and install what it lists."}`,
		},
		{
			name:     "unexpected error",
			err:      errors.New("disk on fire"),
			wantCode: ExitEnv,
			want:     `{"ok":false,"error":{"code":"internal","message":"disk on fire"}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := &fakeSettings{loaded: tt.loaded, err: tt.err}
			var stdout, stderr bytes.Buffer
			code := Run(context.Background(), []string{"status"}, Env{Dir: "/repo/sub", Stdout: &stdout, Stderr: &stderr, Settings: reader})
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}
			if reader.dir != "/repo/sub" {
				t.Fatalf("settings read for %q, want /repo/sub", reader.dir)
			}
			assertJSON(t, stdout.Bytes(), tt.want)
		})
	}
}

func TestStatusRejectsArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"status", "unit"}, Env{Stdout: &stdout, Stderr: &stderr, Settings: &fakeSettings{}})
	if code != ExitInput || stdout.Len() != 0 {
		t.Fatalf("exit code = %d, stdout %q; want %d and nothing", code, stdout.String(), ExitInput)
	}
}

func assertJSON(t *testing.T, got []byte, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, got)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("bad want JSON: %v", err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Fatalf("stdout =\n%s\nwant\n%s", got, want)
	}
}

type fakeSettings struct {
	loaded runner.Loaded
	err    error
	dir    string
}

func (f *fakeSettings) Settings(_ context.Context, dir string) (runner.Loaded, error) {
	f.dir = dir
	return f.loaded, f.err
}
