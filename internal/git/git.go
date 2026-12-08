// Package git runs the git command line and watches git's own files to tell
// when a repository's worktrees change: a commit, a branch switch, staged
// files, a moved branch or a worktree added or removed. It also holds the
// shapes the runtime API reads a repository's history in (Commit, Graph,
// DiffStat) and the rules for them.
package git

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wo658/redpact/internal/evidence"
)

// CLI runs git from PATH.
type CLI struct{}

// Root returns the top folder of the worktree that contains dir.
func (CLI) Root(ctx context.Context, dir string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel")
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", failure(fmt.Sprintf("git rev-parse in %s", dir), err, stderr.String())
	}
	return strings.TrimSpace(string(out)), nil
}

// Source returns the commit at HEAD (empty before the first commit), a hash
// of uncommitted changes, including untracked files, or "" when clean, and
// the tree of everything in the worktree. Ignored files do not count, so
// build output a project ignores never looks like a change.
func (c CLI) Source(ctx context.Context, root string) (evidence.SourceState, error) {
	commit, err := output(ctx, root, "rev-parse", "--verify", "-q", "HEAD")
	if err != nil && !exitedWith(err, 1) {
		return evidence.SourceState{}, err
	}
	// Exit 1 means there is no commit yet.
	commit = strings.TrimSpace(commit)

	specs := []string{"--", "."}
	diffs := [][]string{{"diff", "HEAD"}}
	if commit == "" {
		diffs = [][]string{{"diff", "--cached"}, {"diff"}}
	}
	h := sha256.New()
	changed := false
	for _, args := range diffs {
		args = append(args, "--binary", "--no-ext-diff", "--no-textconv")
		diff, err := output(ctx, root, append(args, specs...)...)
		if err != nil {
			return evidence.SourceState{}, err
		}
		changed = changed || diff != ""
		_, _ = io.WriteString(h, diff)
	}

	list, err := output(ctx, root, append([]string{"ls-files", "-z", "--others", "--exclude-standard"}, specs...)...)
	if err != nil {
		return evidence.SourceState{}, err
	}
	for _, name := range strings.Split(list, "\x00") {
		if name == "" {
			continue
		}
		changed = true
		sum, err := fileHash(filepath.Join(root, name))
		if err != nil {
			return evidence.SourceState{}, err
		}
		fmt.Fprintf(h, "\x00untracked\x00%s\x00%x", name, sum)
	}
	state := evidence.SourceState{Commit: commit}
	if changed {
		state.Changes = hex.EncodeToString(h.Sum(nil))
	}
	state.Tree, err = c.tree(ctx, root, state)
	if err != nil {
		return evidence.SourceState{}, err
	}
	return state, nil
}

// tree returns the Git tree of the worktree's content. A clean worktree has
// its commit's tree. Otherwise the tree is built the way `git add -A` and
// `git commit` would, in a copy of the index with its new objects written
// to a temporary folder, so the repository itself is left untouched.
func (CLI) tree(ctx context.Context, root string, state evidence.SourceState) (string, error) {
	if state.Changes == "" {
		if state.Commit == "" {
			return "", nil
		}
		out, err := output(ctx, root, "rev-parse", "--verify", "-q", state.Commit+"^{tree}")
		return strings.TrimSpace(out), err
	}
	paths, err := output(ctx, root, "rev-parse", "--path-format=absolute", "--git-path", "index", "--git-path", "objects")
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimSpace(paths), "\n")
	if len(lines) != 2 {
		return "", fmt.Errorf("git rev-parse --git-path in %s: unexpected output %q", root, paths)
	}
	index, objects := lines[0], lines[1]

	tmp, err := os.MkdirTemp("", "redpact-tree-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	// The real index keeps what git knows about unchanged files, so only
	// changed files are read again. There is none before the first add.
	data, err := os.ReadFile(index)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if err == nil {
		if err := os.WriteFile(filepath.Join(tmp, "index"), data, 0o600); err != nil {
			return "", err
		}
	}
	if err := os.Mkdir(filepath.Join(tmp, "objects"), 0o700); err != nil {
		return "", err
	}
	env := []string{
		"GIT_INDEX_FILE=" + filepath.Join(tmp, "index"),
		"GIT_OBJECT_DIRECTORY=" + filepath.Join(tmp, "objects"),
		"GIT_ALTERNATE_OBJECT_DIRECTORIES=" + objects,
	}
	if _, err := outputEnv(ctx, root, env, "add", "-A", "--", "."); err != nil {
		return "", err
	}
	out, err := outputEnv(ctx, root, env, "write-tree")
	return strings.TrimSpace(out), err
}

