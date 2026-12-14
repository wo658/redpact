package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Tracked is a CLI that follows the branches of every repository it is asked
// about without starting git while nothing moved.
//
// The runtime reads every worktree of every known repository whenever a
// checkout list is made: each start of git costs a fork, and a hundred
// worktrees cost hundreds a minute. Tracked answers from a snapshot of the
// repository's refs and worktrees, taken again only when the stat of the
// folders git rewrites on every ref or HEAD change differs. Git replaces a
// ref by renaming a lock file over it, so the folder holding it changes even
// when the file's size does not; git's own packed-refs snapshot and JGit's
// FileSnapshot rely on the same rule.
//
// What depends only on two commits, such as the commits a branch has that
// its base lacks, never changes and is kept by those commits.
// Uncommitted changes live in the worktree, not in .git, so they are not
// tracked here: the reads of them go to git as before.
type Tracked struct {
	CLI
	// racy is how long after the last change a snapshot is not trusted: a
	// change in the same clock tick as the stat would not show in it.
	racy time.Duration
	// maxAge retakes a snapshot that is trusted, as a backstop for a
	// change the stat cannot see, such as one on a network file system.
	maxAge time.Duration
	now    func() time.Time

	// noAheadBehind: this git has no %(ahead-behind) (before 2.41), so
	// branches are counted one at a time.
	noAheadBehind atomic.Bool

	mu    sync.Mutex
	repos map[string]*tracking
	pairs map[string]any
}

// maxPairs bounds the answers kept by commits; past it they start over.
const maxPairs = 4096

// NewTracked returns a Tracked that knows no repository yet.
func NewTracked() *Tracked {
	return &Tracked{
		racy:   time.Second,
		maxAge: 10 * time.Minute,
		now:    time.Now,
		repos:  map[string]*tracking{},
		pairs:  map[string]any{},
	}
}

// tracking is one repository's latest snapshot. Its lock makes callers that
// ask at once share one snapshot.
type tracking struct {
	mu   sync.Mutex
	snap *snapshot
}

// snapshot is what git said about a repository's refs and worktrees, and
// the stat it was taken under.
type snapshot struct {
	print   fingerprint
	takenAt time.Time
	// refs maps full ref names under refs/heads, refs/remotes and
	// refs/tags to their objects.
	refs map[string]string
	// originHead is the branch refs/remotes/origin/HEAD points at, without
	// "refs/remotes/origin/", or "".
	originHead string
	// worktrees as git lists them, before gone folders are left out.
	worktrees []Worktree
	// chosen is the base branch picked in the repository's config, or "".
	chosen string
}

// place is where a worktree folder's git data is.
type place struct {
	// gitDir holds the worktree's own HEAD; common the shared refs.
	gitDir, common string
}

