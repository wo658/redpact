package git

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Requests name commits and paths, so every argument built from one comes
// after --end-of-options or -- and paths are literal, never pathspec magic.

// logFormat is one commit per NUL-terminated record (log -z).
const logFormat = "--format=%H%x1f%P%x1f%an%x1f%cI%x1f%s"

// zeroOID is how Git writes a missing object.
const zeroOID = "0000000000000000000000000000000000000000"

// Base returns the branch work in repo is merged into (Base).
func (c CLI) Base(ctx context.Context, repo string) (string, error) {
	var f BaseFacts
	// Missing or not symbolic: no remote default.
	if ref, err := output(ctx, repo, "symbolic-ref", "-q", "refs/remotes/origin/HEAD"); err == nil {
		f.OriginHead = strings.TrimPrefix(strings.TrimSpace(ref), "refs/remotes/origin/")
	}
	locals, err := output(ctx, repo, "for-each-ref", "--format=%(refname:lstrip=2)", "refs/heads")
	if err != nil {
		return "", err
	}
	f.Local = strings.Fields(locals)
	current, err := output(ctx, repo, "symbolic-ref", "-q", "--short", "HEAD")
	if err != nil && !exitedWith(err, 1) {
		return "", err
	}
	f.Current = strings.TrimSpace(current)
	if f.Chosen, err = c.ChosenBase(ctx, repo); err != nil {
		return "", err
	}
	return Base(f), nil
}

// Graph returns up to limit commits reachable from local and remote-tracking
// branches, newest first, the branches, and whether commits were left out.
func (CLI) Graph(ctx context.Context, repo string, limit int) ([]Commit, []Branch, bool, error) {
	refs, err := output(ctx, repo, "for-each-ref", "--format=%(refname)%09%(objectname)%09%(symref)", "refs/heads", "refs/remotes")
	if err != nil {
		return nil, nil, false, err
	}
	branches := []Branch{}
	for _, line := range strings.Split(refs, "\n") {
		parts := strings.Split(line, "\t")
		if len(parts) != 3 || parts[2] != "" {
			continue
		}
		b := Branch{SHA: parts[1]}
		if name, ok := strings.CutPrefix(parts[0], "refs/heads/"); ok {
			b.Name = name
		} else {
			b.Name, b.Remote = strings.TrimPrefix(parts[0], "refs/remotes/"), true
		}
		branches = append(branches, b)
	}
	if len(branches) == 0 {
		return []Commit{}, branches, false, nil
	}
	out, err := output(ctx, repo, "log", "-z", "--date-order", logFormat, "-n", strconv.Itoa(limit+1), "--branches", "--remotes", "--")
	if err != nil {
		return nil, nil, false, err
	}
	commits, err := parseCommits(out)
	if err != nil {
		return nil, nil, false, err
	}
	if len(commits) > limit {
		return commits[:limit], branches, true, nil
	}
	return commits, branches, false, nil
}

func parseCommits(out string) ([]Commit, error) {
	commits := []Commit{}
	for _, rec := range strings.Split(out, "\x00") {
		rec = strings.TrimPrefix(rec, "\n")
		if rec == "" {
			continue
		}
		f := strings.SplitN(rec, "\x1f", 5)
		if len(f) != 5 {
			return nil, fmt.Errorf("git log: unexpected record %q", rec)
		}
		at, err := time.Parse(time.RFC3339, f[3])
		if err != nil {
			return nil, fmt.Errorf("git log: %w", err)
		}
		parents := strings.Fields(f[1])
		if parents == nil {
			parents = []string{}
		}
		commits = append(commits, Commit{SHA: f[0], Parents: parents, Author: f[2], At: at.UTC(), Message: f[4]})
	}
	return commits, nil
}

// HasCommit reports whether sha names a commit in repo.
func (CLI) HasCommit(ctx context.Context, repo, sha string) (bool, error) {
	if !ValidSHA(sha) {
		return false, fmt.Errorf("not a full commit ID: %q", sha)
	}
	kind, err := output(ctx, repo, "cat-file", "-t", sha)
	if err != nil {
		// cat-file fails the same way for any object it cannot find.
		return false, nil
	}
	return strings.TrimSpace(kind) == "commit", nil
}

