package report

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/runner"
)

// MaxAttempts is how often a delivery is merged and tested before a target
// branch that keeps moving ends it.
const MaxAttempts = 3

// MergeCode names why a request was refused.
type MergeCode string

const (
	// MergeNotFound: no checkout has that ID.
	MergeNotFound MergeCode = "not_found"
	// MergeInvalid: the target is not a branch other than the checkout's own,
	// or the way of delivering is unknown.
	MergeInvalid MergeCode = "invalid_request"
	// PRUnavailable: the repository has no origin on GitHub, or gh cannot
	// be used.
	PRUnavailable MergeCode = "pr_unavailable"
	// RemoteChanged: the request does not name origin's URL as it is now.
	RemoteChanged MergeCode = "remote_changed"
	// NotReviewable: the work is not waiting for a person: a change request
	// is open, or it was merged or is in an open pull request.
	NotReviewable MergeCode = "not_reviewable"
	// VersionMismatch: a newer summary came in after the person read it.
	VersionMismatch MergeCode = "version_mismatch"
	// Delivering: a delivery of the checkout is queued or running.
	Delivering MergeCode = "already_delivering"
	// NoConflict: the delivery is not stopped on a conflict or on tests the
	// merge broke.
	NoConflict MergeCode = "no_conflict"
	// MergeClosed: the runtime is stopping and takes no new deliveries.
	MergeClosed MergeCode = "shutting_down"
	// Internal: Git or the store failed.
	Internal MergeCode = "internal"
)

// MergeError is a refused request. A refused agent start carries the launch
// code as it is (agent_running, not_supported, invalid_request).
type MergeError struct {
	Code MergeCode
	Err  error
}

func (e *MergeError) Error() string { return string(e.Code) + ": " + e.Err.Error() }

func (e *MergeError) Unwrap() error { return e.Err }

func refuse(code MergeCode, format string, args ...any) *MergeError {
	return &MergeError{Code: code, Err: fmt.Errorf(format, args...)}
}

// MergeGit is what the steps do to a repository. The merge worktree is named by
// the repository and its path, so every call can check it is still the
// repository's own.
type MergeGit interface {
	// LocalBranch returns the commit of a local branch, or "" when the
	// repository has no branch of that name.
	LocalBranch(ctx context.Context, repo, name string) (string, error)
	Resolve(ctx context.Context, dir, rev string) (string, error)
	// IsAncestor reports whether of already holds commit.
	IsAncestor(ctx context.Context, repo, commit, of string) (bool, error)
	// MergeWorktree creates or resets the merge worktree, detached at
	// commit; CleanMerge drops what a delivery left in it.
	MergeWorktree(ctx context.Context, repo, path, commit string) error
	CleanMerge(ctx context.Context, repo, path string) error
	// Merge merges head without committing and returns the conflicted
	// paths.
	Merge(ctx context.Context, repo, path, head string) ([]string, error)
	// Markers returns those of paths that still hold conflict markers.
	Markers(ctx context.Context, repo, path string, paths []string) ([]string, error)
	// Touched returns the paths that differ from what the merge left.
	Touched(ctx context.Context, repo, path string) ([]string, error)
	Stage(ctx context.Context, repo, path string, paths []string) error
	Unmerged(ctx context.Context, repo, path string) ([]string, error)
	// CommitMerge commits the staged merge with the user's identity.
	CommitMerge(ctx context.Context, repo, path, message string) (string, error)
	// CommitOnto commits the staged merge with first and second as its
	// parents, leaving every branch where it is.
	CommitOnto(ctx context.Context, repo, path, first, second, message string) (string, error)
	// UpdateRef moves a local branch only if it still points at old.
	UpdateRef(ctx context.Context, repo, branch, commit, old string) error
	// BranchWorktree returns the worktree that has the branch checked out,
	// or "".
	BranchWorktree(ctx context.Context, repo, branch string) (string, error)
	Dirty(ctx context.Context, dir string) (bool, error)
	FastForward(ctx context.Context, dir, commit string) error
	// CommonDir is the repository's Git folder, which an agent may read
	// only.
	CommonDir(ctx context.Context, dir string) (string, error)
	// Remote returns origin's URL, or "" when there is no origin.
	Remote(ctx context.Context, repo string) (string, error)
	// Fetch brings origin's branch up to date and returns its commit, or ""
	// when origin has no branch of that name.
	Fetch(ctx context.Context, repo, branch string) (string, error)
	// Push sets origin's branch to commit, never forced.
	Push(ctx context.Context, repo, commit, branch string) error
	// FirstSubject is the subject of the first commit head has that base
	// lacks, or "".
	FirstSubject(ctx context.Context, repo, base, head string) (string, error)
}

