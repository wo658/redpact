package checkout

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
)

var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func run(id, checkout, path string, status evidence.Status, started time.Time) evidence.Run {
	r := evidence.Run{Info: evidence.Info{ID: id, CheckoutID: checkout, Worktree: path, Status: status, StartedAt: started}}
	if status == evidence.StatusFinished {
		r.FinishedAt = started.Add(time.Minute)
		r.Verdict = evidence.Verdict{State: evidence.StateReady, Reasons: []evidence.Reason{}}
	}
	return r
}

func TestNote(t *testing.T) {
	fg := &fakeGit{branches: map[string]string{"/wt/a": "feature-a"}}
	r := New(fg, fakeClock{})
	ctx := context.Background()

	r.Note(ctx, run("r1", "aaaaaaaaaaaa", "/wt/a", evidence.StatusQueued, time.Time{}))
	got, ok := r.Get("aaaaaaaaaaaa")
	if !ok {
		t.Fatal("checkout unknown after a queued run")
	}
	if got.Repo != "/repo" || got.Path != "/wt/a" || got.Branch != "feature-a" || *got.LastRunID != "r1" || got.Verdict != nil || !got.UpdatedAt.Equal(t0) {
		t.Fatalf("checkout = %+v, want repo, path, branch, last run and no verdict yet", got)
	}
	// A repository in no list is its own project.
	// "816fc349d3fa" is the repo ID of "/repo".
	if want := "816fc349d3fa"; got.RepoID != want || got.ProjectID != want {
		t.Fatalf("repoId = %q, projectId = %q; want both %q", got.RepoID, got.ProjectID, want)
	}
	if got.Base == nil || *got.Base != "main" || got.Ahead == nil || *got.Ahead != 2 || got.Behind == nil || *got.Behind != 1 {
		t.Fatalf("base, ahead, behind = %v, %v, %v; want main, 2, 1", got.Base, got.Ahead, got.Behind)
	}

	r.Note(ctx, run("r1", "aaaaaaaaaaaa", "/wt/a", evidence.StatusFinished, t0.Add(time.Hour)))
	got, _ = r.Get("aaaaaaaaaaaa")
	if got.Verdict == nil || got.Verdict.State != evidence.StateReady || !got.UpdatedAt.Equal(t0.Add(time.Hour+time.Minute)) {
		t.Fatalf("checkout = %+v, want the finished run's verdict and time", got)
	}

	// A newer queued run keeps the last verdict.
	r.Note(ctx, run("r2", "aaaaaaaaaaaa", "/wt/a", evidence.StatusQueued, time.Time{}))
	got, _ = r.Get("aaaaaaaaaaaa")
	if *got.LastRunID != "r2" || got.Verdict == nil {
		t.Fatalf("checkout = %+v, want last run r2 and the earlier verdict", got)
	}
}

// A branch switched after the last run shows at once: a report names it, and
// a pull request pushes to it.
func TestBranchFollowsTheWorktree(t *testing.T) {
	id := evidence.CheckoutID("/wt/a")
	tests := []struct {
		name      string
		worktrees []git.Worktree
		want      string
	}{
		{name: "switched", worktrees: []git.Worktree{{Path: "/repo", Branch: "main"}, {Path: "/wt/a", Branch: "new-work"}}, want: "new-work"},
		{name: "detached", worktrees: []git.Worktree{{Path: "/wt/a"}}, want: ""},
		{name: "gone keeps what the run said", worktrees: []git.Worktree{{Path: "/repo", Branch: "main"}}, want: "old-work"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fg := &fakeGit{branches: map[string]string{"/wt/a": "old-work"}}
			r := New(fg, fakeClock{})
			r.Note(context.Background(), run("r1", id, "/wt/a", evidence.StatusFinished, t0))
			fg.worktrees = tt.worktrees

			if got, _ := r.Get(id); got.Branch != tt.want {
				t.Errorf("Get: branch = %q, want %q", got.Branch, tt.want)
			}
			for _, c := range r.List() {
				if c.ID == id && c.Branch != tt.want {
					t.Errorf("List: branch = %q, want %q", c.Branch, tt.want)
				}
			}
		})
	}
}