// CommitChanges returns what sha changed against its first parent, up to
// limit files.
func (CLI) CommitChanges(ctx context.Context, repo, sha string, limit int) (Changes, error) {
	if !ValidSHA(sha) {
		return Changes{}, fmt.Errorf("not a full commit ID: %q", sha)
	}
	parents, err := output(ctx, repo, "rev-list", "--parents", "-n", "1", sha, "--")
	if err != nil {
		return Changes{}, err
	}
	if ids := strings.Fields(parents); len(ids) > 1 {
		return treeChanges(ctx, repo, nil, limit, ids[1], sha)
	}
	return treeChanges(ctx, repo, nil, limit, "--root", sha)
}

// BranchChanges returns up to limit files the branch in dir changed since it
// left base, compared with that fork point: committed work only, so neither
// changes not committed yet nor what base gained later show.
func (c CLI) BranchChanges(ctx context.Context, dir, base string, limit int) (Changes, error) {
	root, err := c.Root(ctx, dir)
	if err != nil {
		return Changes{}, err
	}
	fork, err := output(ctx, root, "merge-base", "--end-of-options", base, "HEAD")
	if err != nil {
		return Changes{}, err
	}
	return treeChanges(ctx, root, nil, limit, strings.TrimSpace(fork), "HEAD")
}

// treeChanges reads what git diff-tree reports between two trees, with each
// file's lines before and after; trees are diff-tree's tree arguments
// and env is added to Git's environment.
func treeChanges(ctx context.Context, repo string, env []string, limit int, trees ...string) (Changes, error) {
	args := []string{"diff-tree", "-r", "-z", "--raw", "--numstat", "--no-ext-diff", "--no-textconv", "--no-abbrev", "--no-renames", "--no-commit-id"}
	out, err := outputEnv(ctx, repo, env, append(append(args, trees...), "--")...)
	if err != nil {
		return Changes{}, err
	}

	type entry struct {
		change           FileChange
		oldOID, newOID   string
		oldMode, newMode string
	}
	var entries []entry
	tokens := strings.Split(out, "\x00")
	// With -z, raw header/path pairs precede all numstat records.
	i := 0
	for ; i+1 < len(tokens) && strings.HasPrefix(tokens[i], ":"); i += 2 {
		// ":<old mode> <new mode> <old oid> <new oid> <status>" then the path.
		f := strings.Fields(strings.TrimPrefix(tokens[i], ":"))
		if len(f) != 5 || f[4] == "" {
			return Changes{}, fmt.Errorf("git diff-tree: unexpected record %q", tokens[i])
		}
		status, ok := ChangeStatus(f[4][0])
		if !ok {
			continue
		}
		entries = append(entries, entry{
			change:  FileChange{Path: tokens[i+1], Status: status},
			oldMode: f[0], newMode: f[1], oldOID: f[2], newOID: f[3],
		})
	}
	truncated := len(entries) > limit
	entries = entries[:min(len(entries), limit)]

	var oids []string
	for _, e := range entries {
		oids = append(oids, e.oldOID, e.newOID)
	}
	blobs, err := readBlobs(ctx, repo, env, oids, MaxFileBytes)
	if err != nil {
		return Changes{}, err
	}
	files := make([]FileChange, 0, len(entries))
	for _, e := range entries {
		c := e.change
		if c.Status != StatusAdded {
			c.Old, c.OldImage = blobSide(blobs, e.oldOID, e.oldMode)
		}
		if c.Status != StatusDeleted {
			c.New, c.NewImage = blobSide(blobs, e.newOID, e.newMode)
		}
		files = append(files, c)
	}
	stats, total := parseNumstat(tokens[i:], limit)
	return Changes{Files: files, Truncated: truncated, Stats: stats, Total: &total}, nil
}

// blob is an object's first bytes and its whole size.
type blob struct {
	data []byte
	size int64
}

