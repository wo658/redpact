package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/wo658/redpact/internal/evidence"
)

// WorktreeTree writes the tree of everything in the worktree, tracked or
// not, ignored files left out, and points ref at it so Git keeps it. The
// user's index is not touched: a copy of it takes the additions.
func (CLI) WorktreeTree(ctx context.Context, root, ref string) (string, error) {
	index, err := output(ctx, root, "rev-parse", "--git-path", "index")
	if err != nil {
		return "", err
	}
	index = strings.TrimSpace(index)
	if !filepath.IsAbs(index) {
		index = filepath.Join(root, index)
	}
	tmp, err := os.CreateTemp("", "redpact-index-")
	if err != nil {
		return "", err
	}
	tmp.Close()
	defer os.Remove(tmp.Name())
	// Starting from the user's index lets git reuse its file stats, so
	// only files that changed are read again.
	data, err := os.ReadFile(index)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// A repository before its first add has no index; git starts an
		// empty one in the missing file.
		_ = os.Remove(tmp.Name())
	case err != nil:
		return "", err
	default:
		if err := os.WriteFile(tmp.Name(), data, 0o600); err != nil {
			return "", err
		}
	}
	env := []string{"GIT_INDEX_FILE=" + tmp.Name()}
	if err := addAll(ctx, root, env); err != nil {
		return "", err
	}
	tree, err := outputEnv(ctx, root, env, "write-tree")
	if err != nil {
		return "", err
	}
	tree = strings.TrimSpace(tree)
	if _, err := output(ctx, root, "update-ref", ref, tree); err != nil {
		return "", err
	}
	return tree, nil
}

// addAll adds every file to the index env names. A nested repository
// without a commit is left out rather than failing every run: git adds the
// rest and exits 1. Any other file git cannot read fails, since the index
// would keep its old content and the run would test code that is gone.
func addAll(ctx context.Context, root string, env []string) error {
	cmd := exec.CommandContext(ctx, "git", "add", "-A", "--ignore-errors", "--", ".")
	cmd.Dir = root
	cmd.Env = append(append(os.Environ(), "GIT_OPTIONAL_LOCKS=0"), env...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return nil
	}
	if !exitedWith(err, 1) {
		return failure("git add in "+root, err, stderr.String())
	}
	nested := map[string]bool{}
	var unread []string
	for _, line := range strings.Split(stderr.String(), "\n") {
		if name, ok := quoted(line, "error: '", "' does not have a commit checked out"); ok {
			nested[name] = true
		}
		if name, ok := quoted(line, "error: unable to index file '", "'"); ok {
			unread = append(unread, name)
		}
	}
	var bad []string
	for _, name := range unread {
		if !nested[name] {
			bad = append(bad, name)
		}
	}
	if len(unread) == 0 {
		return failure("git add in "+root, err, stderr.String())
	}
	if len(bad) > 0 {
		return fmt.Errorf("git cannot read %s in %s, so the workspace would get stale copies: %s",
			strings.Join(bad, ", "), root, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func quoted(line, prefix, suffix string) (string, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), prefix)
	if !ok {
		return "", false
	}
	return strings.CutSuffix(rest, suffix)
}

// TreeFiles lists the paths of a tree, in Git's order. A submodule is one
// path, its folder.
func (CLI) TreeFiles(ctx context.Context, root, tree string) ([]string, error) {
	out, err := output(ctx, root, "ls-tree", "-r", "-z", "--name-only", tree)
	if err != nil {
		return nil, err
	}
	return fields(out), nil
}

// DiffTrees lists the paths that differ between two trees. Renames are a
// delete and an add.
func (CLI) DiffTrees(ctx context.Context, root, from, to string) ([]evidence.TreeChange, error) {
	out, err := output(ctx, root, "diff-tree", "-r", "-z", "--no-renames", "--name-status", from, to)
	if err != nil {
		return nil, err
	}
	parts := fields(out)
	if len(parts)%2 != 0 {
		return nil, fmt.Errorf("git diff-tree in %s: unexpected output %q", root, out)
	}
	changes := make([]evidence.TreeChange, 0, len(parts)/2)
	for i := 0; i < len(parts); i += 2 {
		changes = append(changes, evidence.TreeChange{Status: evidence.ChangeStatus(parts[i][0]), Path: parts[i+1]})
	}
	return changes, nil
}

// HasTree reports whether the repository has the tree.
func (CLI) HasTree(ctx context.Context, root, tree string) bool {
	_, err := output(ctx, root, "cat-file", "-e", tree+"^{tree}")
	return err == nil
}

// fields splits NUL-separated output.
func fields(out string) []string {
	var parts []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return parts
}
