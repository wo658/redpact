// Package checkout holds what the runtime knows about checkouts and
// repositories now. Registry keeps the checkouts, learned from their runs
// without a registration step. Service reads repositories, checkouts and
// projects from Git and the data folder and shapes the work board each
// screen shows; Inbox sorts that work by what it needs from a person. Cache
// keeps answers for a short time so the lists every event and open tab ask
// for share one git call, and Bus fans runtime events out to subscribers,
// keeping recent ones so clients can resume with Last-Event-ID.
package checkout

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
)

// Git reads a checkout's repository, branch and where it stands against
// the repository's base branch.
type Git interface {
	Checkout(ctx context.Context, dir string) (repo, branch string, err error)
	Base(ctx context.Context, repo string) (string, error)
	Divergence(ctx context.Context, dir, base string) (ahead, behind int, err error)
	// Source returns the code a worktree holds now.
	Source(ctx context.Context, dir string) (evidence.SourceState, error)
	// Resolve returns the object a revision names, or "" when none.
	Resolve(ctx context.Context, dir, rev string) (string, error)
	// Worktrees lists a repository's worktrees.
	Worktrees(ctx context.Context, repo string) ([]git.Worktree, error)
	// Root returns the top folder of the worktree that holds dir.
	Root(ctx context.Context, dir string) (string, error)
}

// readTimeout bounds the git calls made when checkouts are read.
const readTimeout = 10 * time.Second

// Store caches the checkouts; the cache may be deleted and is rebuilt.
type Store interface {
	SaveCheckouts(list []evidence.Checkout) error
}

// Queue tells where checkouts wait in the run queue: the place of each
// checkout's first waiting run (1 is next), by checkout ID.
type Queue interface {
	QueuePositions() map[string]int
}

// Reports tells a checkout's work report in short, or nil when no summary
// was submitted, and the delivery that still stands for it. now reads the
// code the worktree holds, zero when it cannot be read; it is called only
// when the answer depends on it.
type Reports interface {
	Ref(checkoutID string, now func() evidence.SourceState) (*evidence.ReportRef, evidence.Delivery)
}

// Registry is safe for concurrent use.
type Registry struct {
	git   Git
	store Store
	clock evidence.Clock

	mu   sync.Mutex
	byID map[string]evidence.Checkout
	// tested is what each checkout's verdict was established on.
	tested  map[string]tested
	queue   Queue
	merges  Queue
	reports Reports
	// projectOf finds a repository's project; nil makes each its own.
	projectOf func(repo string) string
	// seen is when each discovered worktree was first listed.
	seen map[string]time.Time
	// added keeps the worktrees added by path; nil keeps none.
	added Added
	// reads keeps List's git answers for a moment; nil keeps none.
	reads *Cache
}

// tested is the code and the base branch commit of a checkout's last
// finished run.
type tested struct {
	source *evidence.SourceState
	base   *evidence.BaseRef
}

func testedBy(run evidence.Run) tested {
	t := tested{base: run.Base}
	if run.Source != nil {
		t.source = run.Source.End
	}
	return t
}

// New returns an empty registry.
func New(git Git, store Store, clock evidence.Clock) *Registry {
	return &Registry{git: git, store: store, clock: clock, byID: map[string]evidence.Checkout{}, tested: map[string]tested{}, seen: map[string]time.Time{}}
}

// Load rebuilds the registry from runs listed newest first, leaving out
// the merge manager's runs as Note does.
func (r *Registry) Load(ctx context.Context, runs []evidence.Run) {
	built := map[string]evidence.Checkout{}
	on := map[string]tested{}
	for _, run := range runs {
		if run.Purpose == evidence.PurposeMerge {
			continue
		}
		c, seen := built[run.CheckoutID]
		if !seen {
			c = r.describe(ctx, run)
			c.LastRunID = &run.ID
			c.UpdatedAt = r.updatedAt(run)
		}
		if c.Verdict == nil && countsAsFull(run) {
			v, id := run.Verdict, run.ID
			c.Verdict, c.LastFullRunID = &v, &id
			on[run.CheckoutID] = testedBy(run)
		}
		built[run.CheckoutID] = c
	}
	r.restoreAdded(ctx, built)
	r.mu.Lock()
	r.byID = built
	r.tested = on
	r.save()
	r.mu.Unlock()
}

// Note records a run's state for its checkout. The merge manager's runs
// are left out: they carry a checkout's ID but ran on merged code in
// another worktree, so they say nothing about the checkout.
func (r *Registry) Note(ctx context.Context, run evidence.Run) {
	if run.Purpose == evidence.PurposeMerge {
		return
	}
	fresh := r.describe(ctx, run)
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.byID[run.CheckoutID]
	if !ok || fresh.Repo != "" {
		c.ID, c.Path, c.Repo, c.Branch = fresh.ID, fresh.Path, fresh.Repo, fresh.Branch
		c.RepoID, c.ProjectID = fresh.RepoID, fresh.ProjectID
		c.Base, c.Ahead, c.Behind = fresh.Base, fresh.Ahead, fresh.Behind
	}
	id := run.ID
	c.LastRunID = &id
	if countsAsFull(run) {
		v := run.Verdict
		c.Verdict, c.LastFullRunID = &v, &id
		r.tested[run.CheckoutID] = testedBy(run)
	}
	c.UpdatedAt = r.updatedAt(run)
	r.byID[run.CheckoutID] = c
	r.save()
}