// blobSide returns one side of a change: its lines, or the picture it is.
func blobSide(blobs map[string]blob, oid, mode string) ([]string, *Image) {
	b, ok := blobs[oid]
	if ok && b.size <= MaxImageBytes && ImageType(b.data) != "" {
		return nil, &Image{Blob: oid, Size: b.size}
	}
	return blobLines(blobs, oid, mode), nil
}

// blobLines returns a blob's lines; submodule commits have none.
func blobLines(blobs map[string]blob, oid, mode string) []string {
	if mode == "160000" || oid == zeroOID {
		return nil
	}
	b, ok := blobs[oid]
	if !ok {
		return nil
	}
	return Lines(b.data)
}

// readBlobs reads blobs with one `git cat-file --batch`. A blob larger than
// limit is kept as limit+1 bytes, so Lines refuses one over MaxFileBytes;
// missing objects and non-blobs are left out.
func readBlobs(ctx context.Context, repo string, env, oids []string, limit int64) (map[string]blob, error) {
	blobs := map[string]blob{}
	var want []string
	for _, oid := range oids {
		if ValidSHA(oid) && oid != zeroOID && !slices.Contains(want, oid) {
			want = append(want, oid)
		}
	}
	if len(want) == 0 {
		return blobs, nil
	}
	cmd := exec.CommandContext(ctx, "git", "cat-file", "--batch")
	cmd.Dir = repo
	cmd.Env = append(append(os.Environ(), "GIT_OPTIONAL_LOCKS=0"), env...)
	cmd.Stdin = strings.NewReader(strings.Join(want, "\n") + "\n")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	r := bufio.NewReader(stdout)
	readErr := func() error {
		for range want {
			header, err := r.ReadString('\n')
			if err != nil {
				return err
			}
			f := strings.Fields(header)
			if len(f) != 3 {
				// "<oid> missing"
				continue
			}
			size, err := strconv.ParseInt(f[2], 10, 64)
			if err != nil {
				return err
			}
			keep := min(size, limit+1)
			data := make([]byte, keep)
			if _, err := io.ReadFull(r, data); err != nil {
				return err
			}
			if _, err := io.CopyN(io.Discard, r, size-keep+1); err != nil {
				return err
			}
			if f[1] == "blob" {
				blobs[f[0]] = blob{data: data, size: size}
			}
		}
		return nil
	}()
	if err := cmd.Wait(); err != nil {
		return nil, fmt.Errorf("git cat-file in %s: %w: %s", repo, err, strings.TrimSpace(stderr.String()))
	}
	if readErr != nil {
		return nil, fmt.Errorf("git cat-file in %s: %w", repo, readErr)
	}
	return blobs, nil
}

// Tree returns up to limit file paths at sha.
func (CLI) Tree(ctx context.Context, repo, sha string, limit int) (Tree, error) {
	if !ValidSHA(sha) {
		return Tree{}, fmt.Errorf("not a full commit ID: %q", sha)
	}
	out, err := output(ctx, repo, "ls-tree", "-r", "-z", "--name-only", "--full-tree", sha)
	if err != nil {
		return Tree{}, err
	}
	paths := []string{}
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	if len(paths) > limit {
		return Tree{Paths: paths[:limit], Truncated: true}, nil
	}
	return Tree{Paths: paths}, nil
}

// File returns the lines of the file at path in sha, and false when no such
// file exists there.
func (CLI) File(ctx context.Context, repo, sha, path string) ([]string, bool, error) {
	if !ValidSHA(sha) || !ValidPath(path) {
		return nil, false, fmt.Errorf("invalid commit or path: %q %q", sha, path)
	}
	out, err := output(ctx, repo, "--literal-pathspecs", "ls-tree", "-z", "--full-tree", sha, "--", path)
	if err != nil {
		return nil, false, err
	}
	for _, rec := range strings.Split(out, "\x00") {
		// "<mode> <type> <oid>\t<path>"
		meta, name, ok := strings.Cut(rec, "\t")
		f := strings.Fields(meta)
		if !ok || name != path || len(f) != 3 || f[1] != "blob" {
			continue
		}
		blobs, err := readBlobs(ctx, repo, nil, []string{f[2]}, MaxFileBytes)
		if err != nil {
			return nil, false, err
		}
		return blobLines(blobs, f[2], f[0]), true, nil
	}
	return nil, false, nil
}