// GitHub is the gh CLI, signed in as the user. Every call
// runs in the repository, which names the GitHub repository by its origin.
type GitHub interface {
	// Ready returns why gh cannot be used, or nil.
	Ready(ctx context.Context) error
	// FindPR returns the open pull request whose head is branch, or "".
	FindPR(ctx context.Context, repo, branch string) (string, error)
	CreatePR(ctx context.Context, repo, base, head, title, body string) (string, error)
	Comment(ctx context.Context, repo, url, body string) error
	View(ctx context.Context, repo, url string) (PRStatus, error)
}

// States of a pull request, as gh names them.
const (
	PROpen   = "OPEN"
	PRMerged = "MERGED"
	PRClosed = "CLOSED"
)

// PRStatus is where a pull request stands on GitHub, as gh names it:
// OPEN, MERGED or CLOSED.
type PRStatus struct {
	State string
	// MergeCommit is the commit GitHub merged it with; empty until then.
	MergeCommit string
}

// MergeReports keeps the delivery in each checkout's report.
type MergeReports interface {
	// Change applies one transition on the code the worktree holds now,
	// saves it and announces report.updated.
	Change(ctx context.Context, checkoutID string, apply func(r Report, now evidence.SourceState, at time.Time) (Report, error)) (Report, error)
	// Record is Change without reading the worktree.
	Record(checkoutID string, apply func(r Report, at time.Time) (Report, error)) (Report, error)
	// Stored returns the stored report and the code the worktree holds now.
	Stored(ctx context.Context, checkoutID string) (Report, evidence.SourceState, error)
	// Delivering lists the checkouts whose stored delivery is in progress.
	Delivering() ([]string, error)
	// Saved returns the stored report without reading the worktree.
	Saved(checkoutID string) (Report, error)
}

// MergeCheckouts reads known checkouts as they stand now; Known answers
// from memory, as their last runs left them.
type MergeCheckouts interface {
	Get(id string) (evidence.Checkout, bool)
	List() []evidence.Checkout
	Known() []evidence.Checkout
}

// MergeAgents starts the merge agent; agent.Launcher satisfies it.
type MergeAgents interface {
	// Check reports whether Start would refuse the request now.
	Check(req agent.Request) error
	Start(ctx context.Context, req agent.Request) (evidence.AgentRecord, <-chan evidence.AgentRecord, error)
}

// Recorder records the run on merged code like any run;
// runner.Recorder satisfies it.
type Recorder interface {
	Queue(ctx context.Context, req runner.RecordRequest) (evidence.Run, error)
	// ExecuteOn compares failures with base, the target branch.
	ExecuteOn(ctx context.Context, run evidence.Run, env []string, base *runner.Ref) (evidence.Run, error)
}