// countsAsFull reports whether a run may set its checkout's verdict: a
// finished full run, or a run from before scopes.
func countsAsFull(run evidence.Run) bool {
	return run.Status == evidence.StatusFinished && (run.Scope == config.ScopeFull || run.Scope == "")
}

// current brings a cached checkout up to now: the branch it is on, where it
// stands against the base branch, and whether its verdict still holds for
// the code in the worktree and the base branch as they are. What cannot be
// read, such as a worktree that is gone, stays as the last run left it. It
// must be called without r.mu held, since it runs git.
func (r *Registry) current(g Git, c evidence.Checkout, on tested, reports Reports) evidence.Checkout {
	ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
	defer cancel()
	// The verdict and the report both follow the code; read it once.
	var now *evidence.SourceState
	read := false
	source := func() *evidence.SourceState {
		if !read {
			read = true
			if s, err := g.Source(ctx, c.Path); err == nil {
				now = &s
			}
		}
		return now
	}
	if reports != nil {
		var d evidence.Delivery
		c.Report, d = reports.Ref(c.ID, func() evidence.SourceState {
			if s := source(); s != nil {
				return *s
			}
			return evidence.SourceState{}
		})
		c.Delivery = &d
	}
	if c.Repo == "" {
		// Keep the report discoverable without treating a missing path as a repository.
		if ref := c.Report; ref != nil && ref.ArchivedRepoID != "" {
			c.RepoID, c.ProjectID, c.Branch = ref.ArchivedRepoID, ref.ArchivedProjectID, ref.ArchivedBranch
		}
		return c
	}
	c.Branch = branchNow(ctx, g, c)
	if c.Base != nil {
		if ahead, behind, err := g.Divergence(ctx, c.Path, *c.Base); err == nil {
			c.Ahead, c.Behind = &ahead, &behind
		}
	}
	if c.Verdict == nil {
		return c
	}
	var moved evidence.Moved
	if on.source != nil {
		if now := source(); now != nil {
			moved.Source = !on.source.Same(*now)
		}
	}
	// The base branch's own checkout moves the base with every commit.
	if on.base != nil && on.base.Branch != c.Branch {
		if now, err := g.Resolve(ctx, c.Repo, on.base.Branch+"^{commit}"); err == nil && now != "" {
			moved.Base = now != on.base.Commit
		}
	}
	v := evidence.Current(*c.Verdict, moved)
	c.Verdict = &v
	return c
}

// branchNow returns the branch c's worktree is on, "" when HEAD is detached.
// People switch branches between a run and its commit, and a pull request
// pushes to the branch named here, so the last run's answer will not do. It
// asks for the repository's worktrees since List shares that read among them.
func branchNow(ctx context.Context, g Git, c evidence.Checkout) string {
	worktrees, err := g.Worktrees(ctx, c.Repo)
	if err != nil {
		return c.Branch
	}
	for _, w := range worktrees {
		if evidence.CheckoutID(w.Path) == c.ID {
			return w.Branch
		}
	}
	return c.Branch
}

// describe reads what git knows about a run's checkout. A worktree that is
// gone keeps its path with an empty repository.
func (r *Registry) describe(ctx context.Context, run evidence.Run) evidence.Checkout {
	return r.describeAt(ctx, run.CheckoutID, run.Worktree)
}

// describeAt reads the checkout id at path from git.
func (r *Registry) describeAt(ctx context.Context, id, path string) evidence.Checkout {
	c := evidence.Checkout{ID: id, Path: path}
	repo, branch, err := r.git.Checkout(ctx, path)
	if err == nil {
		c.Repo, c.Branch = repo, branch
		c.RepoID = evidence.RepoID(repo)
		// Until projects arrive, a repository is its own project.
		c.ProjectID = c.RepoID
		r.diverge(ctx, r.git, &c)
	}
	return c
}

// diverge fills base, ahead and behind as of now; they stay null when the
// repository has no base or the branch shares no history with it.
func (r *Registry) diverge(ctx context.Context, g Git, c *evidence.Checkout) {
	base, err := g.Base(ctx, c.Repo)
	if err != nil || base == "" {
		return
	}
	c.Base = &base
	ahead, behind, err := g.Divergence(ctx, c.Path, base)
	if err != nil {
		return
	}
	c.Ahead, c.Behind = &ahead, &behind
}

func (r *Registry) updatedAt(run evidence.Run) time.Time {
	switch {
	case !run.FinishedAt.IsZero():
		return run.FinishedAt
	case !run.StartedAt.IsZero():
		return run.StartedAt
	default:
		return r.clock.Now().UTC()
	}
}

// save writes the cache; it is only a cache, so failures are ignored.
func (r *Registry) save() {
	_ = r.store.SaveCheckouts(r.list())
}