// Log returns up to limit commits on HEAD in dir that base does not have,
// newest first.
func (CLI) Log(ctx context.Context, dir, base string, limit int) ([]Commit, error) {
	return logRange(ctx, dir, base, "HEAD", limit)
}

// logRange is Log up to the commit tip names instead of HEAD.
func logRange(ctx context.Context, dir, base, tip string, limit int) ([]Commit, error) {
	out, err := output(ctx, dir, "log", "-z", logFormat, "-n", strconv.Itoa(limit), "--end-of-options", base+".."+tip, "--")
	if err != nil {
		return nil, err
	}
	return parseCommits(out)
}

// Divergence counts the commits HEAD in dir has that base lacks (ahead) and
// the reverse (behind).
func (CLI) Divergence(ctx context.Context, dir, base string) (int, int, error) {
	return divergence(ctx, dir, base, "HEAD")
}

// divergence is Divergence for the commit tip names instead of HEAD.
func divergence(ctx context.Context, dir, base, tip string) (int, int, error) {
	out, err := output(ctx, dir, "rev-list", "--left-right", "--count", "--end-of-options", base+"..."+tip, "--")
	if err != nil {
		return 0, 0, err
	}
	f := strings.Fields(out)
	if len(f) != 2 {
		return 0, 0, fmt.Errorf("git rev-list: unexpected output %q", out)
	}
	behind, err1 := strconv.Atoi(f[0])
	ahead, err2 := strconv.Atoi(f[1])
	if err := errors.Join(err1, err2); err != nil {
		return 0, 0, err
	}
	return ahead, behind, nil
}

// MergeBase returns the commit where HEAD in dir left base.
func (CLI) MergeBase(ctx context.Context, dir, base string) (Commit, error) {
	sha, err := output(ctx, dir, "merge-base", "--end-of-options", base, "HEAD")
	if err != nil {
		return Commit{}, err
	}
	out, err := output(ctx, dir, "log", "-z", logFormat, "-n", "1", "--end-of-options", strings.TrimSpace(sha), "--")
	if err != nil {
		return Commit{}, err
	}
	commits, err := parseCommits(out)
	if err != nil || len(commits) != 1 {
		return Commit{}, fmt.Errorf("git merge-base: no commit: %w", err)
	}
	return commits[0], nil
}