// MergeDeps are what the merge manager works with. Every field is required but
// OnMerged, Events, GitHub, DeliveryHow and ReviewConflicts.
type MergeDeps struct {
	Git MergeGit
	// OnMerged releases a landed checkout's workspace session.
	OnMerged func(context.Context, string)
	// GitHub opens pull requests; nil leaves them unavailable.
	GitHub GitHub
	// DeliveryHow is the way of delivering a worktree's settings offer
	// first; nil means merge.
	DeliveryHow func(ctx context.Context, dir string) string
	// ReviewConflicts says whether a worktree's settings want a person to
	// read what a merge agent wrote before it lands; nil means no.
	ReviewConflicts func(ctx context.Context, dir string) bool
	// Plugin is the folder of the merge agent's skills. No merge agent
	// starts without it.
	Plugin    string
	Reports   MergeReports
	Checkouts MergeCheckouts
	Agents    MergeAgents
	// Recorder tests the merged code when the target moved, and Env is the
	// environment of that run, filtered per test by
	// the runner.
	Recorder Recorder
	Env      []string
	// Events hears of every change of a delivery; nil means nobody listens.
	Events evidence.Publisher
	Clock  evidence.Clock
	// Dir holds one merge worktree per repository, named by its repo ID.
	Dir string
	// Harness is the CLI a merge agent runs on, and HarnessOf (when set) reads
	// the live machine setting on each start. Home is the user's home folder
	// whose credential folders it may not read.
	Harness   evidence.Harness
	HarnessOf func() evidence.Harness
	Home      string
	// DataDir is Redpact's data folder, which holds local values the agent
	// may not read.
	DataDir string
}

// Merger is safe for concurrent use.
type Merger struct {
	deps MergeDeps
	// ctx bounds every delivery: canceling it stops the steps.
	ctx context.Context

	mu     sync.Mutex
	closed bool
	// queues holds the deliveries waiting per repository; working marks the
	// repositories whose queue is being worked on.
	queues  map[string][]job
	working map[string]bool
	wg      sync.WaitGroup
}

// job is one accepted delivery.
type job struct {
	checkout evidence.Checkout
	// how is merge or pr.
	how         evidence.How
	into        string
	autoResolve bool
	recovered   bool
	// review puts what a merge agent wrote on the checkout's branch for a
	// person to read instead of landing it.
	review bool
}

// target names what the branch is merged with: a local branch, or origin's
// for a pull request.
func (j job) target() string {
	if j.how == evidence.HowPR {
		return "origin/" + j.into
	}
	return j.into
}

// Ask is a person's request to deliver a checkout's work: their decision
// on the report's version they read.
type Ask struct {
	// Version is the report's version the person read; it must still be
	// the current one. It is 0 for work without a report.
	Version int
	// Head is the commit the person saw. Work without a report must name
	// it, since no version says which work they read.
	Head string
	// How is merge or pr.
	How evidence.How
	// Into is the local branch to merge into, or the branch on origin a
	// pull request targets.
	Into string
	// Remote is origin's URL as the person was shown it; pr only.
	Remote string
	// AutoResolve sends a conflict to the merge agent instead of back to
	// the checkout's own agent; merge only.
	AutoResolve bool
}

// NewMerger returns a merge manager whose deliveries live as long as ctx.
func NewMerger(ctx context.Context, deps MergeDeps) *Merger {
	return &Merger{deps: deps, ctx: ctx, queues: map[string][]job{}, working: map[string]bool{}}
}

