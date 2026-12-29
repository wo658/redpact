package runner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"

	"github.com/wo658/redpact/internal/config"
)

// Loaded is a worktree's settings as Redpact reads them before a run.
type Loaded struct {
	// Root is the worktree root; empty when the folder is not in a worktree.
	Root     string
	Settings config.Settings
	// Digest is config.TestsDigest of the settings.
	Digest   string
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

// ReadSettings returns the settings file of the worktree at root and its
// path. People may keep the file out of Git, and then neither a new worktree
// nor a commit checked out has it: a worktree without one uses that of the
// main worktree, which repo returns. The error matches fs.ErrNotExist when
// neither has one.
func ReadSettings(files Files, root string, repo func() (string, error)) (data []byte, path string, err error) {
	path = filepath.Join(root, config.SettingsFile)
	data, err = files.ReadFile(path)
	if !errors.Is(err, fs.ErrNotExist) {
		return data, path, err
	}
	main, repoErr := repo()
	if repoErr != nil {
		return nil, path, errors.Join(err, repoErr)
	}
	if main == "" {
		return nil, path, err
	}
	local := filepath.Join(main, config.SettingsFile)
	found, localErr := files.ReadFile(local)
	if errors.Is(localErr, fs.ErrNotExist) {
		return nil, path, err
	}
	return found, local, localErr
}

// SettingsDigest is config.TestsDigest of the settings the worktree at root
// runs its tests with, as ReadSettings finds them; repo is its repository's
// main worktree.
func SettingsDigest(files Files, root, repo string) (string, error) {
	data, _, err := ReadSettings(files, root, inRepo(repo))
	if err != nil {
		return "", err
	}
	return config.TestsDigest(data)
}

// inRepo names a main worktree already known.
func inRepo(repo string) func() (string, error) {
	return func() (string, error) { return repo, nil }
}

// Settings reads and validates the settings of the worktree that contains
// dir without running anything. Errors are *Error with code GitMissing,
// NoWorktree, NotSetup or SettingsInvalid; Root is set whenever the worktree
// was found.
func (s Tester) Settings(ctx context.Context, dir string) (Loaded, error) {
	root, err := s.Worktree.Root(ctx, dir)
	if err != nil {
		return Loaded{}, &Error{Code: rootCode(err), Err: err}
	}
	out := Loaded{Root: root}
	data, _, err := ReadSettings(s.Files, root, func() (string, error) { return s.Worktree.Repo(ctx, root) })
	if errors.Is(err, fs.ErrNotExist) {
		return out, &Error{Code: NotSetup, Err: fmt.Errorf("%s not found in %s", config.SettingsFile, root)}
	}
	if err != nil {
		return out, &Error{Code: NotSetup, Err: err}
	}
	settings, warnings, err := config.Parse(data)
	if err != nil {
		return out, &Error{Code: SettingsInvalid, Err: err}
	}
	if out.Digest, err = config.TestsDigest(data); err != nil {
		return out, &Error{Code: SettingsInvalid, Err: err}
	}
	out.Settings = settings
	out.Warnings = warnings
	return out, nil
}

// rootCode tells a git that cannot run from a folder outside a worktree.
// Worktree implementations mark the first with an ErrorCode method, since
// git does not import this package.
func rootCode(err error) Code {
	var coded interface{ ErrorCode() string }
	if errors.As(err, &coded) && coded.ErrorCode() == string(GitMissing) {
		return GitMissing
	}
	return NoWorktree
}