// WorkingChanges returns up to limit uncommitted changes in the worktree that
// contains dir: tracked and untracked files that are not ignored, compared
// with HEAD. It opens only files git status lists.
func (c CLI) WorkingChanges(ctx context.Context, dir string, limit int) (Changes, error) {
	root, err := c.Root(ctx, dir)
	if err != nil {
		return Changes{}, err
	}
	out, err := output(ctx, root, "status", "--porcelain=v2", "-z", "--untracked-files=all", "--no-renames")
	if err != nil {
		return Changes{}, err
	}
	type entry struct {
		change  FileChange
		oldOID  string
		oldMode string
		gone    bool
	}
	var entries []entry
	tokens := strings.Split(out, "\x00")
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		var e entry
		switch {
		case strings.HasPrefix(tok, "? "):
			e.change = FileChange{Path: tok[2:], Status: StatusAdded}
		case strings.HasPrefix(tok, "1 "), strings.HasPrefix(tok, "2 "):
			// "1 XY sub mH mI mW hH hI path"; type 2 adds a score and
			// the original path as the next token.
			n := 9
			if tok[0] == '2' {
				n = 10
				i++
			}
			f := strings.SplitN(tok, " ", n)
			if len(f) != n {
				return Changes{}, fmt.Errorf("git status: unexpected record %q", tok)
			}
			xy := f[1]
			e.change.Path = f[n-1]
			e.oldMode, e.oldOID = f[3], f[6]
			e.gone = xy[1] == 'D' || (xy[0] == 'D' && xy[1] == '.')
			switch {
			case e.gone:
				e.change.Status = StatusDeleted
			case e.oldMode == "000000":
				e.change.Status = StatusAdded
			default:
				e.change.Status = StatusModified
			}
		case strings.HasPrefix(tok, "u "):
			// "u XY sub m1 m2 m3 mW h1 h2 h3 path": compare with ours.
			f := strings.SplitN(tok, " ", 11)
			if len(f) != 11 {
				return Changes{}, fmt.Errorf("git status: unexpected record %q", tok)
			}
			e.change = FileChange{Path: f[10], Status: StatusModified}
			e.oldMode, e.oldOID = f[4], f[8]
		default:
			continue
		}
		entries = append(entries, e)
	}
	slices.SortFunc(entries, func(a, b entry) int { return strings.Compare(a.change.Path, b.change.Path) })
	truncated := len(entries) > limit
	entries = entries[:min(len(entries), limit)]

	var oids []string
	for _, e := range entries {
		oids = append(oids, e.oldOID)
	}
	blobs, err := readBlobs(ctx, root, nil, oids, MaxFileBytes)
	if err != nil {
		return Changes{}, err
	}
	files := make([]FileChange, 0, len(entries))
	var changedAt time.Time
	for _, e := range entries {
		ch := e.change
		if ch.Status != StatusAdded {
			ch.Old = blobLines(blobs, e.oldOID, e.oldMode)
		}
		if !e.gone {
			ch.New = workingLines(root, ch.Path)
			if at := modTime(root, ch.Path); at.After(changedAt) {
				changedAt = at
			}
		}
		files = append(files, ch)
	}
	return Changes{Files: files, Truncated: truncated, ChangedAt: changedAt}, nil
}

// modTime is when a file git listed was last written, or zero.
func modTime(root, rel string) time.Time {
	if !ValidPath(rel) {
		return time.Time{}
	}
	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return time.Time{}
	}
	return info.ModTime().UTC()
}

// WorkingTree returns up to limit file paths in the worktree that contains
// dir as it is now: tracked files that still exist and untracked files that
// are not ignored, in path order.
func (c CLI) WorkingTree(ctx context.Context, dir string, limit int) (Tree, error) {
	root, err := c.Root(ctx, dir)
	if err != nil {
		return Tree{}, err
	}
	listed, err := output(ctx, root, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return Tree{}, err
	}
	deleted, err := output(ctx, root, "ls-files", "-z", "--deleted")
	if err != nil {
		return Tree{}, err
	}
	gone := map[string]bool{}
	for _, p := range strings.Split(deleted, "\x00") {
		gone[p] = true
	}
	paths := []string{}
	for _, p := range strings.Split(listed, "\x00") {
		if p != "" && !gone[p] {
			paths = append(paths, p)
		}
	}
	// A conflicted file is listed once per stage.
	slices.Sort(paths)
	paths = slices.Compact(paths)
	if len(paths) > limit {
		return Tree{Paths: paths[:limit], Truncated: true}, nil
	}
	return Tree{Paths: paths}, nil
}

// WorkingFile returns the lines of the file at path in the worktree that
// contains dir, and false when git lists no such file there or it is gone.
// Like WorkingChanges it opens only files git itself lists.
func (c CLI) WorkingFile(ctx context.Context, dir, path string) ([]string, bool, error) {
	if !ValidPath(path) {
		return nil, false, fmt.Errorf("invalid path: %q", path)
	}
	root, err := c.Root(ctx, dir)
	if err != nil {
		return nil, false, err
	}
	out, err := output(ctx, root, "--literal-pathspecs", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", path)
	if err != nil {
		return nil, false, err
	}
	if !slices.Contains(strings.Split(out, "\x00"), path) {
		return nil, false, nil
	}
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(path))); err != nil {
		return nil, false, nil
	}
	return workingLines(root, path), true, nil
}