// Request asks to land a checkout's branch on the local branch ask.Into,
// or to push it and open a pull request on origin's: a person's decision
// on ask.Version of its report, which must still be the current one. An
// accepted request is queued and answers the checkout's delivery; a
// refused one is a *MergeError.
func (s *Merger) Request(ctx context.Context, checkoutID string, ask Ask) (evidence.Delivery, error) {
	switch ask.How {
	case evidence.HowMerge, evidence.HowPR:
	default:
		return evidence.Delivery{}, refuse(MergeInvalid, "how must be \"merge\" or \"pr\", not %q", ask.How)
	}
	c, err := s.checkout(checkoutID)
	if err != nil {
		return evidence.Delivery{}, err
	}
	into := ask.Into
	switch {
	case c.Branch == "":
		return evidence.Delivery{}, refuse(MergeInvalid, "the worktree is on no branch, so there is nothing to deliver")
	case into == "":
		return evidence.Delivery{}, refuse(MergeInvalid, "into is required: the branch to deliver into")
	case into == c.Branch:
		return evidence.Delivery{}, refuse(MergeInvalid, "into is the checkout's own branch %q", into)
	}
	if ask.How == evidence.HowPR {
		return s.requestPR(ctx, c, ask)
	}
	autoResolve := ask.AutoResolve
	tip, err := s.deps.Git.LocalBranch(ctx, c.Repo, into)
	if err != nil {
		return evidence.Delivery{}, &MergeError{Code: Internal, Err: err}
	}
	if tip == "" {
		return evidence.Delivery{}, refuse(MergeInvalid, "%q is not a local branch of the repository", into)
	}
	version := ask.Version
	return s.accept(ctx, job{checkout: c, how: evidence.HowMerge, into: into, autoResolve: autoResolve}, func(r Report, now evidence.SourceState, at time.Time) (Report, error) {
		want := evidence.Delivery{State: evidence.DeliveryStateQueued, How: evidence.HowMerge, Into: into}
		return RequestDelivery(r, version, ask.Head, now, want, at)
	})
}

// Fix sends a delivery that stopped on a conflict, or on tests the merge
// broke, to the merge agent: it is queued again and, when that happens
// again, the agent fixes it.
func (s *Merger) Fix(ctx context.Context, checkoutID string) (evidence.Delivery, error) {
	c, err := s.checkout(checkoutID)
	if err != nil {
		return evidence.Delivery{}, err
	}
	stored, now, err := s.deps.Reports.Stored(ctx, c.ID)
	if err != nil {
		return evidence.Delivery{}, &MergeError{Code: Internal, Err: err}
	}
	d := Standing(stored, now)
	// A pull request's branch is merged by its own agent, never here.
	if (d.State != evidence.DeliveryStateConflict && d.Reason != evidence.DeliveryReasonTestsFailed) || d.How == evidence.HowPR {
		return evidence.Delivery{}, &MergeError{Code: NoConflict, Err: ErrNoConflict}
	}
	// The agent starts later, in the queue; what would refuse it then is
	// answered now, while the person still waits.
	j := job{checkout: c, how: evidence.HowMerge, into: d.Into, autoResolve: true}
	req, err := s.agentRequest(ctx, j, d.Conflicts)
	if err != nil {
		return evidence.Delivery{}, &MergeError{Code: Internal, Err: err}
	}
	if err := s.deps.Agents.Check(req); err != nil {
		return evidence.Delivery{}, launchError(err)
	}
	return s.accept(ctx, j, RequestFix)
}

// launchError keeps a refused agent start's code as it is.
func launchError(err error) error {
	var refused *agent.Error
	if errors.As(err, &refused) {
		return &MergeError{Code: MergeCode(refused.Code), Err: refused.Err}
	}
	return &MergeError{Code: Internal, Err: err}
}

func (s *Merger) checkout(id string) (evidence.Checkout, error) {
	c, ok := s.deps.Checkouts.Get(id)
	if !ok || c.Repo == "" {
		return evidence.Checkout{}, refuse(MergeNotFound, "unknown checkout")
	}
	return c, nil
}

