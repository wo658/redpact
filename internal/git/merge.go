package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// ErrNotMerge: the commit does not have two parents.
var ErrNotMerge = errors.New("not a merge of two commits")

// Conflicts returns the paths that conflict when head is merged into base
// in the repository that contains dir, in path order; none when the merge
// is clean.
func (CLI) Conflicts(ctx context.Context, dir, base, head string) ([]string, error) {
	paths := []string{}
	err := previewMerge(ctx, dir, base, head, func(_ []string, _ string, conflicts []string) error {
		paths = conflicts
		return nil
	})
	if err != nil {
		return nil, err
	}
	return paths, nil
}

// ResolutionChanges returns what the merge commit sha changed over what Git
// merges by itself, up to limit files: a file that conflicted has the
// conflict, markers included, as its old side.
func (CLI) ResolutionChanges(ctx context.Context, repo, sha string, limit int) (Changes, error) {
	if !ValidSHA(sha) {
		return Changes{}, fmt.Errorf("not a full commit ID: %q", sha)
	}
	out, err := output(ctx, repo, "rev-list", "--parents", "-n", "1", sha, "--")
	if err != nil {
		return Changes{}, err
	}
	ids := strings.Fields(out)
	if len(ids) != 3 {
		return Changes{}, fmt.Errorf("%w: %s", ErrNotMerge, sha)
	}
	var changes Changes
	err = previewMerge(ctx, repo, ids[1], ids[2], func(env []string, tree string, _ []string) error {
		changes, err = treeChanges(ctx, repo, env, limit, tree, sha)
		return err
	})
	return changes, err
}

// previewMerge merges head into base without checking anything out and
// hands use the merged tree and the paths that conflict. The tree's objects
// go to a temporary folder that only Git calls with env see and that is gone
// afterwards, so the repository is left untouched. It needs Git 2.38 or
// newer.
func previewMerge(ctx context.Context, dir, base, head string, use func(env []string, tree string, conflicts []string) error) error {
	objects, err := output(ctx, dir, "rev-parse", "--path-format=absolute", "--git-path", "objects")
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "redpact-merge-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	env := []string{
		"GIT_OBJECT_DIRECTORY=" + filepath.Join(tmp, "objects"),
		"GIT_ALTERNATE_OBJECT_DIRECTORIES=" + strings.TrimSpace(objects),
	}
	if err := os.Mkdir(filepath.Join(tmp, "objects"), 0o700); err != nil {
		return err
	}
	out, err := outputIn(ctx, dir, env, "", "merge-tree", "--write-tree", "--name-only", "-z", "--no-messages", "--end-of-options", base, head)
	// "<tree>" then one conflicted path per NUL-terminated field.
	fields := strings.Split(out, "\x00")
	// Exit 1 with a tree means the merge has conflicts. Git also exits 1,
	// printing no tree, for a commit it cannot find.
	if err != nil && (!exitedWith(err, 1) || fields[0] == "") {
		return err
	}
	paths := []string{}
	for _, p := range fields[1:] {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return use(env, fields[0], paths)
}

// Trees returns the tree of each commit in shas, by commit ID.
func (CLI) Trees(ctx context.Context, repo string, shas []string) (map[string]string, error) {
	trees := map[string]string{}
	if len(shas) == 0 {
		return trees, nil
	}
	for _, sha := range shas {
		if !ValidSHA(sha) {
			return nil, fmt.Errorf("not a full commit ID: %q", sha)
		}
	}
	out, err := outputIn(ctx, repo, nil, strings.Join(shas, "\n")+"\n", "log", "--no-walk=unsorted", "--format=%H %T", "--stdin")
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(out, "\n") {
		if commit, tree, ok := strings.Cut(line, " "); ok {
			trees[commit] = tree
		}
	}
	return trees, nil
}

// BranchFiles lists up to limit files the branch in dir changed since it
// left base, with their lines, sorted by path. Only commits count: changes
// not committed are not the branch's work yet. A binary file has no lines.
func (c CLI) BranchFiles(ctx context.Context, dir, base string, limit int) ([]FileStat, error) {
	root, err := c.Root(ctx, dir)
	if err != nil {
		return nil, err
	}
	return branchFiles(ctx, root, base, "HEAD", limit)
}

// branchFiles is BranchFiles for the commit tip names instead of HEAD.
func branchFiles(ctx context.Context, root, base, tip string, limit int) ([]FileStat, error) {
	fork, err := output(ctx, root, "merge-base", "--end-of-options", base, tip)
	if err != nil {
		return nil, err
	}
	out, err := output(ctx, root, "diff", "--numstat", "-z", "--no-renames", "--no-ext-diff", "--no-textconv", strings.TrimSpace(fork), tip, "--")
	if err != nil {
		return nil, err
	}
	files, _ := parseNumstat(strings.Split(out, "\x00"), limit)
	return files, nil
}

func parseNumstat(records []string, limit int) ([]FileStat, DiffStat) {
	files := []FileStat{}
	var total DiffStat
	for _, rec := range records {
		f := strings.SplitN(rec, "\t", 3)
		if len(f) != 3 {
			continue
		}
		// Git reports "-" for binary files, which count as changed but add no lines.
		ins, _ := strconv.Atoi(f[0])
		del, _ := strconv.Atoi(f[1])
		total.Changed++
		total.Insertions += ins
		total.Deletions += del
		if len(files) < limit {
			files = append(files, FileStat{Path: f[2], Insertions: ins, Deletions: del})
		}
	}
	return files, total
}

// DiffStat sums what differs between the commit where HEAD in dir left base
// and the worktree as it is: committed, staged, unstaged and untracked
// changes, but nothing ignored. A binary file counts as changed without
// lines.
func (c CLI) DiffStat(ctx context.Context, dir, base string) (DiffStat, error) {
	root, err := c.Root(ctx, dir)
	if err != nil {
		return DiffStat{}, err
	}
	fork, err := output(ctx, root, "merge-base", "--end-of-options", base, "HEAD")
	if err != nil {
		return DiffStat{}, err
	}
	out, err := output(ctx, root, "diff", "--numstat", "-z", "--no-renames", "--no-ext-diff", "--no-textconv", strings.TrimSpace(fork), "--")
	if err != nil {
		return DiffStat{}, err
	}
	_, stat := parseNumstat(strings.Split(out, "\x00"), 0)
	untracked, err := output(ctx, root, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return DiffStat{}, err
	}
	for _, name := range strings.Split(untracked, "\x00") {
		if name == "" {
			continue
		}
		stat.Changed++
		stat.Insertions += len(workingLines(root, name))
	}
	return stat, nil
}

// outputIn runs git in dir with more environment variables and stdin, and
// returns its stdout even when git exits non-zero, since some commands
// answer through both.
func outputIn(ctx context.Context, dir string, env []string, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), "GIT_OPTIONAL_LOCKS=0"), env...)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), failure(fmt.Sprintf("git %s in %s", args[0], dir), err, stderr.String())
	}
	return stdout.String(), nil
}
