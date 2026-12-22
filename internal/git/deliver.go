package git

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// This file holds what the merge manager needs. The merge
// worktree may have been touched by a merge agent, so Git runs there
// guarded: without hooks or a file system monitor the agent could
// have named, and only while the worktree's .git file still names the
// repository's own Git folder.

// guarded are the settings every Git call in a merge worktree gets. rerere
// is off so a conflict is reported the same way every time.
var guarded = []string{"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "rerere.enabled=false"}

// MergeWorktree makes path the repository's merge worktree with commit
// checked out and no branch, creating it or resetting the one that is there.
// A merge left half-done, edits and untracked files are discarded; ignored
// files, such as installed dependencies, stay. A folder that is not this
// repository's worktree any more is made again rather than trusted.
func (CLI) MergeWorktree(ctx context.Context, repo, path, commit string) error {
	if err := sameGitDir(ctx, repo, path); err != nil {
		if err := os.RemoveAll(path); err != nil {
			return err
		}
		if _, err := output(ctx, repo, "worktree", "prune"); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		_, err := output(ctx, repo, append(slices.Clone(guarded), "worktree", "add", "-q", "--detach", "--end-of-options", path, commit)...)
		return err
	}
	// A hard reset also ends a merge in progress, which a checkout refuses
	// to leave.
	for _, args := range [][]string{
		{"reset", "-q", "--hard"},
		{"checkout", "-q", "--force", "--detach", "--end-of-options", commit},
		{"clean", "-q", "-f", "-d"},
	} {
		if _, err := output(ctx, path, append(slices.Clone(guarded), args...)...); err != nil {
			return err
		}
	}
	return nil
}

// CleanMerge removes a half-done merge and every other change from the
// merge worktree at path, leaving its commit. A worktree that was never
// made, or is not the repository's any more, is left alone: the next
// delivery makes it again.
func (CLI) CleanMerge(ctx context.Context, repo, path string) error {
	if sameGitDir(ctx, repo, path) != nil {
		return nil
	}
	if _, err := output(ctx, path, append(slices.Clone(guarded), "reset", "-q", "--hard")...); err != nil {
		return err
	}
	_, err := output(ctx, path, append(slices.Clone(guarded), "clean", "-q", "-f", "-d")...)
	return err
}

// Merge merges head into the commit checked out in the merge worktree,
// without committing and never as a fast-forward. It returns the conflicted
// paths in path order; none means the merge is ready to be committed.
func (c CLI) Merge(ctx context.Context, repo, path, head string) ([]string, error) {
	_, mergeErr := inMerge(ctx, repo, path, "merge", "-q", "--no-ff", "--no-commit", "--no-verify", "--end-of-options", head)
	if mergeErr == nil {
		return nil, nil
	}
	// Git exits 1 for conflicts and for other refusals; the index tells
	// them apart.
	conflicts, err := c.Unmerged(ctx, repo, path)
	if err != nil {
		return nil, err
	}
	if len(conflicts) == 0 {
		return nil, mergeErr
	}
	return conflicts, nil
}

// Unmerged lists the paths the merge worktree's index still holds in
// conflict, in path order.
func (CLI) Unmerged(ctx context.Context, repo, path string) ([]string, error) {
	out, err := inMerge(ctx, repo, path, "diff", "--name-only", "--diff-filter=U", "-z", "--no-renames", "--no-ext-diff", "--no-textconv")
	if err != nil {
		return nil, err
	}
	return sortedPaths(out), nil
}

// Touched lists, in path order, the paths whose file in the merge worktree
// differs from what the merge left in the index, and the files Git does not
// track. Right after a conflicted merge these are the conflicted paths;
// anything more was changed since.
func (CLI) Touched(ctx context.Context, repo, path string) ([]string, error) {
	changed, err := inMerge(ctx, repo, path, "diff", "--name-only", "-z", "--no-renames", "--no-ext-diff", "--no-textconv")
	if err != nil {
		return nil, err
	}
	untracked, err := inMerge(ctx, repo, path, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	return sortedPaths(changed + untracked), nil
}

// Markers returns those of paths whose file in the merge worktree still has
// a conflict marker line. A path that is gone or not a regular file has
// none.
func (CLI) Markers(ctx context.Context, repo, path string, paths []string) ([]string, error) {
	if err := sameGitDir(ctx, repo, path); err != nil {
		return nil, err
	}
	var marked []string
	for _, p := range paths {
		name := filepath.Join(path, filepath.FromSlash(p))
		info, err := os.Lstat(name)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		found, err := hasMarker(name)
		if err != nil {
			return nil, err
		}
		if found {
			marked = append(marked, p)
		}
	}
	return marked, nil
}

// hasMarker looks for the lines Git opens and closes a conflict with. The
// separator line is left out: "=======" also underlines a heading.
func hasMarker(name string) (bool, error) {
	f, err := os.Open(name)
	if err != nil {
		return false, err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadBytes('\n')
		for _, marker := range []string{"<<<<<<<", ">>>>>>>"} {
			rest, ok := bytes.CutPrefix(line, []byte(marker))
			if ok && (len(rest) == 0 || rest[0] == ' ' || rest[0] == '\n' || rest[0] == '\r') {
				return true, nil
			}
		}
		if err != nil {
			// The end of the file; a read error ends the search the same way.
			return false, nil
		}
	}
}

// Stage adds the files at paths in the merge worktree to its index as they
// are, a deleted file as a deletion, and nothing else.
func (CLI) Stage(ctx context.Context, repo, path string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	args := append([]string{"add", "--"}, literal(paths)...)
	_, err := inMerge(ctx, repo, path, args...)
	return err
}

// literal marks paths so Git matches them as they are, never as patterns.
func literal(paths []string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = ":(literal)" + p
	}
	return out
}

// CommitMerge commits the merge staged in the merge worktree with the
// identity Git is configured with, which is the user's, and returns the
// commit. Hooks do not run.
func (CLI) CommitMerge(ctx context.Context, repo, path, message string) (string, error) {
	if _, err := inMerge(ctx, repo, path, "commit", "-q", "--no-verify", "--cleanup=verbatim", "-m", message); err != nil {
		return "", err
	}
	out, err := inMerge(ctx, repo, path, "rev-parse", "--verify", "HEAD")
	return strings.TrimSpace(out), err
}

// CommitOnto commits the merge staged in the merge worktree with first and
// second as its parents, whichever of them is checked out there, and
// returns the commit. No branch moves, and the worktree keeps the merge.
func (CLI) CommitOnto(ctx context.Context, repo, path, first, second, message string) (string, error) {
	tree, err := inMerge(ctx, repo, path, "write-tree")
	if err != nil {
		return "", err
	}
	out, err := inMerge(ctx, repo, path, "commit-tree", "-p", first, "-p", second, "-m", message, strings.TrimSpace(tree))
	return strings.TrimSpace(out), err
}

// UpdateRef moves the local branch to commit, only if it still points at
// old.
func (CLI) UpdateRef(ctx context.Context, repo, branch, commit, old string) error {
	_, err := output(ctx, repo, "update-ref", "-m", "redpact: merge", "--end-of-options", "refs/heads/"+branch, commit, old)
	return err
}

// BranchWorktree returns the worktree of repo that has the local branch
// checked out, or "" when none has.
func (c CLI) BranchWorktree(ctx context.Context, repo, branch string) (string, error) {
	worktrees, err := c.Worktrees(ctx, repo)
	if err != nil {
		return "", err
	}
	for _, w := range worktrees {
		if w.Branch == branch {
			return w.Path, nil
		}
	}
	return "", nil
}

// Dirty reports whether the worktree at dir has staged or unstaged changes
// to files Git tracks. Untracked files do not count: a fast-forward leaves
// them alone, and refuses by itself when it would overwrite one.
func (CLI) Dirty(ctx context.Context, dir string) (bool, error) {
	out, err := output(ctx, dir, "status", "--porcelain", "--untracked-files=no")
	return out != "", err
}

// FastForward moves the branch checked out at dir, and its files, forward
// to commit. It fails when commit is not ahead of the branch. This is the
// user's own worktree, so their hooks run as for any merge they make.
func (CLI) FastForward(ctx context.Context, dir, commit string) error {
	_, err := output(ctx, dir, "merge", "-q", "--ff-only", "--end-of-options", commit)
	return err
}

// IsAncestor reports whether of already holds commit.
func (CLI) IsAncestor(ctx context.Context, repo, commit, of string) (bool, error) {
	_, err := output(ctx, repo, "merge-base", "--is-ancestor", "--end-of-options", commit, of)
	if err != nil && exitedWith(err, 1) {
		return false, nil
	}
	return err == nil, err
}

// CommonDir returns the Git folder the worktrees of the repository that
// contains dir share.
func (CLI) CommonDir(ctx context.Context, dir string) (string, error) {
	out, err := output(ctx, dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}
	return resolved(strings.TrimSpace(out)), nil
}

// inMerge runs git in the merge worktree at path, guarded so an agent
// cannot make it run code of its own.
func inMerge(ctx context.Context, repo, path string, args ...string) (string, error) {
	if err := sameGitDir(ctx, repo, path); err != nil {
		return "", err
	}
	return output(ctx, path, append(slices.Clone(guarded), args...)...)
}

// sameGitDir checks that path is still a linked worktree of repo: its .git
// is a plain file naming a folder under the repository's worktrees folder,
// which names path back. Anything else could make Git act on a repository
// of someone else's choosing.
func sameGitDir(ctx context.Context, repo, path string) error {
	refuse := func(why string) error {
		return fmt.Errorf("%s is not a worktree of %s any more: its .git %s; it does not name the repository's Git folder", path, repo, why)
	}
	file := filepath.Join(path, ".git")
	info, err := os.Lstat(file)
	if err != nil {
		return refuse("cannot be read")
	}
	if !info.Mode().IsRegular() {
		return refuse("is not a plain file")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return refuse("cannot be read")
	}
	gitDir, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir: ")
	if !ok || !filepath.IsAbs(gitDir) {
		return refuse("names no folder")
	}
	common, err := output(ctx, repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return err
	}
	worktrees := filepath.Join(resolved(strings.TrimSpace(common)), "worktrees")
	gitDir = resolved(gitDir)
	if filepath.Dir(gitDir) != worktrees {
		return refuse("names " + gitDir)
	}
	back, err := os.ReadFile(filepath.Join(gitDir, "gitdir"))
	if err != nil || resolved(strings.TrimSpace(string(back))) != resolved(file) {
		return refuse("names a folder that belongs to another worktree")
	}
	return nil
}

// LocalBranch returns the commit the local branch name points at, or ""
// when the repository has no local branch of that name.
func (CLI) LocalBranch(ctx context.Context, repo, name string) (string, error) {
	out, err := output(ctx, repo, "rev-parse", "--verify", "--quiet", "--end-of-options", "refs/heads/"+name+"^{commit}")
	if err != nil && exitedWith(err, 1) {
		return "", nil
	}
	return strings.TrimSpace(out), err
}

// resolved follows symlinks in a path, or returns it as it is when it
// cannot: the comparison then fails, which is the careful answer.
func resolved(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}

// sortedPaths splits NUL-separated paths, drops repeats and sorts them.
func sortedPaths(out string) []string {
	var paths []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" && !slices.Contains(paths, p) {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	return paths
}

// WorkMerged checks the current work, including uncommitted files. A fresh
// branch still at its creation commit has not delivered any work.
func (c CLI) WorkMerged(ctx context.Context, root, deliveredHead, deliveredInto string) (bool, error) {
	repo, branch, err := c.Checkout(ctx, root)
	if err != nil || branch == "" {
		return false, err
	}
	base, err := c.Base(ctx, repo)
	if err != nil || base == "" || base == branch {
		return false, err
	}
	status, err := output(ctx, root, "status", "--porcelain=v1", "--untracked-files=normal")
	if err != nil || status != "" {
		return false, err
	}
	head, err := c.LocalBranch(ctx, repo, branch)
	if err != nil || head == "" {
		return false, err
	}
	if head == deliveredHead && base == deliveredInto {
		return true, nil
	}

	baseRef := "refs/heads/" + base
	tip, err := c.Resolve(ctx, repo, baseRef+"^{commit}")
	if err == nil && tip == "" && strings.HasPrefix(base, "origin/") {
		baseRef = "refs/remotes/" + base
		tip, err = c.Resolve(ctx, repo, baseRef+"^{commit}")
	}
	if err != nil || tip == "" {
		return false, err
	}
	onBase, err := c.IsAncestor(ctx, repo, head, tip)
	if err != nil || !onBase {
		return false, err
	}

	// A branch just created on main, or fast-forwarded from main, is
	// already reachable too. Look for work made on the branch, or the
	// base explicitly merging that branch. Without evidence, keep it.
	const madeCommit = `^(commit[( :]|cherry-pick:|revert:|am:|merge .*: Merge made by |rebase \(finish\))`
	made, action, err := reflogMatch(ctx, repo, "refs/heads/"+branch, madeCommit)
	if err != nil {
		return false, err
	}
	if made == head {
		// A rebase with no commits to replay also records a finish,
		// but leaves the branch exactly at the commit it rebased onto.
		return !strings.HasSuffix(action, " onto "+head), nil
	}
	merged, _, err := reflogMatch(ctx, repo, baseRef, "^merge "+regexp.QuoteMeta(branch)+": (Fast-forward|Merge made by )")
	if err != nil || merged == "" {
		return false, err
	}
	if merged == head {
		return true, nil
	}
	// A merge commit includes all the old base's ancestors too. Only
	// its incoming parents identify the work it actually merged.
	out, err := output(ctx, repo, "show", "-s", "--format=%P", merged, "--")
	parents := strings.Fields(out)
	return len(parents) > 1 && slices.Contains(parents[1:], head), err
}

func reflogMatch(ctx context.Context, repo, ref, pattern string) (string, string, error) {
	out, err := output(ctx, repo, "reflog", "show", "-1", "--format=%H%x00%gs", "--extended-regexp", "--grep-reflog="+pattern, ref, "--")
	hash, action, _ := strings.Cut(strings.TrimSpace(out), "\x00")
	return hash, action, err
}