// The other worktrees of a known repository are listed before their first
// run.
func TestDiscoversWorktrees(t *testing.T) {
	fg := &fakeGit{branches: map[string]string{"/wt/a": "feature-a"}}
	r := New(fg, fakeClock{})
	ctx := context.Background()
	fg.worktrees = []git.Worktree{{Path: "/repo", Branch: "main"}, {Path: "/wt/a", Branch: "feature-a"}, {Path: "/wt/new", Branch: "feature-new"}}

	if got := r.List(); len(got) != 0 {
		t.Fatalf("list = %+v, want nothing before any repository is known", got)
	}
	a := evidence.CheckoutID("/wt/a")
	r.Note(ctx, run("r1", a, "/wt/a", evidence.StatusFinished, t0.Add(time.Hour)))

	list := r.List()
	var ids []string
	for _, c := range list {
		ids = append(ids, c.ID)
	}
	fresh, main := evidence.CheckoutID("/wt/new"), evidence.CheckoutID("/repo")
	// The one with a run is newest; the discovered tie on first-seen time.
	want := []string{a, fresh, main}
	if fresh > main {
		want = []string{a, main, fresh}
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("list = %v, want %v", ids, want)
	}
	got, ok := r.Get(fresh)
	if !ok || got.Path != "/wt/new" || got.Branch != "feature-new" || got.Repo != "/repo" || got.RepoID != list[0].RepoID ||
		got.LastRunID != nil || got.Verdict != nil || !got.UpdatedAt.Equal(t0) {
		t.Fatalf("discovered = %+v, %v; want /wt/new of the same repository without a run", got, ok)
	}
	if got.Base == nil || *got.Base != "main" || got.Ahead == nil || *got.Ahead != 2 {
		t.Fatalf("discovered base, ahead = %v, %v; want main, 2", got.Base, got.Ahead)
	}
	if _, ok := r.Get("ffffffffffff"); ok {
		t.Fatal("an unknown ID was found")
	}

	// Its first run makes it an ordinary checkout, listed once.
	r.Note(ctx, run("r2", fresh, "/wt/new", evidence.StatusQueued, time.Time{}))
	if list := r.List(); len(list) != 3 {
		t.Fatalf("list has %d checkouts, want 3", len(list))
	}
	if got, _ := r.Get(fresh); got.LastRunID == nil || *got.LastRunID != "r2" {
		t.Fatalf("after a run = %+v, want last run r2", got)
	}

	// A worktree git no longer lists is gone.
	fg.worktrees = fg.worktrees[:2]
	if _, ok := r.Get(main); !ok {
		t.Fatal("the main worktree is not listed")
	}
	fg.worktrees = nil
	if _, ok := r.Get(main); ok {
		t.Fatal("a worktree fg no longer lists is still found")
	}
}

func TestLoadAndList(t *testing.T) {
	fg := &fakeGit{branches: map[string]string{}}
	r := New(fg, fakeClock{})
	// Newest first, as the store lists them.
	runs := []evidence.Run{
		run("r3", "bbbbbbbbbbbb", "/wt/b", evidence.StatusFinished, t0.Add(2*time.Hour)),
		run("r2", "aaaaaaaaaaaa", "/wt/a", evidence.StatusFinished, t0.Add(time.Hour)),
		run("r1", "aaaaaaaaaaaa", "/wt/a", evidence.StatusFinished, t0),
	}
	r.Load(context.Background(), runs)
	list := r.List()
	if len(list) != 2 || list[0].ID != "bbbbbbbbbbbb" || list[1].ID != "aaaaaaaaaaaa" {
		t.Fatalf("list = %+v, want b then a, newest first", list)
	}
	if *list[1].LastRunID != "r2" {
		t.Fatalf("a's last run = %s, want r2", *list[1].LastRunID)
	}
	if fg.calls != 2 {
		t.Fatalf("git asked %d times, want once per checkout", fg.calls)
	}
}

func TestNoteSurvivesGitErrors(t *testing.T) {
	r := New(&fakeGit{err: errors.New("gone")}, fakeClock{})
	r.Note(context.Background(), run("r1", "aaaaaaaaaaaa", "/wt/gone", evidence.StatusQueued, time.Time{}))
	got, ok := r.Get("aaaaaaaaaaaa")
	if !ok || got.Path != "/wt/gone" || got.Repo != "" || got.Base != nil || got.Ahead != nil {
		t.Fatalf("checkout = %+v, %v; want it known with an empty repo and no base", got, ok)
	}
}