// accept stores a delivery as queued through transition, which refuses
// what the report's state does not allow, and puts it in its repository's
// queue.
func (s *Merger) accept(ctx context.Context, j job, transition func(Report, evidence.SourceState, time.Time) (Report, error)) (evidence.Delivery, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return evidence.Delivery{}, refuse(MergeClosed, "the runtime is shutting down")
	}
	// Counted before it is stored, so Close waits for it.
	s.wg.Add(1)
	s.mu.Unlock()

	// Once accepted, the delivery is stored whether or not the client
	// waits.
	d, err := s.store(context.WithoutCancel(ctx), j.checkout.ID, func(r Report, now evidence.SourceState, at time.Time) (Report, error) {
		next, err := transition(r, now, at)
		if err == nil {
			next.Delivery.AutoResolve = j.autoResolve
		}
		return next, err
	})
	if err != nil {
		s.wg.Done()
		switch {
		case errors.Is(err, ErrNotReviewable):
			return evidence.Delivery{}, &MergeError{Code: NotReviewable, Err: err}
		case errors.Is(err, ErrVersionMismatch):
			return evidence.Delivery{}, &MergeError{Code: VersionMismatch, Err: err}
		case errors.Is(err, ErrDelivering):
			return evidence.Delivery{}, &MergeError{Code: Delivering, Err: err}
		case errors.Is(err, ErrNoConflict):
			return evidence.Delivery{}, &MergeError{Code: NoConflict, Err: err}
		}
		return evidence.Delivery{}, &MergeError{Code: Internal, Err: err}
	}

	s.enqueue(j)
	return d, nil
}

func (s *Merger) enqueue(j job) {
	s.mu.Lock()
	defer s.mu.Unlock()
	repo := j.checkout.Repo
	s.queues[repo] = append(s.queues[repo], j)
	if !s.working[repo] {
		s.working[repo] = true
		go s.work(repo)
	}
}

// work delivers a repository's queue in order, one at a time, so every
// merge is tested on the branch the one before it left behind.
func (s *Merger) work(repo string) {
	for {
		s.mu.Lock()
		queue := s.queues[repo]
		if len(queue) == 0 {
			delete(s.working, repo)
			s.mu.Unlock()
			return
		}
		j := queue[0]
		s.queues[repo] = queue[1:]
		s.mu.Unlock()
		s.deliver(j)
		s.wg.Done()
	}
}

// QueuePositions returns, for each checkout with a delivery waiting, its
// place in its repository's queue (1 is next).
// The delivery under way has left the queue, so it has no place.
func (s *Merger) QueuePositions() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]int{}
	for _, queue := range s.queues {
		for i, j := range queue {
			out[j.checkout.ID] = i + 1
		}
	}
	return out
}

// store applies one transition that depends on the code the checkout's
// worktree holds now, which is read for it, announces it and returns the
// delivery it leaves. A step that is the same whatever the worktree holds
// goes through note.
func (s *Merger) store(ctx context.Context, checkoutID string, transition func(Report, evidence.SourceState, time.Time) (Report, error)) (evidence.Delivery, error) {
	r, err := s.deps.Reports.Change(ctx, checkoutID, transition)
	return s.stored(ctx, checkoutID, r, err)
}

// note stores where a delivery stands without reading the worktree: a
// delivery is stored at every step, and hashing the worktree for each would
// cost more than the step.
func (s *Merger) note(ctx context.Context, checkoutID string, transition func(Report, time.Time) (Report, error)) (evidence.Delivery, error) {
	r, err := s.deps.Reports.Record(checkoutID, transition)
	return s.stored(ctx, checkoutID, r, err)
}

// stored announces a saved transition and returns the delivery it left.
// The reports announced report.updated for the report; merge.state is what
// the delivery's own watchers subscribe to.
func (s *Merger) stored(ctx context.Context, checkoutID string, r Report, err error) (evidence.Delivery, error) {
	if err != nil {
		return evidence.Delivery{}, err
	}
	var d evidence.Delivery
	if r.Delivery != nil {
		d = r.Delivery.Whole()
	}
	if s.deps.Events != nil {
		s.deps.Events.Publish(evidence.Event{Type: evidence.MergeState, At: s.deps.Clock.Now().UTC(), CheckoutID: checkoutID})
	}
	if d.State == evidence.DeliveryStateMerged && s.deps.OnMerged != nil {
		s.deps.OnMerged(ctx, checkoutID)
	}
	return d, nil
}