// workingLines reads a file git listed in the worktree at root without
// following symlinks out of it: a symlink shows its target, as Git stores it.
func workingLines(root, rel string) []string {
	if !ValidPath(rel) {
		return nil
	}
	full := filepath.Join(root, filepath.FromSlash(rel))
	realRoot, err1 := filepath.EvalSymlinks(root)
	parent, err2 := filepath.EvalSymlinks(filepath.Dir(full))
	if err1 != nil || err2 != nil {
		return nil
	}
	if parent != realRoot && !strings.HasPrefix(parent, realRoot+string(filepath.Separator)) {
		return nil
	}
	info, err := os.Lstat(full)
	if err != nil {
		return nil
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(full)
		if err != nil {
			return nil
		}
		return Lines([]byte(target))
	case info.Mode().IsRegular():
		f, err := os.Open(full)
		if err != nil {
			return nil
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
		if err != nil {
			return nil
		}
		return Lines(data)
	}
	return nil
}

// Worktrees lists the worktrees of the repository at repo, the main one
// first, leaving out bare ones and those whose folder is gone.
func (CLI) Worktrees(ctx context.Context, repo string) ([]Worktree, error) {
	out, err := output(ctx, repo, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	return present(parseWorktrees(out)), nil
}

// parseWorktrees reads "git worktree list --porcelain -z", leaving out bare
// and prunable worktrees.
func parseWorktrees(out string) []Worktree {
	var list []Worktree
	// Records end with an empty field; fields are "<name>[ <value>]".
	for _, rec := range strings.Split(out, "\x00\x00") {
		var w Worktree
		skip := false
		for _, field := range strings.Split(rec, "\x00") {
			name, value, _ := strings.Cut(field, " ")
			switch name {
			case "worktree":
				w.Path = value
			case "branch":
				w.Branch = strings.TrimPrefix(value, "refs/heads/")
			case "bare", "prunable":
				skip = true
			}
		}
		if w.Path == "" || skip {
			continue
		}
		list = append(list, w)
	}
	return list
}

// present resolves the worktrees' folders, leaving out those that are gone
// though git has not noticed yet.
func present(list []Worktree) []Worktree {
	var out []Worktree
	for _, w := range list {
		resolved, err := filepath.EvalSymlinks(w.Path)
		if err != nil {
			continue
		}
		w.Path = resolved
		out = append(out, w)
	}
	return out
}

// Changes returns the commit where the worktree's branch left the
// repository's base branch and the files changed since then, in the worktree
// itself included. Base is empty when there is no base or no shared history.
func (c CLI) Changes(ctx context.Context, root string) (string, []string, error) {
	repo, _, err := c.Checkout(ctx, root)
	if err != nil {
		return "", nil, err
	}
	branch, err := c.Base(ctx, repo)
	if err != nil || branch == "" {
		return "", nil, err
	}
	base := mergeBase(ctx, root, branch)
	if base == "" {
		return "", nil, nil
	}
	// Without renames a moved file lists both its old and new path, so a
	// test that watches either sees the move.
	diff, err := output(ctx, root, "diff", "--name-only", "-z", "--no-renames", base, "--", ".")
	if err != nil {
		return "", nil, err
	}
	untracked, err := output(ctx, root, "ls-files", "-z", "--others", "--exclude-standard", "--", ".")
	if err != nil {
		return "", nil, err
	}
	files := []string{}
	for _, name := range strings.Split(diff+untracked, "\x00") {
		if name != "" {
			files = append(files, name)
		}
	}
	slices.Sort(files)
	return base, slices.Compact(files), nil
}

// mergeBase finds where HEAD left branch, trying the local branch and then
// origin's; empty when HEAD has no commit or shares no history with it.
func mergeBase(ctx context.Context, root, branch string) string {
	for _, ref := range []string{"refs/heads/" + branch, "refs/remotes/origin/" + branch} {
		out, err := output(ctx, root, "merge-base", "HEAD", ref)
		if err == nil {
			return strings.TrimSpace(out)
		}
	}
	return ""
}
