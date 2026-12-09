package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// repoWithWorktree makes a repository with one commit and a linked
// worktree on branch feature, both under real (symlink-free) paths.
func repoWithWorktree(t *testing.T) (repo, wt string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo, wt = filepath.Join(root, "repo"), filepath.Join(root, "wt")
	git(t, root, "init", "-q", "-b", "main", repo)
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "first")
	git(t, repo, "worktree", "add", "-q", "-b", "feature", wt)
	return repo, wt
}

// recorder keeps the changes a watcher reports.
type recorder struct {
	mu  sync.Mutex
	got []StateChange
}

func (r *recorder) add(c StateChange) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = append(r.got, c)
}

// waitFor waits until want was reported, and fails after a few seconds.
func (r *recorder) waitFor(t *testing.T, want StateChange) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		ok := slices.Contains(r.got, want)
		r.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	t.Fatalf("changes = %+v, want %+v among them", r.got, want)
}

func (r *recorder) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = nil
}

func started(t *testing.T, repo string) (*Watcher, *recorder) {
	return startedQuiet(t, repo, 20*time.Millisecond)
}

func startedQuiet(t *testing.T, repo string, quiet time.Duration) (*Watcher, *recorder) {
	t.Helper()
	rec := &recorder{}
	w, err := NewWatcher(rec.add, WatchOptions{Quiet: quiet})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	w.Sync([]string{repo})
	return w, rec
}

func TestReportsTheWorktreeThatChanged(t *testing.T) {
	repo, wt := repoWithWorktree(t)
	_, rec := started(t, repo)

	cases := []struct {
		name string
		do   func()
		want StateChange
	}{
		{"commit in a linked worktree", func() { git(t, wt, "commit", "-q", "--allow-empty", "-m", "two") }, StateChange{Repo: repo, Worktree: wt}},
		{"staged file in a linked worktree", func() {
			if err := os.WriteFile(filepath.Join(wt, "a.txt"), []byte("a"), 0o644); err != nil {
				t.Fatal(err)
			}
			git(t, wt, "add", "a.txt")
		}, StateChange{Repo: repo, Worktree: wt}},
		{"branch switch in the main worktree", func() { git(t, repo, "switch", "-q", "-c", "other") }, StateChange{Repo: repo, Worktree: repo}},
		{"a branch every worktree sees moved", func() { git(t, repo, "branch", "-q", "-f", "main", "feature") }, StateChange{Repo: repo}},
		{"a branch under a folder was made", func() { git(t, repo, "branch", "-q", "team/x") }, StateChange{Repo: repo}},
		// Recent git moves only the branch on such a commit, leaving the
		// worktree's own HEAD and index alone; update-ref does the same
		// on every version.
		{"the branch a linked worktree has checked out moved", func() {
			git(t, repo, "commit", "-q", "--allow-empty", "-m", "three")
			git(t, repo, "update-ref", "refs/heads/feature", "HEAD")
		}, StateChange{Repo: repo, Worktree: wt}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec.reset()
			tc.do()
			rec.waitFor(t, tc.want)
		})
	}
}

// A worktree added after the watch started is reported, and then watched.
func TestFollowsNewWorktrees(t *testing.T) {
	repo, wt := repoWithWorktree(t)
	_, rec := started(t, repo)

	added := filepath.Join(filepath.Dir(wt), "wt2")
	git(t, repo, "worktree", "add", "-q", "-b", "second", added)
	// The watcher adds the new worktree's folder before it reports this.
	rec.waitFor(t, StateChange{Repo: repo})

	rec.reset()
	git(t, added, "commit", "-q", "--allow-empty", "-m", "in wt2")
	rec.waitFor(t, StateChange{Repo: repo, Worktree: added})
}

// git makes a linked worktree's folder, and its gitdir file, before it
// writes where the worktree is. A folder read in that moment is watched
// anyway, and its changes are named for the worktree once gitdir says
// where it is.
func TestFollowsWorktreesReadBeforeGitWroteThem(t *testing.T) {
	repo, wt := repoWithWorktree(t)
	_, rec := started(t, repo)

	own := filepath.Join(repo, ".git", "worktrees", "wt2")
	if err := os.Mkdir(own, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(own, "gitdir"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	rec.waitFor(t, StateChange{Repo: repo})

	added := filepath.Join(filepath.Dir(wt), "wt2")
	if err := os.WriteFile(filepath.Join(own, "gitdir"), []byte(filepath.Join(added, ".git")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec.reset()
	if err := os.WriteFile(filepath.Join(own, "HEAD"), []byte("ref: refs/heads/second\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec.waitFor(t, StateChange{Repo: repo, Worktree: added})
}

func TestWorktreeOf(t *testing.T) {
	root := t.TempDir()
	tests := []struct {
		name   string
		gitdir string
		want   string
	}{
		{"absolute path", filepath.Join(root, "wt", ".git") + "\n", filepath.Join(root, "wt")},
		{"not written yet", "", ""},
		{"written in part", filepath.Join(root, "w"), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			own := t.TempDir()
			if err := os.WriteFile(filepath.Join(own, "gitdir"), []byte(tt.gitdir), 0o644); err != nil {
				t.Fatal(err)
			}
			if got := worktreeOf(own); got != tt.want {
				t.Fatalf("worktreeOf = %q, want %q", got, tt.want)
			}
		})
	}
}

// Lock files git writes before a rename, and a burst of writes, come out
// as one change per worktree.
func TestGathersBursts(t *testing.T) {
	repo, wt := repoWithWorktree(t)
	// The quiet time is far longer than one git command, even on a busy
	// machine, so the burst never straddles it.
	_, rec := startedQuiet(t, repo, time.Second)

	for i := range 5 {
		if err := os.WriteFile(filepath.Join(wt, "f.txt"), []byte{byte(i)}, 0o644); err != nil {
			t.Fatal(err)
		}
		git(t, wt, "add", "f.txt")
	}
	rec.waitFor(t, StateChange{Repo: repo, Worktree: wt})
	time.Sleep(1200 * time.Millisecond)
	rec.mu.Lock()
	defer rec.mu.Unlock()
	n := 0
	for _, c := range rec.got {
		if c.Worktree == wt {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("got %d changes for one burst, want one", n)
	}
}

// A repository left out of Sync is no longer watched.
func TestSyncDropsRepositories(t *testing.T) {
	repo, wt := repoWithWorktree(t)
	w, rec := started(t, repo)

	w.Sync(nil)
	rec.reset()
	git(t, wt, "commit", "-q", "--allow-empty", "-m", "unwatched")
	time.Sleep(200 * time.Millisecond)
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if len(rec.got) != 0 {
		t.Fatalf("changes = %+v after the repository was dropped, want none", rec.got)
	}
}

// Past the watch budget the watcher adds nothing more and says so; the
// web's polling still covers what it misses.
func TestStopsAtBudget(t *testing.T) {
	repo, _ := repoWithWorktree(t)
	rec := &recorder{}
	w, err := NewWatcher(rec.add, WatchOptions{Quiet: 20 * time.Millisecond, Budget: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	w.Sync([]string{repo})
	if !w.Full() {
		t.Fatal("Full = false with a budget of one entry, want true")
	}
}

// A path that is not a git repository is skipped, not an error.
func TestSkipsNonRepositories(t *testing.T) {
	rec := &recorder{}
	w, err := NewWatcher(rec.add, WatchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	w.Sync([]string{t.TempDir(), filepath.Join(t.TempDir(), "gone")})
}