func TestNoBase(t *testing.T) {
	r := New(&fakeGit{branches: map[string]string{}, noBase: true}, fakeClock{})
	r.Note(context.Background(), run("r1", "aaaaaaaaaaaa", "/wt/a", evidence.StatusQueued, time.Time{}))
	got, _ := r.Get("aaaaaaaaaaaa")
	if got.Repo != "/repo" || got.Base != nil || got.Ahead != nil || got.Behind != nil {
		t.Fatalf("checkout = %+v, want a repo without base, ahead or behind", got)
	}
}

func TestQueuePosition(t *testing.T) {
	r := New(&fakeGit{branches: map[string]string{}}, fakeClock{})
	ctx := context.Background()
	r.Note(ctx, run("r1", "aaaaaaaaaaaa", "/wt/a", evidence.StatusQueued, time.Time{}))
	r.Note(ctx, run("r2", "bbbbbbbbbbbb", "/wt/b", evidence.StatusQueued, time.Time{}))

	position := func(c evidence.Checkout) any {
		if c.QueuePosition == nil {
			return nil
		}
		return *c.QueuePosition
	}
	tests := []struct {
		name  string
		queue Queue
		want  map[string]any
	}{
		{name: "no queue", want: map[string]any{"aaaaaaaaaaaa": nil, "bbbbbbbbbbbb": nil}},
		{name: "one waiting", queue: fakeQueue{"bbbbbbbbbbbb": 1}, want: map[string]any{"aaaaaaaaaaaa": nil, "bbbbbbbbbbbb": 1}},
		{name: "both waiting", queue: fakeQueue{"aaaaaaaaaaaa": 2, "bbbbbbbbbbbb": 1}, want: map[string]any{"aaaaaaaaaaaa": 2, "bbbbbbbbbbbb": 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.queue != nil {
				r.UseQueue(tt.queue)
			}
			for _, c := range r.List() {
				if got := position(c); got != tt.want[c.ID] {
					t.Errorf("List: %s queuePosition = %v, want %v", c.ID, got, tt.want[c.ID])
				}
			}
			for id, want := range tt.want {
				c, _ := r.Get(id)
				if got := position(c); got != want {
					t.Errorf("Get: %s queuePosition = %v, want %v", id, got, want)
				}
			}
		})
	}
}

type fakeQueue map[string]int

func (q fakeQueue) QueuePositions() map[string]int { return q }

type fakeGit struct {
	branches map[string]string
	// rootErr, when set, is what Root answers for every folder.
	rootErr error
	err     error
	noBase  bool
	calls   int
	// source is what worktrees hold now; baseCommit is where main is now.
	source     map[string]evidence.SourceState
	sourceErr  error
	baseCommit string
	// worktrees is what git lists for every repository.
	worktrees []git.Worktree
	// roots maps a folder to the top of its worktree; nil makes every
	// folder its own top.
	roots map[string]string
}

func (g *fakeGit) Root(_ context.Context, dir string) (string, error) {
	if g.rootErr != nil {
		return "", g.rootErr
	}
	if g.roots == nil {
		return dir, nil
	}
	root, ok := g.roots[dir]
	if !ok {
		return "", errors.New("not a git repository")
	}
	return root, nil
}

func (g *fakeGit) Source(_ context.Context, dir string) (evidence.SourceState, error) {
	return g.source[dir], g.sourceErr
}

func (g *fakeGit) Resolve(_ context.Context, _, rev string) (string, error) {
	if rev != "main^{commit}" {
		return "", errors.New("unexpected revision " + rev)
	}
	return g.baseCommit, nil
}

func (g *fakeGit) Base(context.Context, string) (string, error) {
	if g.noBase {
		return "", nil
	}
	return "main", g.err
}

func (g *fakeGit) Divergence(_ context.Context, dir, base string) (int, int, error) {
	return 2, 1, g.err
}

func (g *fakeGit) Checkout(_ context.Context, dir string) (string, string, error) {
	g.calls++
	return "/repo", g.branches[dir], g.err
}

func (g *fakeGit) Worktrees(_ context.Context, repo string) ([]git.Worktree, error) {
	return g.worktrees, g.err
}

type fakeClock struct{}

func (fakeClock) Now() time.Time { return t0 }

