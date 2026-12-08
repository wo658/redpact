package runner

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/domain/config"
)

func TestSettings(t *testing.T) {
	tests := []struct {
		name         string
		worktree     error
		settings     string
		wantCode     Code
		wantRoot     string
		wantTests    []string
		wantWarnings []string
	}{
		{name: "outside a worktree", worktree: errors.New("not a git repository"), wantCode: NoWorktree},
		{name: "git cannot run", worktree: fmt.Errorf("git rev-parse: %w", gitMissingError{}), wantCode: GitMissing},
		{name: "another coded error", worktree: codedError("other"), wantCode: NoWorktree},
		{name: "no settings file", wantCode: NotSetup, wantRoot: root},
		{name: "invalid settings", settings: `{"tests": {}}`, wantCode: SettingsInvalid, wantRoot: root},
		{name: "valid settings", settings: unitSettings, wantRoot: root, wantTests: []string{"unit"}},
		{
			name:         "settings with warnings",
			settings:     `{"tests": {"b": {"command": "x"}, "a": {"mode": "in-process", "command": "y"}}}`,
			wantRoot:     root,
			wantTests:    []string{"a", "b"},
			wantWarnings: []string{`tests."b": mode is not set; assuming in-process. Write the mode explicitly.`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := fakeFiles{}
			if tt.settings != "" {
				files[root+"/"+config.SettingsFile] = []byte(tt.settings)
			}
			s := Service{Worktree: fakeWorktree{root: root, err: tt.worktree}, Files: files}
			got, err := s.Settings(context.Background(), root+"/sub")
			var rerr *Error
			switch {
			case tt.wantCode != "" && (!errors.As(err, &rerr) || rerr.Code != tt.wantCode):
				t.Fatalf("err = %v, want code %s", err, tt.wantCode)
			case tt.wantCode == "" && err != nil:
				t.Fatalf("err = %v, want nil", err)
			}
			if got.Root != tt.wantRoot {
				t.Fatalf("root = %q, want %q", got.Root, tt.wantRoot)
			}
			if names := got.TestNames(); !reflect.DeepEqual(names, tt.wantTests) {
				t.Fatalf("test names = %v, want %v", names, tt.wantTests)
			}
			if !reflect.DeepEqual(got.Warnings, tt.wantWarnings) {
				t.Fatalf("warnings = %q, want %q", got.Warnings, tt.wantWarnings)
			}
		})
	}
}

// gitMissingError is how infra reports a git that cannot run, without
// importing this package.
type gitMissingError struct{}

func (gitMissingError) Error() string     { return "git is not installed" }
func (gitMissingError) ErrorCode() string { return "git_missing" }

type codedError string

func (e codedError) Error() string     { return string(e) }
func (e codedError) ErrorCode() string { return string(e) }
