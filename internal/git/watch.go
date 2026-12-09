package git

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// StateChange names what moved. Worktree is the worktree whose HEAD or index
// changed; it is empty when something every worktree of Repo shares moved,
// such as a branch or the list of worktrees.
type StateChange struct {
	Repo     string
	Worktree string
}

// WatchOptions tune a Watcher; zero values take the defaults.
type WatchOptions struct {
	// Quiet is how long a change waits for more before it is reported, so
	// git's lock-then-rename writes come out as one.
	Quiet time.Duration
	// Budget bounds the folder entries watched. On macOS each costs a file
	// descriptor; past it the watcher adds nothing more and Full says so.
	Budget int
}

const (
	defaultQuiet  = 250 * time.Millisecond
	defaultBudget = 8192
)

// kind says what a watched folder holds.
type kind int

const (
	// common is a repository's git folder: packed-refs for every worktree,
	// and HEAD and index for the main one.
	common kind = iota
	// gitdir is a linked worktree's own folder: its HEAD and index.
	gitdir
	// refs is a folder under refs/heads or refs/remotes.
	refs
	// worktrees lists the linked worktrees.
	worktrees
)

type target struct {
	kind     kind
	repo     string
	worktree string
	cost     int
}

// Watcher reports changes to the repositories given to Sync. It is safe
// for concurrent use.
type Watcher struct {
	report func(StateChange)
	quiet  time.Duration
	budget int
	fs     *fsnotify.Watcher

	mu      sync.Mutex
	targets map[string]target
	repos   map[string]bool
	used    int
	full    bool
	pending map[StateChange]*time.Timer
	closed  bool
	done    chan struct{}
}

// NewWatcher starts a watcher that calls report, from its own goroutine, after
// each change has been quiet for a moment.
func NewWatcher(report func(StateChange), o WatchOptions) (*Watcher, error) {
	fs, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &Watcher{
		report: report, quiet: o.Quiet, budget: o.Budget, fs: fs,
		targets: map[string]target{}, repos: map[string]bool{},
		pending: map[StateChange]*time.Timer{}, done: make(chan struct{}),
	}
	if w.quiet <= 0 {
		w.quiet = defaultQuiet
	}
	if w.budget <= 0 {
		w.budget = defaultBudget
	}
	go w.loop()
	return w, nil
}

// Sync makes the watched repositories those given, by the path of their
// main worktree. A path that is not a repository is skipped.
func (w *Watcher) Sync(repos []string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	want := map[string]bool{}
	for _, r := range repos {
		want[r] = true
	}
	for r := range w.repos {
		if !want[r] {
			w.dropRepo(r)
		}
	}
	for r := range want {
		if !w.repos[r] {
			w.addRepo(r)
		}
	}
}

// Full reports whether the budget stopped the watcher from adding a
// folder; what it misses is then seen only by asking git again.
func (w *Watcher) Full() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.full
}

// Close stops watching; no change is reported after it returns.
func (w *Watcher) Close() error {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return nil
	}
	w.closed = true
	for _, t := range w.pending {
		t.Stop()
	}
	w.mu.Unlock()
	err := w.fs.Close()
	<-w.done
	return err
}

// addRepo watches a repository's shared git folder, its refs and each of
// its worktrees. w.mu is held.
func (w *Watcher) addRepo(repo string) {
	dir := filepath.Join(repo, ".git")
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return
	}
	w.repos[repo] = true
	w.add(dir, target{kind: common, repo: repo, worktree: repo})
	for _, sub := range []string{"refs/heads", "refs/remotes"} {
		w.addTree(filepath.Join(dir, sub), repo)
	}
	w.addWorktrees(repo)
}

// addWorktrees watches the folder that lists linked worktrees and the
// folder of each. w.mu is held.
func (w *Watcher) addWorktrees(repo string) {
	list := filepath.Join(repo, ".git", "worktrees")
	if _, err := os.Stat(list); err != nil {
		// git makes it with the first linked worktree; the common folder's
		// watch sees that and comes back here.
		return
	}
	w.add(list, target{kind: worktrees, repo: repo})
	entries, err := os.ReadDir(list)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		own := filepath.Join(list, e.Name())
		path := worktreeOf(own)
		if t, ok := w.targets[own]; ok {
			if t.worktree == "" && path != "" {
				t.worktree = path
				w.targets[own] = t
			}
			continue
		}
		// git may not have written gitdir yet. The folder is watched
		// anyway, and heard names the worktree once gitdir is written.
		w.add(own, target{kind: gitdir, repo: repo, worktree: path})
	}
}

// worktreeOf reads where a linked worktree lives from its git folder, as
// `git worktree list` does: the gitdir file names its .git file. It is
// empty while git has not finished writing gitdir.
func worktreeOf(own string) string {
	b, err := os.ReadFile(filepath.Join(own, "gitdir"))
	if err != nil {
		return ""
	}
	dotgit := strings.TrimSpace(string(b))
	if filepath.Base(dotgit) != ".git" {
		return ""
	}
	if !filepath.IsAbs(dotgit) {
		dotgit = filepath.Join(own, dotgit)
	}
	return filepath.Dir(filepath.Clean(dotgit))
}