// Only a full run sets a checkout's verdict; change and named runs are
// listed but never make it ready.
func TestVerdictComesFromFullRuns(t *testing.T) {
	scoped := func(id string, sc config.Scope, at time.Time) evidence.Run {
		r := run(id, "aaaaaaaaaaaa", "/wt/a", evidence.StatusFinished, at)
		r.Scope = sc
		if sc != config.ScopeFull && sc != "" {
			r.Verdict = evidence.Verdict{State: evidence.StateUnverified, Reasons: []evidence.Reason{evidence.ReasonPartial}}
		}
		return r
	}
	ctx := context.Background()

	r := New(&fakeGit{branches: map[string]string{}}, fakeClock{})
	r.Note(ctx, scoped("r1", config.ScopeChange, t0))
	got, _ := r.Get("aaaaaaaaaaaa")
	if *got.LastRunID != "r1" || got.LastFullRunID != nil || got.Verdict != nil {
		t.Fatalf("after a change run: %+v, want last run r1 and no verdict", got)
	}
	r.Note(ctx, scoped("r2", config.ScopeFull, t0.Add(time.Hour)))
	r.Note(ctx, scoped("r3", config.ScopeNamed, t0.Add(2*time.Hour)))
	got, _ = r.Get("aaaaaaaaaaaa")
	if *got.LastRunID != "r3" || got.LastFullRunID == nil || *got.LastFullRunID != "r2" || got.Verdict == nil || got.Verdict.State != evidence.StateReady {
		t.Fatalf("after full then named: %+v, want last run r3 and r2's ready verdict", got)
	}

	// Load reads the same from runs listed newest first; a run from before
	// scopes counts as full.
	r = New(&fakeGit{branches: map[string]string{}}, fakeClock{})
	r.Load(ctx, []evidence.Run{scoped("r3", config.ScopeChange, t0.Add(2*time.Hour)), scoped("r2", "", t0.Add(time.Hour)), scoped("r1", config.ScopeFull, t0)})
	got, _ = r.Get("aaaaaaaaaaaa")
	if *got.LastRunID != "r3" || got.LastFullRunID == nil || *got.LastFullRunID != "r2" || got.Verdict == nil || got.Verdict.State != evidence.StateReady {
		t.Fatalf("after load: %+v, want last run r3 and r2's verdict", got)
	}
}

// A checkout's verdict is its last finished run's only while the worktree
// still holds the code that run tested and the base branch has not moved.
func TestVerdictFollowsTheWorktree(t *testing.T) {
	tested := evidence.SourceState{Commit: "c1", Changes: "h", Tree: "t1"}
	ready := evidence.Verdict{State: evidence.StateReady, Reasons: []evidence.Reason{}}
	tests := []struct {
		name       string
		branch     string
		now        evidence.SourceState
		sourceErr  error
		baseCommit string
		want       evidence.Verdict
	}{
		{name: "nothing moved", branch: "feature", now: tested, baseCommit: "b1", want: ready},
		{name: "the tested changes were committed as they were", branch: "feature", now: evidence.SourceState{Commit: "c2", Tree: "t1"}, baseCommit: "b1", want: ready},
		{name: "the code changed", branch: "feature", now: evidence.SourceState{Commit: "c2", Tree: "t2"}, baseCommit: "b1", want: evidence.Verdict{State: evidence.StateStale, Reasons: []evidence.Reason{evidence.ReasonSourceChanged}}},
		{name: "the base branch moved", branch: "feature", now: tested, baseCommit: "b2", want: evidence.Verdict{State: evidence.StateStale, Reasons: []evidence.Reason{evidence.ReasonBaseMoved}}},
		{name: "both moved", branch: "feature", now: evidence.SourceState{Commit: "c2", Tree: "t2"}, baseCommit: "b2", want: evidence.Verdict{State: evidence.StateStale, Reasons: []evidence.Reason{evidence.ReasonSourceChanged, evidence.ReasonBaseMoved}}},
		{name: "the base branch's own checkout moves with its commits", branch: "main", now: evidence.SourceState{Commit: "b2", Tree: "t1"}, baseCommit: "b2", want: ready},
		{name: "a worktree that cannot be read keeps its verdict", branch: "feature", sourceErr: errors.New("gone"), baseCommit: "b1", want: ready},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fg := &fakeGit{
				branches:   map[string]string{"/wt/a": tt.branch},
				source:     map[string]evidence.SourceState{"/wt/a": tt.now},
				sourceErr:  tt.sourceErr,
				baseCommit: tt.baseCommit,
			}
			finished := run("r1", "aaaaaaaaaaaa", "/wt/a", evidence.StatusFinished, t0)
			finished.Source = &evidence.Source{Start: &tested, End: &tested}
			finished.Base = &evidence.BaseRef{Branch: "main", Commit: "b1"}

			noted := New(fg, fakeClock{})
			noted.Note(context.Background(), finished)
			loaded := New(fg, fakeClock{})
			loaded.Load(context.Background(), []evidence.Run{finished})
			for name, r := range map[string]*Registry{"noted": noted, "loaded": loaded} {
				got, _ := r.Get("aaaaaaaaaaaa")
				if got.Verdict == nil || !reflect.DeepEqual(*got.Verdict, tt.want) {
					t.Fatalf("%s: Get verdict = %+v, want %+v", name, got.Verdict, tt.want)
				}
				if list := r.List(); !reflect.DeepEqual(*list[0].Verdict, tt.want) {
					t.Fatalf("%s: List verdict = %+v, want %+v", name, list[0].Verdict, tt.want)
				}
			}
		})
	}
}

