package checkout

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
)

// Every command registers its worktree first and uses only the ID and the
// path of the answer, so adding hashes no worktree.
func TestAddReadsNoSource(t *testing.T) {
	ctx := context.Background()
	fg := &tallyGit{}
	fg.branches = map[string]string{"/wt/a": "feature-a"}
	fg.source = map[string]evidence.SourceState{"/wt/a": {Commit: "c1"}}
	r := New(fg, fakeClock{})
	finished := run("r1", evidence.CheckoutID("/wt/a"), "/wt/a", evidence.StatusFinished, t0)
	finished.Source = &evidence.Source{End: &evidence.SourceState{Commit: "c1"}}
	r.Note(ctx, finished)
	got, err := r.Add(ctx, "/wt/a")
	if err != nil {
		t.Fatal(err)
	}
	if got.Path != "/wt/a" || got.LastRunID == nil || *got.LastRunID != "r1" || got.Verdict == nil {
		t.Fatalf("added = %+v, want the known checkout with its last run", got)
	}
	if n := fg.sources.Load(); n != 0 {
		t.Fatalf("adding a known worktree read its source %d times, want 0", n)
	}
}

// A worktree without a run is found by its path and repository alone; where
// it stands against the base is counted once, when it is read in full.
func TestDiscoveryCountsNoDivergence(t *testing.T) {
	fg := &tallyGit{}
	r := listedRegistry(t, fg, &movingClock{now: t0})
	fg.worktrees = []git.Worktree{{Path: "/wt/new", Branch: "feature-new"}}
	id := evidence.CheckoutID("/wt/new")

	c, ok := r.Locate(id)
	if !ok || c.Path != "/wt/new" || c.Repo != "/repo" || c.Branch != "feature-new" {
		t.Fatalf("located %+v, %v; want the new worktree of /repo", c, ok)
	}
	if n := fg.divergences.Load(); n != 0 {
		t.Fatalf("locating a worktree counted its divergence %d times, want 0", n)
	}

	got, ok := r.Get(id)
	if !ok || got.Ahead == nil || *got.Ahead != 2 {
		t.Fatalf("Get = %+v, %v; want the divergence filled in", got, ok)
	}
	if n := fg.divergences.Load(); n != 1 {
		t.Fatalf("reading the worktree counted its divergence %d times, want 1", n)
	}

	fg.divergences.Store(0)
	r.List()
	if n := fg.divergences.Load(); n != 2 {
		t.Fatalf("listing two worktrees counted divergence %d times, want 2", n)
	}
}

// Projects are made of repositories, which the checkouts in memory name.
func TestProjectsReadNoWorktree(t *testing.T) {
	ctx := context.Background()
	r, fg := testedRegistry("/repo/w0", "/repo/w1", "/other/w0")
	s := NewService(&fakeBoardGit{}, fakeFiles{}, r)
	projects, err := s.Projects(ctx)
	if err != nil || len(projects) != 2 {
		t.Fatalf("projects = %+v, %v; want the two repositories", projects, err)
	}
	if _, err := s.Stack(ctx, evidence.RepoID("/repo")); err != nil {
		t.Fatal(err)
	}
	if n := fg.calls.Load(); n != 0 {
		t.Fatalf("projects and a stack read git %d times, want 0", n)
	}
}

// The settings are read and digested per checkout with a verdict; lists
// share that like their git reads, and Get still asks afresh.
func TestListDigestsSettingsOncePerTTL(t *testing.T) {
	fg := &tallyGit{}
	fg.branches = map[string]string{"/wt/a": "feature-a"}
	fg.source = map[string]evidence.SourceState{"/wt/a": {Commit: "c1"}}
	clock := &movingClock{now: t0}
	r := New(fg, clock)
	r.CacheReads(time.Minute)
	var digests atomic.Int32
	r.UseSettings(func(string, string) (string, error) {
		digests.Add(1)
		return "s1", nil
	})
	finished := run("r1", "aaaaaaaaaaaa", "/wt/a", evidence.StatusFinished, t0)
	finished.Source = &evidence.Source{End: &evidence.SourceState{Commit: "c1"}}
	finished.Settings = "s1"
	r.Note(context.Background(), finished)

	r.List()
	r.List()
	if n := digests.Load(); n != 1 {
		t.Fatalf("two lists digested the settings %d times, want 1", n)
	}
	r.Get("aaaaaaaaaaaa")
	if n := digests.Load(); n != 2 {
		t.Fatalf("Get after the lists left %d digests, want 2: it asks afresh", n)
	}
	clock.add(2 * time.Minute)
	r.List()
	if n := digests.Load(); n != 3 {
		t.Fatalf("a list past the time to live left %d digests, want 3", n)
	}
}