// locate finds the git folders of the worktree at dir from its .git
// without starting git. ok is false for anything but a worktree's top
// folder with a .git, which the plain CLI then answers.
func locate(dir string) (place, bool) {
	dotgit := filepath.Join(dir, ".git")
	info, err := os.Lstat(dotgit)
	if err != nil {
		return place{}, false
	}
	gitDir := dotgit
	if !info.IsDir() {
		data, err := os.ReadFile(dotgit)
		if err != nil {
			return place{}, false
		}
		p, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir: ")
		if !ok {
			return place{}, false
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		gitDir = filepath.Clean(p)
	}
	common := gitDir
	if data, err := os.ReadFile(filepath.Join(gitDir, "commondir")); err == nil {
		c := strings.TrimSpace(string(data))
		if !filepath.IsAbs(c) {
			c = filepath.Join(gitDir, c)
		}
		common = filepath.Clean(c)
	}
	// A linked worktree names the shared folder by its real path, the main
	// worktree by the path it was opened at: one repository, one key.
	if real, err := filepath.EvalSymlinks(common); err == nil {
		common = real
	}
	return place{gitDir: gitDir, common: common}, true
}

// snapshotOf returns a trusted snapshot of the repository dir belongs to,
// taking one when the last cannot be trusted. ok is false when dir is not
// a worktree Tracked can follow or git cannot be read; the plain CLI then
// answers and says why.
func (t *Tracked) snapshotOf(ctx context.Context, dir string) (place, *snapshot, bool) {
	at, ok := locate(dir)
	if !ok {
		return place{}, nil, false
	}
	t.mu.Lock()
	tr := t.repos[at.common]
	if tr == nil {
		tr = &tracking{}
		t.repos[at.common] = tr
	}
	t.mu.Unlock()

	tr.mu.Lock()
	defer tr.mu.Unlock()
	// The time is read before the stat, so anything stamped after it may
	// have been missed by what git says next.
	start := t.now()
	print, err := fingerprintOf(at.common)
	if err != nil {
		return place{}, nil, false
	}
	if s := tr.snap; s != nil && s.print.equal(print) && t.trusted(s, start) {
		return at, s, true
	}
	s, err := take(ctx, dir)
	if err != nil {
		tr.snap = nil
		return place{}, nil, false
	}
	s.print, s.takenAt = print, start
	tr.snap = s
	return at, s, true
}

// trusted reports whether nothing could have changed unseen since s was
// taken.
func (t *Tracked) trusted(s *snapshot, now time.Time) bool {
	return s.print.latest.Before(s.takenAt.Add(-t.racy)) && now.Sub(s.takenAt) < t.maxAge
}

// take asks git for the refs, worktrees and chosen base of the repository
// dir belongs to: three processes whatever the number of worktrees.
func take(ctx context.Context, dir string) (*snapshot, error) {
	refs, err := output(ctx, dir, "for-each-ref", "--format=%(refname)%00%(objectname)%00%(symref)", "refs/heads", "refs/remotes", "refs/tags")
	if err != nil {
		return nil, err
	}
	s := &snapshot{refs: map[string]string{}}
	for _, line := range strings.Split(refs, "\n") {
		f := strings.Split(line, "\x00")
		if len(f) != 3 {
			continue
		}
		if f[0] == "refs/remotes/origin/HEAD" {
			s.originHead = strings.TrimPrefix(f[2], "refs/remotes/origin/")
		}
		if f[2] == "" {
			s.refs[f[0]] = f[1]
		}
	}
	list, err := output(ctx, dir, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	s.worktrees = parseWorktrees(list)
	if s.chosen, err = (CLI{}).ChosenBase(ctx, dir); err != nil {
		return nil, err
	}
	return s, nil
}

// headLine reads the HEAD of the worktree whose own git folder is gitDir:
// "ref: refs/heads/<branch>" or a commit.
func headLine(gitDir string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(data)), true
}

// headOf returns the commit HEAD of the worktree at gitDir names in s. ok
// is false when HEAD cannot be read or names a branch with no commit yet.
func headOf(s *snapshot, gitDir string) (string, bool) {
	line, ok := headLine(gitDir)
	if !ok {
		return "", false
	}
	if ref, isRef := strings.CutPrefix(line, "ref: "); isRef {
		commit, ok := s.refs[ref]
		return commit, ok && strings.HasPrefix(ref, "refs/heads/")
	}
	if len(line) != len(zeroOID) && len(line) != 64 {
		return "", false
	}
	return line, true
}

// commitOf resolves a branch name as git does, to the extent s knows: ok is
// false for anything that could resolve elsewhere, such as a tag, a
// special ref like FETCH_HEAD or a revision expression, which the plain
// CLI then answers.
func commitOf(s *snapshot, at place, name string) (string, bool) {
	if name == "" || strings.ContainsAny(name, "^~:@{}*?[\\ ") || strings.HasPrefix(name, "-") {
		return "", false
	}
	for _, dir := range []string{at.gitDir, at.common} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return "", false
		}
	}
	// git's order: refs/<name>, then tags, branches and remotes.
	for _, ref := range []string{"refs/" + name, "refs/tags/" + name, "refs/heads/" + name, "refs/remotes/" + name} {
		if sha, ok := s.refs[ref]; ok {
			if strings.HasPrefix(ref, "refs/tags/") {
				// An annotated tag names a tag object, not its commit.
				return "", false
			}
			return sha, true
		}
	}
	return "", false
}