// Settings kept out of Git change without the code changing, so a verdict is
// checked against the settings its run used as well.
func TestVerdictFollowsTheSettings(t *testing.T) {
	code := evidence.SourceState{Commit: "c1", Tree: "t1"}
	ready := evidence.Verdict{State: evidence.StateReady, Reasons: []evidence.Reason{}}
	stale := evidence.Verdict{State: evidence.StateStale, Reasons: []evidence.Reason{evidence.ReasonSettingsChanged}}
	tests := []struct {
		name string
		// used is what the run recorded, now what the worktree has.
		used, now string
		err       error
		sourceErr error
		want      evidence.Verdict
	}{
		{name: "the same settings", used: "s1", now: "s1", want: ready},
		{name: "other settings", used: "s1", now: "s2", want: stale},
		{name: "settings that cannot be read", used: "s1", err: errors.New("gone"), want: stale},
		{name: "a run from before settings were recorded", now: "s2", want: ready},
		{name: "a worktree that cannot be read keeps its verdict", used: "s1", now: "s2", sourceErr: errors.New("gone"), want: ready},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fg := &fakeGit{
				branches:   map[string]string{"/wt/a": "feature"},
				source:     map[string]evidence.SourceState{"/wt/a": code},
				sourceErr:  tt.sourceErr,
				baseCommit: "b1",
			}
			finished := run("r1", "aaaaaaaaaaaa", "/wt/a", evidence.StatusFinished, t0)
			finished.Source = &evidence.Source{Start: &code, End: &code}
			finished.Base = &evidence.BaseRef{Branch: "main", Commit: "b1"}
			finished.Settings = tt.used
			r := New(fg, fakeClock{})
			r.UseSettings(func(root, repo string) (string, error) {
				if root != "/wt/a" || repo == "" {
					t.Errorf("settings of %q in %q, want the worktree and its repository", root, repo)
				}
				return tt.now, tt.err
			})
			r.Load(context.Background(), []evidence.Run{finished})
			got, _ := r.Get("aaaaaaaaaaaa")
			if got.Verdict == nil || !reflect.DeepEqual(*got.Verdict, tt.want) {
				t.Fatalf("Get verdict = %+v, want %+v", got.Verdict, tt.want)
			}
			if list := r.List(); !reflect.DeepEqual(*list[0].Verdict, tt.want) {
				t.Fatalf("List verdict = %+v, want %+v", list[0].Verdict, tt.want)
			}
		})
	}
}

// Ahead and behind are counted when the checkout is read, so a commit made
// after the last run shows.
func TestDivergenceIsReadFresh(t *testing.T) {
	fg := &countingGit{fakeGit: &fakeGit{branches: map[string]string{"/wt/a": "feature"}}, ahead: 1}
	r := New(fg, fakeClock{})
	r.Note(context.Background(), run("r1", "aaaaaaaaaaaa", "/wt/a", evidence.StatusFinished, t0))
	fg.ahead = 3
	got, _ := r.Get("aaaaaaaaaaaa")
	if got.Ahead == nil || *got.Ahead != 3 {
		t.Fatalf("ahead = %v, want 3 as of now", got.Ahead)
	}
}

type countingGit struct {
	*fakeGit
	ahead int
}

func (g *countingGit) Divergence(context.Context, string, string) (int, int, error) {
	return g.ahead, 0, nil
}