// List returns the checkouts, most recently updated first: those with runs
// and the other worktrees of their repositories.
func (r *Registry) List() []evidence.Checkout {
	positions := r.positions()
	r.mu.Lock()
	out := r.list()
	r.mu.Unlock()
	g := r.listGit()
	out = append(out, r.discover(g, out)...)
	sortCheckouts(out)
	on := make([]tested, len(out))
	r.mu.Lock()
	for i := range out {
		on[i] = r.tested[out[i].ID]
	}
	reports, projectOf := r.reports, r.projectOf
	r.mu.Unlock()
	// Each checkout costs several Git reads; the web lists them on every
	// event, so they are read side by side.
	var wg sync.WaitGroup
	for i := range out {
		wg.Go(func() {
			out[i] = withProject(withDeliveryPosition(r.current(g, withPosition(out[i], positions), on[i], reports), positions), projectOf)
		})
	}
	wg.Wait()
	return out
}

// UseReports sets where checkouts' reports come from. It is wired in after
// both exist, since the reports read checkouts here.
func (r *Registry) UseReports(reports Reports) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reports = reports
}

func (r *Registry) list() []evidence.Checkout {
	out := make([]evidence.Checkout, 0, len(r.byID))
	for _, c := range r.byID {
		out = append(out, c)
	}
	sortCheckouts(out)
	return out
}

func sortCheckouts(out []evidence.Checkout) {
	slices.SortFunc(out, func(a, b evidence.Checkout) int {
		if c := b.UpdatedAt.Compare(a.UpdatedAt); c != 0 {
			return c
		}
		if a.ID < b.ID {
			return -1
		}
		return 1
	})
}

// UseQueue sets the queue that fills queuePosition. The queue is wired in
// after both exist, since it also notes its runs here.
func (r *Registry) UseQueue(q Queue) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.queue = q
}

// UseMergeQueue sets the merge queue that fills a queued delivery's
// position. It is wired in once the merge manager exists, which reads
// checkouts from here.
func (r *Registry) UseMergeQueue(q Queue) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.merges = q
}

// positions asks the queues where checkouts wait: for a run, and for a
// delivery. It must be called without r.mu held: the run queue calls Note
// while holding its own lock.
func (r *Registry) positions() places {
	r.mu.Lock()
	runs, merges := r.queue, r.merges
	r.mu.Unlock()
	var p places
	if runs != nil {
		p.runs = runs.QueuePositions()
	}
	if merges != nil {
		p.merges = merges.QueuePositions()
	}
	return p
}

// places are where checkouts wait, by checkout ID.
type places struct {
	runs, merges map[string]int
}

// withPosition fills a checkout's queuePosition; it is never cached, since
// it changes with every run that starts.
func withPosition(c evidence.Checkout, positions places) evidence.Checkout {
	if p, ok := positions.runs[c.ID]; ok {
		c.QueuePosition = &p
	}
	return c
}

// withDeliveryPosition fills a queued delivery's place in the merge queue.
// It follows current, which works the delivery out afresh.
func withDeliveryPosition(c evidence.Checkout, positions places) evidence.Checkout {
	if c.Delivery == nil || c.Delivery.State != evidence.DeliveryStateQueued {
		return c
	}
	if p, ok := positions.merges[c.ID]; ok {
		d := *c.Delivery
		d.Position = p
		c.Delivery = &d
	}
	return c
}

// Locate returns checkout metadata for repository reads that only need the
// path and repository. Get also computes current review and queue state.
func (r *Registry) Locate(id string) (evidence.Checkout, bool) {
	r.mu.Lock()
	c, ok := r.byID[id]
	if ok {
		r.mu.Unlock()
		return c, true
	}
	known := r.list()
	r.mu.Unlock()
	return r.findWorktree(id, known)
}

func (r *Registry) findWorktree(id string, known []evidence.Checkout) (evidence.Checkout, bool) {
	for _, c := range r.discover(r.git, known) {
		if c.ID == id {
			return c, true
		}
	}
	return evidence.Checkout{}, false
}

// Get returns one checkout: one with runs, or another worktree of a known
// repository.
func (r *Registry) Get(id string) (evidence.Checkout, bool) {
	positions := r.positions()
	r.mu.Lock()
	c, ok := r.byID[id]
	on := r.tested[id]
	known := r.list()
	reports, projectOf := r.reports, r.projectOf
	r.mu.Unlock()
	if !ok {
		c, ok = r.findWorktree(id, known)
	}
	if !ok {
		return c, false
	}
	return withProject(withDeliveryPosition(r.current(r.git, withPosition(c, positions), on, reports), positions), projectOf), true
}

// UseProjects sets how a repository's project is found: by its main
// worktree, "" for a repository in no project list.
func (r *Registry) UseProjects(projectOf func(repo string) string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.projectOf = projectOf
}

// withProject names the project whose list has the checkout's repository;
// a repository in no list stays a project of its own.
func withProject(c evidence.Checkout, projectOf func(string) string) evidence.Checkout {
	if projectOf == nil || c.Repo == "" {
		return c
	}
	if p := projectOf(c.Repo); p != "" {
		c.ProjectID = p
	}
	return c
}