// pair returns the answer kept for key or computes and keeps it. The answer
// depends only on commits, so it never goes stale.
func (t *Tracked) pair(key string, compute func() (any, error)) (any, error) {
	t.mu.Lock()
	v, ok := t.pairs[key]
	t.mu.Unlock()
	if ok {
		return v, nil
	}
	v, err := compute()
	if err != nil {
		return nil, err
	}
	t.keep(key, v)
	return v, nil
}

func (t *Tracked) keep(key string, v any) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.pairs) >= maxPairs {
		t.pairs = map[string]any{}
	}
	t.pairs[key] = v
}

// Base returns the branch work in repo is merged into (Base).
func (t *Tracked) Base(ctx context.Context, repo string) (string, error) {
	at, s, ok := t.snapshotOf(ctx, repo)
	if !ok {
		return t.CLI.Base(ctx, repo)
	}
	line, ok := headLine(at.gitDir)
	if !ok {
		return t.CLI.Base(ctx, repo)
	}
	// A branch with no commit yet is still the current one; a detached
	// HEAD has none.
	current, _ := strings.CutPrefix(line, "ref: refs/heads/")
	if current == line {
		current = ""
	}
	f := BaseFacts{OriginHead: s.originHead, Current: current, Local: []string{}, Chosen: s.chosen}
	for ref := range s.refs {
		if name, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
			f.Local = append(f.Local, name)
		}
	}
	slices.Sort(f.Local)
	return Base(f), nil
}

// Worktrees lists the worktrees of the repository at repo, the main one
// first, leaving out bare ones and those whose folder is gone. A folder
// deleted without git noticing leaves .git as it was, so that is checked
// on every call.
func (t *Tracked) Worktrees(ctx context.Context, repo string) ([]Worktree, error) {
	_, s, ok := t.snapshotOf(ctx, repo)
	if !ok {
		return t.CLI.Worktrees(ctx, repo)
	}
	return present(s.worktrees), nil
}

// Resolve returns the object a revision names, or "" when none. A branch's
// commit comes from the snapshot.
func (t *Tracked) Resolve(ctx context.Context, dir, rev string) (string, error) {
	if name, ok := strings.CutSuffix(rev, "^{commit}"); ok {
		if at, s, ok := t.snapshotOf(ctx, dir); ok {
			if sha, ok := commitOf(s, at, name); ok {
				return sha, nil
			}
		}
	}
	return t.CLI.Resolve(ctx, dir, rev)
}

// tips returns the commits of HEAD in dir and of base, or ok false when
// either is not known from the snapshot.
func (t *Tracked) tips(ctx context.Context, dir, base string) (tip, baseCommit string, ok bool) {
	at, s, ok := t.snapshotOf(ctx, dir)
	if !ok {
		return "", "", false
	}
	tip, ok = headOf(s, at.gitDir)
	if !ok {
		return "", "", false
	}
	baseCommit, ok = commitOf(s, at, base)
	return tip, baseCommit, ok
}

type aheadBehind struct{ ahead, behind int }

// Divergence counts the commits HEAD in dir has that base lacks (ahead) and
// the reverse (behind). When the base moves, every branch is counted again
// in one git process rather than one per worktree.
func (t *Tracked) Divergence(ctx context.Context, dir, base string) (int, int, error) {
	tip, baseCommit, ok := t.tips(ctx, dir, base)
	if !ok {
		return t.CLI.Divergence(ctx, dir, base)
	}
	key := "divergence\x00" + tip + "\x00" + baseCommit
	t.mu.Lock()
	_, found := t.pairs[key]
	t.mu.Unlock()
	if !found && !t.noAheadBehind.Load() {
		// A git too old for %(ahead-behind) fails the same way each time;
		// a canceled read says nothing about it.
		if err := t.countBranches(ctx, dir, baseCommit); err != nil && ctx.Err() == nil {
			t.noAheadBehind.Store(true)
		}
	}
	v, err := t.pair(key, func() (any, error) {
		ahead, behind, err := divergence(ctx, dir, baseCommit, tip)
		return aheadBehind{ahead, behind}, err
	})
	if err != nil {
		return 0, 0, err
	}
	d := v.(aheadBehind)
	return d.ahead, d.behind, nil
}

