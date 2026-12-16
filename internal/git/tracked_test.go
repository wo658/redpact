package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// countGit puts a git on PATH that logs each start and runs the real one,
// and returns how many times git started so far.
func countGit(t *testing.T) func() int {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "starts")
	script := "#!/bin/sh\necho x >> '" + log + "'\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() int {
		data, err := os.ReadFile(log)
		if err != nil {
			return 0
		}
		return strings.Count(string(data), "\n")
	}
}

// branchReads is everything Tracked answers from its snapshot.
type branchReads struct {
	Base      string
	Worktrees any
	Ahead     int
	Behind    int
	Log       any
	Files     any
	Resolved  string
	Errors    []string
}

// branchReader is the part of git Tracked answers.
type branchReader interface {
	Base(ctx context.Context, repo string) (string, error)
	Divergence(ctx context.Context, dir, base string) (int, int, error)
	Resolve(ctx context.Context, dir, rev string) (string, error)
}

func readBranches(g branchReader, worktrees func() (any, error), log, files func() (any, error), repo, wt string) branchReads {
	ctx := context.Background()
	var r branchReads
	note := func(err error) {
		if err != nil {
			r.Errors = append(r.Errors, err.Error())
		}
	}
	var err error
	r.Base, err = g.Base(ctx, repo)
	note(err)
	r.Worktrees, err = worktrees()
	note(err)
	r.Ahead, r.Behind, err = g.Divergence(ctx, wt, "main")
	note(err)
	r.Log, err = log()
	note(err)
	r.Files, err = files()
	note(err)
	r.Resolved, err = g.Resolve(ctx, repo, "main^{commit}")
	note(err)
	return r
}

func trackedReads(tr *Tracked, repo, wt string) branchReads {
	ctx := context.Background()
	return readBranches(tr,
		func() (any, error) { return tr.Worktrees(ctx, repo) },
		func() (any, error) { return tr.Log(ctx, wt, "main", 50) },
		func() (any, error) { return tr.BranchFiles(ctx, wt, "main", 50) },
		repo, wt)
}

func cliReads(repo, wt string) branchReads {
	ctx := context.Background()
	c := CLI{}
	return readBranches(c,
		func() (any, error) { return c.Worktrees(ctx, repo) },
		func() (any, error) { return c.Log(ctx, wt, "main", 50) },
		func() (any, error) { return c.BranchFiles(ctx, wt, "main", 50) },
		repo, wt)
}

// newTracked returns a Tracked that trusts a snapshot as soon as it is
// taken, so a test sees moves caught by the stat alone.
func newTracked() *Tracked {
	tr := NewTracked()
	tr.racy = 0
	return tr
}

// The runtime reads every worktree of every known repository whenever the
// web or a loop lists checkouts. Nothing in a repository moved means git
// has nothing new to say, so no git process may start.
func TestTrackedStartsNoGitWhenNothingMoved(t *testing.T) {
	repo, wt, _ := historyRepo(t)
	starts := countGit(t)
	tr := newTracked()
	if got, want := trackedReads(tr, repo, wt), cliReads(repo, wt); !reflect.DeepEqual(got, want) {
		t.Fatalf("Tracked reads\n%+v\nwant\n%+v", got, want)
	}
	before := starts()
	for range 3 {
		trackedReads(tr, repo, wt)
	}
	if n := starts() - before; n != 0 {
		t.Fatalf("git started %d times with nothing moved, want none", n)
	}
}