// fileHash hashes a file's content, a symlink's target or, for anything
// else such as a nested repository, nothing.
func fileHash(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(path)
		if err != nil {
			return nil, err
		}
		_, _ = io.WriteString(h, target)
	case info.Mode().IsRegular():
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		if _, err := io.Copy(h, f); err != nil {
			return nil, err
		}
	}
	return h.Sum(nil), nil
}

// Checkout returns the main worktree's path and the checked-out branch, or
// "" when HEAD is detached.
func (CLI) Checkout(ctx context.Context, dir string) (string, string, error) {
	common, err := output(ctx, dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", "", err
	}
	repo := strings.TrimSpace(common)
	if filepath.Base(repo) == ".git" {
		repo = filepath.Dir(repo)
	}
	if resolved, err := filepath.EvalSymlinks(repo); err == nil {
		repo = resolved
	}
	branch, err := output(ctx, dir, "symbolic-ref", "-q", "--short", "HEAD")
	if err != nil && !exitedWith(err, 1) {
		return "", "", err
	}
	// Exit 1 means HEAD is detached.
	return repo, strings.TrimSpace(branch), nil
}

// Repo returns the main worktree's path of the repository dir belongs to.
func (c CLI) Repo(ctx context.Context, dir string) (string, error) {
	repo, _, err := c.Checkout(ctx, dir)
	return repo, err
}

// output runs git in dir and returns its stdout. Optional locks are off so
// reading state never competes with a build running in the same worktree.
func output(ctx context.Context, dir string, args ...string) (string, error) {
	return outputEnv(ctx, dir, nil, args...)
}

// outputEnv is output with more environment variables.
func outputEnv(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), "GIT_OPTIONAL_LOCKS=0"), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", failure(fmt.Sprintf("git %s in %s", args[0], dir), err, stderr.String())
	}
	return stdout.String(), nil
}

// MissingError means git is not on PATH, or is macOS's placeholder that only
// offers to install the developer tools. Its code tells the runner it is not
// an ordinary failure.
type MissingError struct {
	Err error
}

func (e *MissingError) Error() string { return "git cannot run: " + e.Err.Error() }

func (e *MissingError) Unwrap() error { return e.Err }

// ErrorCode is the error code of the run model.
func (e *MissingError) ErrorCode() string { return "git_missing" }

// failure wraps a failed git call, marking one where git itself cannot run.
func failure(what string, err error, stderr string) error {
	stderr = strings.TrimSpace(stderr)
	wrapped := fmt.Errorf("%s: %w: %s", what, err, stderr)
	if errors.Is(err, exec.ErrNotFound) || strings.HasPrefix(stderr, "xcrun: error:") {
		return &MissingError{Err: wrapped}
	}
	return wrapped
}

func exitedWith(err error, code int) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == code
}

// Remote returns the URL of the repository's origin remote, or "" when it
// has none.
func (CLI) Remote(ctx context.Context, repo string) (string, error) {
	names, err := output(ctx, repo, "remote")
	if err != nil {
		return "", err
	}
	if !slices.Contains(strings.Fields(names), "origin") {
		return "", nil
	}
	url, err := output(ctx, repo, "remote", "get-url", "origin")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(url), nil
}
