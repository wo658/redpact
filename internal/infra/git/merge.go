package git

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/wo658/redpact/internal/domain/board"
	"github.com/wo658/redpact/internal/domain/history"
	"github.com/wo658/redpact/internal/domain/report"
)

// Conflicts returns the paths that conflict when head is merged into base
// in the repository that contains dir, in path order; none when the merge
// is clean. Nothing is checked out, and the merged tree's
// objects go to a temporary folder, so the repository is left untouched.
// It needs Git 2.38 or newer.
func (CLI) Conflicts(ctx context.Context, dir, base, head string) ([]string, error) {
	objects, err := output(ctx, dir, "rev-parse", "--path-format=absolute", "--git-path", "objects")
	if err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp("", "redpact-merge-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	env := []string{
		"GIT_OBJECT_DIRECTORY=" + filepath.Join(tmp, "objects"),
		"GIT_ALTERNATE_OBJECT_DIRECTORIES=" + strings.TrimSpace(objects),
	}
	if err := os.Mkdir(filepath.Join(tmp, "objects"), 0o700); err != nil {
		return nil, err
	}
	out, err := outputIn(ctx, dir, env, "", "merge-tree", "--write-tree", "--name-only", "-z", "--no-messages", "--end-of-options", base, head)
	// "<tree>" then one conflicted path per NUL-terminated field.
	fields := strings.Split(out, "\x00")
	// Exit 1 with a tree means the merge has conflicts. Git also exits 1,
	// printing no tree, for a commit it cannot find.
	if err != nil && (!exitedWith(err, 1) || fields[0] == "") {
		return nil, err
	}
	paths := []string{}
	for _, p := range fields[1:] {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

// Trees returns the tree of each commit in shas, by commit ID.
func (CLI) Trees(ctx context.Context, repo string, shas []string) (map[string]string, error) {
	trees := map[string]string{}
	if len(shas) == 0 {
		return trees, nil
	}
	for _, sha := range shas {
		if !history.ValidSHA(sha) {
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
func (c CLI) BranchFiles(ctx context.Context, dir, base string, limit int) ([]board.ChangedFile, error) {
	root, err := c.Root(ctx, dir)
	if err != nil {
		return nil, err
	}
	return branchFiles(ctx, root, base, "HEAD", limit)
}

// branchFiles is BranchFiles for the commit tip names instead of HEAD.
func branchFiles(ctx context.Context, root, base, tip string, limit int) ([]board.ChangedFile, error) {
	fork, err := output(ctx, root, "merge-base", "--end-of-options", base, tip)
	if err != nil {
		return nil, err
	}
	out, err := output(ctx, root, "diff", "--numstat", "-z", "--no-renames", "--no-ext-diff", "--no-textconv", strings.TrimSpace(fork), tip, "--")
	if err != nil {
		return nil, err
	}
	files := []board.ChangedFile{}
	for _, rec := range strings.Split(out, "\x00") {
		// "<insertions>\t<deletions>\t<path>", with "-" for a binary file.
		f := strings.SplitN(rec, "\t", 3)
		if len(f) != 3 {
			continue
		}
		if len(files) == limit {
			break
		}
		ins, _ := strconv.Atoi(f[0])
		del, _ := strconv.Atoi(f[1])
		files = append(files, board.ChangedFile{Path: f[2], Insertions: ins, Deletions: del})
	}
	return files, nil
}

// DiffStat sums what differs between the commit where HEAD in dir left base
// and the worktree as it is: committed, staged, unstaged and untracked
// changes, but nothing ignored. A binary file counts as changed without
// lines.
func (c CLI) DiffStat(ctx context.Context, dir, base string) (report.Files, error) {
	root, err := c.Root(ctx, dir)
	if err != nil {
		return report.Files{}, err
	}
	fork, err := output(ctx, root, "merge-base", "--end-of-options", base, "HEAD")
	if err != nil {
		return report.Files{}, err
	}
	out, err := output(ctx, root, "diff", "--numstat", "-z", "--no-renames", "--no-ext-diff", "--no-textconv", strings.TrimSpace(fork), "--")
	if err != nil {
		return report.Files{}, err
	}
	var stat report.Files
	for _, rec := range strings.Split(out, "\x00") {
		// "<insertions>\t<deletions>\t<path>", with "-" for a binary file.
		f := strings.SplitN(rec, "\t", 3)
		if len(f) != 3 {
			continue
		}
		stat.Changed++
		ins, _ := strconv.Atoi(f[0])
		del, _ := strconv.Atoi(f[1])
		stat.Insertions += ins
		stat.Deletions += del
	}
	untracked, err := output(ctx, root, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return report.Files{}, err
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
