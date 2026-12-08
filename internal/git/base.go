package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// Resolve returns the object a revision such as "main^{commit}" names in
// the repository that contains dir, or "" when there is none.
func (CLI) Resolve(ctx context.Context, dir, rev string) (string, error) {
	out, err := output(ctx, dir, "rev-parse", "--verify", "-q", "--end-of-options", rev)
	if err != nil && !exitedWith(err, 1) {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// Head returns the commit checked out in the worktree that contains dir.
// Unlike Resolve, it fails before the first commit.
func (CLI) Head(ctx context.Context, dir string) (string, error) {
	out, err := output(ctx, dir, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// Detached makes path a worktree of repo with commit checked out and no
// branch, creating it or moving the one that is there. Changes left in it
// are discarded; ignored files, such as build caches, stay.
func (CLI) Detached(ctx context.Context, repo, path, commit string) error {
	if _, err := os.Stat(filepath.Join(path, ".git")); err != nil {
		// The folder may have been deleted while the repository still
		// lists it, or be a leftover that is no worktree at all.
		if err := os.RemoveAll(path); err != nil {
			return err
		}
		if _, err := output(ctx, repo, "worktree", "prune"); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		_, err := output(ctx, repo, "worktree", "add", "-q", "--detach", "--end-of-options", path, commit)
		return err
	}
	if _, err := output(ctx, path, "checkout", "-q", "--force", "--detach", "--end-of-options", commit); err != nil {
		return err
	}
	_, err := output(ctx, path, "clean", "-q", "-f", "-d")
	return err
}

// TrackedFile reads a regular file directly from the pinned tree. A symlink
// or a path absent from that tree cannot supply a shared snapshot.
func (CLI) TrackedFile(ctx context.Context, repo, commit, path string) ([]byte, bool, error) {
	entry, err := output(ctx, repo, "--literal-pathspecs", "ls-tree", "-z", "--full-tree", commit, "--", path)
	if err != nil {
		return nil, false, err
	}
	meta, name, _ := strings.Cut(strings.TrimSuffix(entry, "\x00"), "\t")
	fields := strings.Fields(meta)
	if name != path || len(fields) != 3 || (fields[0] != "100644" && fields[0] != "100755") {
		return nil, false, nil
	}
	data, err := output(ctx, repo, "cat-file", "blob", fields[2])
	return []byte(data), err == nil, err
}
