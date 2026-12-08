package runner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"

	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/scope"
)

// Loaded is a worktree's settings as Redpact reads them before a run.
type Loaded struct {
	// Root is the worktree root; empty when the folder is not in a worktree.
	Root     string
	Settings config.Settings
	Warnings []string
}

// TestNames returns the declared test names in sorted order.
func (l Loaded) TestNames() []string {
	if len(l.Settings.Tests) == 0 {
		return nil
	}
	names := make([]string, 0, len(l.Settings.Tests))
	for name := range l.Settings.Tests {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Settings reads and validates the settings of the worktree that contains
// dir without running anything. Errors are *Error with code GitMissing,
// NoWorktree, NotSetup or SettingsInvalid; Root is set whenever the worktree
// was found.
func (s Service) Settings(ctx context.Context, dir string) (Loaded, error) {
	root, err := s.Worktree.Root(ctx, dir)
	if err != nil {
		return Loaded{}, &Error{Code: rootCode(err), Err: err}
	}
	out := Loaded{Root: root}
	data, err := s.Files.ReadFile(filepath.Join(root, scope.SettingsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return out, &Error{Code: NotSetup, Err: fmt.Errorf("%s not found in %s", scope.SettingsFile, root)}
	}
	if err != nil {
		return out, &Error{Code: NotSetup, Err: err}
	}
	settings, warnings, err := config.Parse(data)
	if err != nil {
		return out, &Error{Code: SettingsInvalid, Err: err}
	}
	out.Settings = settings
	out.Warnings = warnings
	return out, nil
}

// rootCode tells a git that cannot run from a folder outside a worktree.
// Worktree implementations mark the first with an ErrorCode method, since
// infra does not import this package.
func rootCode(err error) Code {
	var coded interface{ ErrorCode() string }
	if errors.As(err, &coded) && coded.ErrorCode() == string(GitMissing) {
		return GitMissing
	}
	return NoWorktree
}
