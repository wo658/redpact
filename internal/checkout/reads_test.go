package checkout

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
)

// tallyGit counts the reads List repeats for every checkout, and can
// hold Source until release is closed.
type tallyGit struct {
	fakeGit
	sources, divergences, worktreeLists atomic.Int32
	release                             chan struct{}
}

func (g *tallyGit) Source(ctx context.Context, dir string) (evidence.SourceState, error) {
	g.sources.Add(1)
	if g.release != nil {
		<-g.release
	}
	return g.fakeGit.Source(ctx, dir)
}

func (g *tallyGit) Divergence(ctx context.Context, dir, base string) (int, int, error) {
	g.divergences.Add(1)
	return g.fakeGit.Divergence(ctx, dir, base)
}

func (g *tallyGit) Worktrees(ctx context.Context, repo string) ([]git.Worktree, error) {
	g.worktreeLists.Add(1)
	return g.fakeGit.Worktrees(ctx, repo)
}

type movingClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *movingClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *movingClock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func listedRegistry(t *testing.T, fg *tallyGit, clock evidence.Clock) *Registry {
	t.Helper()
	fg.branches = map[string]string{"/wt/a": "feature-a"}
	fg.source = map[string]evidence.SourceState{"/wt/a": {Commit: "c1"}}
	r := New(fg, &fakeStore{}, clock)
	finished := run("r1", "aaaaaaaaaaaa", "/wt/a", evidence.StatusFinished, t0)
	// A run that names its code makes listing read the code again.
	finished.Source = &evidence.Source{End: &evidence.SourceState{Commit: "c1"}}
	r.Note(context.Background(), finished)
	// Note itself reads git; count only what listing does.
	fg.sources.Store(0)
	fg.divergences.Store(0)
	fg.worktreeLists.Store(0)
	return r
}

// Lists within the time to live share what git said; after it they read
// git again.
func TestListReusesGitReadsWithinTTL(t *testing.T) {
	fg := &tallyGit{}
	clock := &movingClock{now: t0}
	r := listedRegistry(t, fg, clock)
	r.CacheReads(2 * time.Second)

	r.List()
	r.List()
	if s, d, w := fg.sources.Load(), fg.divergences.Load(), fg.worktreeLists.Load(); s != 1 || d != 1 || w != 1 {
		t.Fatalf("two lists read source %d, divergence %d, worktrees %d times; want 1 each", s, d, w)
	}

	fg.source["/wt/a"] = evidence.SourceState{Commit: "c2"}
	clock.add(2 * time.Second)
	r.List()
	if s := fg.sources.Load(); s != 2 {
		t.Fatalf("source read %d times after the time to live, want 2", s)
	}
}

// Lists that overlap share one read, even with no time to live left.
func TestListSharesReadsInFlight(t *testing.T) {
	fg := &tallyGit{release: make(chan struct{})}
	r := listedRegistry(t, fg, &movingClock{now: t0})
	r.CacheReads(2 * time.Second)

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { r.List() })
	}
	// Let every List reach the held read before it answers.
	deadline := time.Now().Add(5 * time.Second)
	for fg.sources.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	close(fg.release)
	wg.Wait()
	if s := fg.sources.Load(); s != 1 {
		t.Fatalf("four overlapping lists read source %d times, want 1", s)
	}
}

// Get answers about one checkout as it is now, so it never reuses a read:
// a report is submitted and a run judged on what it says.
func TestGetReadsGitAfresh(t *testing.T) {
	fg := &tallyGit{}
	r := listedRegistry(t, fg, &movingClock{now: t0})
	r.CacheReads(2 * time.Second)

	r.List()
	r.Get("aaaaaaaaaaaa")
	if s := fg.sources.Load(); s != 2 {
		t.Fatalf("list then get read source %d times, want 2", s)
	}
}

// Forget drops what was read, so a change git reported shows at once.
func TestForgetDropsReads(t *testing.T) {
	fg := &tallyGit{}
	r := listedRegistry(t, fg, &movingClock{now: t0})
	r.CacheReads(2 * time.Second)

	r.List()
	r.Forget()
	r.List()
	if s := fg.sources.Load(); s != 2 {
		t.Fatalf("source read %d times across Forget, want 2", s)
	}
}

// Events that say a checkout's code, verdict, report or delivery changed
// drop the kept reads; the many log and output lines do not.
func TestHeardForgetsOnChangeEvents(t *testing.T) {
	for _, tc := range []struct {
		event  evidence.EventType
		forget bool
	}{
		{evidence.RunQueued, true},
		{evidence.RunFinished, true},
		{evidence.ReportUpdated, true},
		{evidence.MergeState, true},
		{evidence.AgentFinished, true},
		{evidence.CheckoutChanged, true},
		{evidence.TestLog, false},
		{evidence.AgentOutput, false},
		{evidence.TestFinished, false},
	} {
		t.Run(string(tc.event), func(t *testing.T) {
			fg := &tallyGit{}
			r := listedRegistry(t, fg, &movingClock{now: t0})
			r.CacheReads(2 * time.Second)
			r.List()
			r.Heard(evidence.Event{Type: tc.event})
			r.List()
			want := int32(1)
			if tc.forget {
				want = 2
			}
			if s := fg.sources.Load(); s != want {
				t.Fatalf("source read %d times, want %d", s, want)
			}
		})
	}
}

// Repos lists the known repositories from memory, without asking git.
func TestReposReadsNoGit(t *testing.T) {
	fg := &tallyGit{}
	r := listedRegistry(t, fg, &movingClock{now: t0})
	r.Note(context.Background(), run("r2", "bbbbbbbbbbbb", "/wt/b", evidence.StatusFinished, t0))
	fg.calls = 0

	got := r.Repos()
	if !slices.Equal(got, []string{"/repo"}) {
		t.Fatalf("repos = %v, want [/repo] once", got)
	}
	if fg.calls != 0 || fg.sources.Load() != 0 || fg.worktreeLists.Load() != 0 {
		t.Fatal("Repos asked git")
	}
}

func TestLocateSkipsReviewState(t *testing.T) {
	fg := &tallyGit{}
	r := listedRegistry(t, fg, &movingClock{now: t0})
	c, ok := r.Locate("aaaaaaaaaaaa")
	if !ok || c.Path != "/wt/a" {
		t.Fatalf("located %+v, %v", c, ok)
	}
	if got := fg.sources.Load(); got != 0 {
		t.Fatalf("locating the checkout read its source %d times", got)
	}
}