// addTree watches a refs folder and the folders below it, since branch
// names with a slash are kept in folders. w.mu is held.
func (w *Watcher) addTree(dir, repo string) {
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		w.add(path, target{kind: refs, repo: repo})
		return nil
	})
}

// add watches one folder within the budget. w.mu is held.
func (w *Watcher) add(dir string, t target) {
	if _, ok := w.targets[dir]; ok {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	t.cost = len(entries) + 1
	if w.used+t.cost > w.budget {
		w.full = true
		return
	}
	if err := w.fs.Add(dir); err != nil {
		return
	}
	w.used += t.cost
	w.targets[dir] = t
}

// dropRepo stops watching every folder of a repository. w.mu is held.
func (w *Watcher) dropRepo(repo string) {
	delete(w.repos, repo)
	for dir, t := range w.targets {
		if t.repo == repo {
			w.forget(dir)
		}
	}
}

// forget stops watching one folder. w.mu is held.
func (w *Watcher) forget(dir string) {
	t, ok := w.targets[dir]
	if !ok {
		return
	}
	_ = w.fs.Remove(dir)
	delete(w.targets, dir)
	w.used -= t.cost
}

func (w *Watcher) loop() {
	defer close(w.done)
	for {
		select {
		case e, ok := <-w.fs.Events:
			if !ok {
				return
			}
			w.heard(e)
		case _, ok := <-w.fs.Errors:
			// An error loses some events at most; the web still asks git
			// again from time to time.
			if !ok {
				return
			}
		}
	}
}

// heard turns one file event into the change it stands for, if any.
func (w *Watcher) heard(e fsnotify.Event) {
	if e.Op == fsnotify.Chmod {
		return
	}
	name := filepath.Base(e.Name)
	if strings.HasSuffix(name, ".lock") {
		// git writes x.lock and renames it over x; x's own event follows.
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	dir := filepath.Dir(e.Name)
	t, ok := w.targets[dir]
	if !ok {
		// A watched folder itself was removed or renamed.
		if gone, ok := w.targets[e.Name]; ok && (e.Has(fsnotify.Remove) || e.Has(fsnotify.Rename)) {
			w.forget(e.Name)
			if gone.kind == gitdir {
				w.later(StateChange{Repo: gone.repo})
			}
		}
		return
	}
	switch t.kind {
	case common:
		switch name {
		case "HEAD", "index":
			w.later(StateChange{Repo: t.repo, Worktree: t.worktree})
		case "packed-refs":
			w.later(StateChange{Repo: t.repo})
		case "worktrees":
			// The first linked worktree made the folder.
			w.addWorktrees(t.repo)
			w.later(StateChange{Repo: t.repo})
		}
	case gitdir:
		if t.worktree == "" {
			if t.worktree = worktreeOf(dir); t.worktree == "" {
				return
			}
			w.targets[dir] = t
		}
		if name == "HEAD" || name == "index" {
			w.later(StateChange{Repo: t.repo, Worktree: t.worktree})
		}
	case refs:
		if info, err := os.Stat(e.Name); err == nil && info.IsDir() {
			w.addTree(e.Name, t.repo)
		}
		w.later(StateChange{Repo: t.repo})
		w.checkedOut(t.repo, e.Name)
	case worktrees:
		w.addWorktrees(t.repo)
		w.later(StateChange{Repo: t.repo})
	}
}

// checkedOut reports each worktree of repo that has the branch at path
// checked out. Recent git moves only the branch on a commit in a linked
// worktree, leaving that worktree's HEAD and index as they were, so the
// branch is what says the worktree changed. w.mu is held.
func (w *Watcher) checkedOut(repo, path string) {
	name, err := filepath.Rel(filepath.Join(repo, ".git"), path)
	if err != nil {
		return
	}
	ref := "ref: " + filepath.ToSlash(name)
	for dir, t := range w.targets {
		if t.repo != repo || t.worktree == "" || (t.kind != common && t.kind != gitdir) {
			continue
		}
		head, err := os.ReadFile(filepath.Join(dir, "HEAD"))
		if err == nil && strings.TrimSpace(string(head)) == ref {
			w.later(StateChange{Repo: repo, Worktree: t.worktree})
		}
	}
}

// later reports c once it has been quiet for w.quiet. w.mu is held.
func (w *Watcher) later(c StateChange) {
	if t, ok := w.pending[c]; ok {
		t.Reset(w.quiet)
		return
	}
	w.pending[c] = time.AfterFunc(w.quiet, func() {
		w.mu.Lock()
		delete(w.pending, c)
		closed := w.closed
		if c.Worktree == "" && !closed && w.repos[c.Repo] {
			// git makes a worktree's folder before it writes where the
			// worktree is, so it is read again once things are quiet.
			w.addWorktrees(c.Repo)
		}
		w.mu.Unlock()
		if !closed {
			w.report(c)
		}
	})
}