// path is where a repository's merge worktree is kept.
func (s *Merger) path(repo string) string {
	return filepath.Join(s.deps.Dir, evidence.RepoID(repo))
}

// Recover rebuilds local merge queues before the runtime accepts requests.
func (s *Merger) Recover(ctx context.Context) {
	ids, err := s.deps.Reports.Delivering()
	if err != nil {
		return
	}
	type pending struct {
		job    job
		queued bool
		at     time.Time
	}
	var jobs []pending
	cleaned := map[string]bool{}
	for _, id := range ids {
		// What was asked is in the stored report; the job needs the
		// checkout's repository, path and branch.
		r, err := s.deps.Reports.Saved(id)
		c, ok := s.deps.Checkouts.Get(id)
		if err != nil || !ok || r.Delivery == nil {
			continue
		}
		d := r.Delivery
		if d.How == evidence.HowPR {
			// Replaying a push or PR creation needs remote reconciliation.
			if !cleaned[c.Repo] {
				_ = s.deps.Git.CleanMerge(ctx, c.Repo, s.path(c.Repo))
				cleaned[c.Repo] = true
			}
			_, _ = s.note(ctx, id, func(r Report, at time.Time) (Report, error) {
				next, _ := Interrupted(r, at)
				return next, nil
			})
			continue
		}
		j := job{checkout: c, how: evidence.HowMerge, into: d.Into, autoResolve: d.AutoResolve || d.State == evidence.DeliveryStateResolving, recovered: true}
		jobs = append(jobs, pending{job: j, queued: d.State == evidence.DeliveryStateQueued, at: d.At})
	}
	slices.SortFunc(jobs, func(a, b pending) int {
		if a.queued != b.queued {
			if a.queued {
				return 1
			}
			return -1
		}
		if order := a.at.Compare(b.at); order != 0 {
			return order
		}
		return strings.Compare(a.job.checkout.ID, b.job.checkout.ID)
	})
	for _, p := range jobs {
		s.wg.Add(1)
		s.enqueue(p.job)
	}
}

// Settle closes the reports of work that is already on its base branch,
// merged outside Redpact, as merged without a new commit: nothing is left
// for them to deliver. Reports in a delivery, already merged, or without a
// summary are left alone.
func (s *Merger) Settle(ctx context.Context) {
	for _, c := range s.deps.Checkouts.List() {
		if c.Base == nil || c.Repo == "" || c.Branch == "" {
			continue
		}
		// Most worktrees have no summary to close; theirs is not read.
		if saved, err := s.deps.Reports.Saved(c.ID); err != nil || saved.Summary == nil || (saved.Delivery != nil && saved.Delivery.InProgress()) {
			continue
		}
		stored, now, err := s.deps.Reports.Stored(ctx, c.ID)
		if err != nil || stored.Summary == nil || now.Commit == "" {
			continue
		}
		switch StateOf(stored, now) {
		case evidence.ReportStateMerging, evidence.ReportStateMerged, evidence.ReportStatePROpen:
			// An open pull request is Follow's to close.
			continue
		}
		tip, err := s.deps.Git.LocalBranch(ctx, c.Repo, *c.Base)
		if err != nil || tip == "" {
			continue
		}
		if on, err := s.deps.Git.IsAncestor(ctx, c.Repo, now.Commit, tip); err != nil || !on {
			continue
		}
		into := *c.Base
		// Best effort: a report that cannot be changed is settled next time.
		_, _ = s.store(ctx, c.ID, func(r Report, now evidence.SourceState, at time.Time) (Report, error) {
			done := evidence.Delivery{State: evidence.DeliveryStateMerged, How: evidence.HowMerge, Into: into, Head: now.Commit, Conflicts: []string{}, Version: r.Version}
			return Landed(r, done, at), nil
		})
	}
}

// Close stops taking deliveries and waits for the accepted ones.
func (s *Merger) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.wg.Wait()
}