// Each way git moves a branch, a HEAD or the list of worktrees must show in
// the stat of the folders Tracked watches.
func TestTrackedSeesEveryMove(t *testing.T) {
	tests := []struct {
		name string
		// setup runs before Tracked first reads the repository.
		setup func(t *testing.T, repo, wt string)
		move  func(t *testing.T, repo, wt string)
	}{
		{name: "a commit on the worktree's branch", move: func(t *testing.T, _, wt string) {
			write(t, wt, "more.txt", "more\n")
			commit(t, wt, "f2")
		}},
		{name: "a commit on the base branch", move: func(t *testing.T, repo, _ string) {
			write(t, repo, "base.txt", "base\n")
			commit(t, repo, "third")
		}},
		{name: "the worktree switches to a new branch with a slash", move: func(t *testing.T, _, wt string) {
			gitRun(t, wt, "checkout", "-q", "-b", "agent/fix")
			write(t, wt, "fix.txt", "fix\n")
			commit(t, wt, "fix")
		}},
		{
			// Moving a branch from elsewhere, as fetch, branch -f or another
			// worktree's push do, rewrites only the nested folder its ref is
			// in: the worktree's own folder and index stay as they are.
			name: "a nested branch moved from outside its worktree",
			setup: func(t *testing.T, _, wt string) {
				gitRun(t, wt, "checkout", "-q", "-b", "agent/deep/fix")
				write(t, wt, "deep.txt", "1\n")
				commit(t, wt, "deep 1")
			},
			move: func(t *testing.T, repo, _ string) {
				gitRun(t, repo, "update-ref", "refs/heads/agent/deep/fix", "main")
			},
		},
		{name: "a new worktree", move: func(t *testing.T, repo, _ string) {
			gitRun(t, repo, "worktree", "add", "-q", "-b", "other", filepath.Join(t.TempDir(), "other"))
		}},
		{name: "a commit, then refs packed", move: func(t *testing.T, repo, wt string) {
			write(t, wt, "packed.txt", "p\n")
			commit(t, wt, "before pack")
			gitRun(t, repo, "pack-refs", "--all", "--prune")
		}},
		{
			name:  "a packed branch moved by a commit",
			setup: func(t *testing.T, repo, _ string) { gitRun(t, repo, "pack-refs", "--all", "--prune") },
			move: func(t *testing.T, _, wt string) {
				write(t, wt, "after.txt", "a\n")
				commit(t, wt, "after pack")
			},
		},
		{name: "the base branch reset back", move: func(t *testing.T, repo, _ string) {
			gitRun(t, repo, "reset", "-q", "--hard", "HEAD~1")
		}},
		{name: "a base branch chosen", move: func(t *testing.T, repo, _ string) {
			gitRun(t, repo, "config", "redpact.base", "feature")
		}},
		{
			name:  "a chosen base branch cleared",
			setup: func(t *testing.T, repo, _ string) { gitRun(t, repo, "config", "redpact.base", "feature") },
			move:  func(t *testing.T, repo, _ string) { gitRun(t, repo, "config", "--unset", "redpact.base") },
		},
		{name: "the worktree detached", move: func(t *testing.T, _, wt string) {
			gitRun(t, wt, "checkout", "-q", "--detach", "HEAD~1")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, wt, _ := historyRepo(t)
			if tt.setup != nil {
				tt.setup(t, repo, wt)
			}
			starts := countGit(t)
			tr := newTracked()
			trackedReads(tr, repo, wt)
			before := starts()
			trackedReads(tr, repo, wt)
			if n := starts() - before; n != 0 {
				t.Fatalf("git started %d times before the move, want none", n)
			}
			tt.move(t, repo, wt)
			if got, want := trackedReads(tr, repo, wt), cliReads(repo, wt); !reflect.DeepEqual(got, want) {
				t.Fatalf("after the move Tracked reads\n%+v\nwant\n%+v", got, want)
			}
		})
	}
}

// A snapshot taken in the same instant as a change could miss it, so one
// taken too soon after the last change is not trusted.
func TestTrackedDoesNotTrustAYoungSnapshot(t *testing.T) {
	repo, _, _ := historyRepo(t)
	// A change stamped later than the snapshot is one it may have missed.
	soon := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(repo, ".git"), soon, soon); err != nil {
		t.Fatal(err)
	}
	starts := countGit(t)
	tr := newTracked()
	ctx := context.Background()
	if _, err := tr.Base(ctx, repo); err != nil {
		t.Fatal(err)
	}
	before := starts()
	if _, err := tr.Base(ctx, repo); err != nil {
		t.Fatal(err)
	}
	if starts() == before {
		t.Fatal("a snapshot taken right after a change was trusted")
	}
}

func TestStart(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name      string
		setup     func(t *testing.T, repo, wt string)
		wantStart string // a key of the repo's commits, or "" for none
	}{
		{name: "a branch made by worktree add", wantStart: "first"},
		{name: "a branch reset after it was made", setup: func(t *testing.T, _, wt string) {
			gitRun(t, wt, "reset", "-q", "--hard", "HEAD~1")
		}, wantStart: "first"},
		{name: "a detached worktree", setup: func(t *testing.T, _, wt string) {
			gitRun(t, wt, "checkout", "-q", "--detach")
		}, wantStart: ""},
		{name: "a branch whose reflog was expired", setup: func(t *testing.T, repo, _ string) {
			gitRun(t, repo, "reflog", "expire", "--expire=all", "--all")
		}, wantStart: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, wt, sha := historyRepo(t)
			if tt.setup != nil {
				tt.setup(t, repo, wt)
			}
			want := sha[tt.wantStart]
			tip := head(t, wt)
			for name, g := range map[string]interface {
				Start(context.Context, string) (string, string, error)
			}{"CLI": CLI{}, "Tracked": newTracked()} {
				start, gotTip, err := g.Start(ctx, wt)
				if err != nil || start != want || gotTip != tip {
					t.Fatalf("%s.Start = %q, %q, %v; want %q, %q", name, start, gotTip, err, want, tip)
				}
			}
		})
	}
}

// The board asks every worktree where its branch was made, so Tracked
// answers from files and its snapshot alone.
func TestTrackedStartStartsNoGit(t *testing.T) {
	repo, wt, _ := historyRepo(t)
	starts := countGit(t)
	tr := newTracked()
	ctx := context.Background()
	if _, err := tr.Base(ctx, repo); err != nil {
		t.Fatal(err)
	}
	before := starts()
	if _, _, err := tr.Start(ctx, wt); err != nil {
		t.Fatal(err)
	}
	if n := starts() - before; n != 0 {
		t.Fatalf("git started %d times, want none", n)
	}
}