// countBranches keeps how far every local branch is from baseCommit, with
// %(ahead-behind) (git 2.41 and later).
func (t *Tracked) countBranches(ctx context.Context, dir, baseCommit string) error {
	out, err := output(ctx, dir, "for-each-ref", "--format=%(objectname) %(ahead-behind:"+baseCommit+")", "refs/heads")
	if err != nil {
		return err
	}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) != 3 {
			continue
		}
		ahead, err1 := strconv.Atoi(f[1])
		behind, err2 := strconv.Atoi(f[2])
		if err1 != nil || err2 != nil {
			return fmt.Errorf("git for-each-ref: unexpected output %q", line)
		}
		t.keep("divergence\x00"+f[0]+"\x00"+baseCommit, aheadBehind{ahead, behind})
	}
	return nil
}

// Log returns up to limit commits on HEAD in dir that base does not have,
// newest first.
func (t *Tracked) Log(ctx context.Context, dir, base string, limit int) ([]Commit, error) {
	tip, baseCommit, ok := t.tips(ctx, dir, base)
	if !ok {
		return t.CLI.Log(ctx, dir, base, limit)
	}
	v, err := t.pair("log\x00"+tip+"\x00"+baseCommit+"\x00"+strconv.Itoa(limit), func() (any, error) {
		return logRange(ctx, dir, baseCommit, tip, limit)
	})
	if err != nil {
		return nil, err
	}
	// Callers own what they get; the kept answer is shared.
	return slices.Clone(v.([]Commit)), nil
}

// BranchFiles lists up to limit files the branch in dir changed since it
// left base (CLI.BranchFiles).
func (t *Tracked) BranchFiles(ctx context.Context, dir, base string, limit int) ([]FileStat, error) {
	tip, baseCommit, ok := t.tips(ctx, dir, base)
	if !ok {
		return t.CLI.BranchFiles(ctx, dir, base, limit)
	}
	v, err := t.pair("files\x00"+tip+"\x00"+baseCommit+"\x00"+strconv.Itoa(limit), func() (any, error) {
		return branchFiles(ctx, dir, baseCommit, tip, limit)
	})
	if err != nil {
		return nil, err
	}
	return slices.Clone(v.([]FileStat)), nil
}

// Start returns the commit the branch checked out in dir was made at, from
// the first entry of its reflog, and the commit at HEAD. start is "" when
// HEAD is detached or the reflog no longer goes back to the branch's
// making.
func (CLI) Start(ctx context.Context, dir string) (start, tip string, err error) {
	out, err := output(ctx, dir, "rev-parse", "--verify", "-q", "HEAD")
	if err != nil && !exitedWith(err, 1) {
		return "", "", err
	}
	// Exit 1 means there is no commit yet.
	tip = strings.TrimSpace(out)
	if at, ok := locate(dir); ok {
		start = branchStart(at)
	}
	return start, tip, nil
}

// Start is CLI.Start with HEAD read from the snapshot.
func (t *Tracked) Start(ctx context.Context, dir string) (start, tip string, err error) {
	at, s, ok := t.snapshotOf(ctx, dir)
	if !ok {
		return t.CLI.Start(ctx, dir)
	}
	tip, ok = headOf(s, at.gitDir)
	if !ok {
		return t.CLI.Start(ctx, dir)
	}
	return branchStart(at), tip, nil
}

// branchStart reads where the branch checked out at at was made: the new
// commit of the first entry of its reflog, when that entry made the ref
// (its old commit is zero). Git appends to the log and never rewrites its
// head except when expiring it, so a branch moved later keeps its start.
func branchStart(at place) string {
	line, ok := headLine(at.gitDir)
	if !ok {
		return ""
	}
	branch, ok := strings.CutPrefix(line, "ref: refs/heads/")
	if !ok {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(at.common, "logs", "refs", "heads", filepath.FromSlash(branch)))
	if err != nil {
		return ""
	}
	first, _, _ := strings.Cut(string(data), "\n")
	f := strings.Fields(first)
	if len(f) < 2 || strings.Trim(f[0], "0") != "" {
		return ""
	}
	return f[1]
}
