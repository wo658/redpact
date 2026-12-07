// Package merge is the merge manager: it lands the work a person asked it
// to deliver on a local branch, testing the merged code when the branch it
// lands on moved, or pushes it and opens a pull request,
// one delivery per repository at a time, working in a
// worktree of its own.
package merge

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wo658/redpact/internal/app/baseline"
	"github.com/wo658/redpact/internal/app/launch"
	"github.com/wo658/redpact/internal/app/record"
	"github.com/wo658/redpact/internal/domain/agent"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/ident"
	"github.com/wo658/redpact/internal/domain/report"
)

// MaxAttempts is how often a delivery is merged and tested before a target
// branch that keeps moving ends it.
const MaxAttempts = 3

// Code names why a request was refused.
type Code string

const (
	// NotFound: no checkout has that ID.
	NotFound Code = "not_found"
	// Invalid: the target is not a branch other than the checkout's own,
	// or the way of delivering is unknown.
	Invalid Code = "invalid_request"
	// PRUnavailable: the repository has no origin on GitHub, or gh cannot
	// be used.
	PRUnavailable Code = "pr_unavailable"
	// RemoteChanged: the request does not name origin's URL as it is now.
	RemoteChanged Code = "remote_changed"
	// NotReviewable: the report is not waiting for review: it has no
	// summary, a change request is open, or the work was merged or is in
	// an open pull request.
	NotReviewable Code = "not_reviewable"
	// VersionMismatch: a newer summary came in after the person read it.
	VersionMismatch Code = "version_mismatch"
	// Delivering: a delivery of the checkout is queued or running.
	Delivering Code = "already_delivering"
	// NoConflict: the delivery is not stopped on a conflict or on tests the
	// merge broke.
	NoConflict Code = "no_conflict"
	// Closed: the runtime is stopping and takes no new deliveries.
	Closed Code = "shutting_down"
	// Internal: Git or the store failed.
	Internal Code = "internal"
)

// Error is a refused request. A refused agent start carries the launch
// code as it is (agent_running, not_supported, invalid_request).
type Error struct {
	Code Code
	Err  error
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Err.Error() }

func (e *Error) Unwrap() error { return e.Err }

func refuse(code Code, format string, args ...any) *Error {
	return &Error{Code: code, Err: fmt.Errorf(format, args...)}
}

// Git is what the steps do to a repository. The merge worktree is named by
// the repository and its path, so every call can check it is still the
// repository's own.
type Git interface {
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

// PRStatus is where a pull request stands on GitHub.
type PRStatus struct {
	State string
	// MergeCommit is the commit GitHub merged it with; empty until then.
	MergeCommit string
}

// Reports keeps the delivery in each checkout's report.
type Reports interface {
	// Change applies one transition, saves it and announces report.updated.
	Change(ctx context.Context, checkoutID string, apply func(r report.Report, now evidence.SourceState, at time.Time) (report.Report, error)) (report.View, error)
	// Stored returns the stored report and the code the worktree holds now.
	Stored(ctx context.Context, checkoutID string) (report.Report, evidence.SourceState, error)
	// Delivering lists the checkouts whose stored delivery is in progress.
	Delivering() ([]string, error)
	// Saved returns the stored report without reading the worktree.
	Saved(checkoutID string) (report.Report, error)
}

// Checkouts reads known checkouts as they stand now.
type Checkouts interface {
	Get(id string) (evidence.Checkout, bool)
	List() []evidence.Checkout
}

// Agents starts the merge agent; internal/app/launch satisfies it.
type Agents interface {
	// Check reports whether Start would refuse the request now.
	Check(req launch.Request) error
	Start(ctx context.Context, req launch.Request) (agent.Record, <-chan agent.Record, error)
}

// Recorder records the run on merged code like any run;
// internal/app/record satisfies it.
type Recorder interface {
	Queue(ctx context.Context, req record.Request) (evidence.Run, error)
	// ExecuteOn compares failures with base, the target branch.
	ExecuteOn(ctx context.Context, run evidence.Run, env []string, base *baseline.Ref) (evidence.Run, error)
}

// Publisher receives merge.state events.
type Publisher interface {
	Publish(e evidence.Event)
}

// Clock tells the time.
type Clock interface {
	Now() time.Time
}

// Deps are what the merge manager works with. Every field is required but
// Events, GitHub and DeliveryHow.
type Deps struct {
	Git Git
	// OnMerged releases a landed checkout's workspace session.
	OnMerged func(context.Context, string)
	// GitHub opens pull requests; nil leaves them unavailable.
	GitHub GitHub
	// DeliveryHow is the way of delivering a worktree's settings offer
	// first; nil means merge.
	DeliveryHow func(ctx context.Context, dir string) string
	Reports     Reports
	Checkouts   Checkouts
	Agents      Agents
	// Recorder tests the merged code when the target moved, and Env is the
	// environment of that run, filtered per test by
	// the runner.
	Recorder Recorder
	Env      []string
	// Events hears of every change of a delivery; nil means nobody listens.
	Events Publisher
	Clock  Clock
	// Dir holds one merge worktree per repository, named by its repo ID.
	Dir string
	// Harness is the CLI a merge agent runs on, and Home the user's home
	// folder whose credential folders it may not read.
	Harness agent.Harness
	Home    string
	// DataDir is Redpact's data folder, which holds local values the agent
	// may not read.
	DataDir string
}

// Service is safe for concurrent use.
type Service struct {
	deps Deps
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
	how         string
	into        string
	autoResolve bool
	recovered   bool
}

// Ask is a person's request to deliver a checkout's work: their decision
// on the report's version they read.
type Ask struct {
	// Version is the report's version the person read; it must still be
	// the current one.
	Version int
	// How is merge or pr.
	How string
	// Into is the local branch to merge into, or the branch on origin a
	// pull request targets.
	Into string
	// Remote is origin's URL as the person was shown it; pr only.
	Remote string
	// AutoResolve sends a conflict to the merge agent instead of back to
	// the checkout's own agent; merge only.
	AutoResolve bool
}

// New returns a merge manager whose deliveries live as long as ctx.
func New(ctx context.Context, deps Deps) *Service {
	return &Service{deps: deps, ctx: ctx, queues: map[string][]job{}, working: map[string]bool{}}
}

// Request asks to land a checkout's branch on the local branch ask.Into,
// or to push it and open a pull request on origin's: a person's decision
// on ask.Version of its report, which must still be the current one. An
// accepted request is queued and answers the checkout's delivery; a
// refused one is an *Error.
func (s *Service) Request(ctx context.Context, checkoutID string, ask Ask) (evidence.Delivery, error) {
	switch ask.How {
	case evidence.HowMerge, evidence.HowPR:
	default:
		return evidence.Delivery{}, refuse(Invalid, "how must be \"merge\" or \"pr\", not %q", ask.How)
	}
	c, err := s.checkout(checkoutID)
	if err != nil {
		return evidence.Delivery{}, err
	}
	into := ask.Into
	switch {
	case c.Branch == "":
		return evidence.Delivery{}, refuse(Invalid, "the worktree is on no branch, so there is nothing to deliver")
	case into == "":
		return evidence.Delivery{}, refuse(Invalid, "into is required: the branch to deliver into")
	case into == c.Branch:
		return evidence.Delivery{}, refuse(Invalid, "into is the checkout's own branch %q", into)
	}
	if ask.How == evidence.HowPR {
		return s.requestPR(ctx, c, ask)
	}
	autoResolve := ask.AutoResolve
	tip, err := s.deps.Git.LocalBranch(ctx, c.Repo, into)
	if err != nil {
		return evidence.Delivery{}, &Error{Code: Internal, Err: err}
	}
	if tip == "" {
		return evidence.Delivery{}, refuse(Invalid, "%q is not a local branch of the repository", into)
	}
	version := ask.Version
	return s.accept(ctx, job{checkout: c, how: evidence.HowMerge, into: into, autoResolve: autoResolve}, func(r report.Report, now evidence.SourceState, at time.Time) (report.Report, error) {
		want := evidence.Delivery{State: evidence.DeliveryQueued, How: evidence.HowMerge, Into: into}
		return report.RequestDelivery(r, version, now, want, at)
	})
}

// Fix sends a delivery that stopped on a conflict, or on tests the merge
// broke, to the merge agent: it is queued again and, when that happens
// again, the agent fixes it.
func (s *Service) Fix(ctx context.Context, checkoutID string) (evidence.Delivery, error) {
	c, err := s.checkout(checkoutID)
	if err != nil {
		return evidence.Delivery{}, err
	}
	stored, now, err := s.deps.Reports.Stored(ctx, c.ID)
	if err != nil {
		return evidence.Delivery{}, &Error{Code: Internal, Err: err}
	}
	d := report.Standing(stored, now)
	// A pull request's branch is merged by its own agent, never here.
	if (d.State != evidence.DeliveryConflict && d.Reason != evidence.ReasonTestsFailed) || d.How == evidence.HowPR {
		return evidence.Delivery{}, &Error{Code: NoConflict, Err: report.ErrNoConflict}
	}
	// The agent starts later, in the queue; what would refuse it then is
	// answered now, while the person still waits.
	j := job{checkout: c, how: evidence.HowMerge, into: d.Into, autoResolve: true}
	req, err := s.agentRequest(ctx, j, d.Conflicts)
	if err != nil {
		return evidence.Delivery{}, &Error{Code: Internal, Err: err}
	}
	if err := s.deps.Agents.Check(req); err != nil {
		return evidence.Delivery{}, launchError(err)
	}
	return s.accept(ctx, j, report.RequestFix)
}

// launchError keeps a refused agent start's code as it is.
func launchError(err error) error {
	var refused *launch.Error
	if errors.As(err, &refused) {
		return &Error{Code: Code(refused.Code), Err: refused.Err}
	}
	return &Error{Code: Internal, Err: err}
}

func (s *Service) checkout(id string) (evidence.Checkout, error) {
	c, ok := s.deps.Checkouts.Get(id)
	if !ok || c.Repo == "" {
		return evidence.Checkout{}, refuse(NotFound, "unknown checkout")
	}
	return c, nil
}

// accept stores a delivery as queued through transition, which refuses
// what the report's state does not allow, and puts it in its repository's
// queue.
func (s *Service) accept(ctx context.Context, j job, transition func(report.Report, evidence.SourceState, time.Time) (report.Report, error)) (evidence.Delivery, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return evidence.Delivery{}, refuse(Closed, "the runtime is shutting down")
	}
	// Counted before it is stored, so Close waits for it.
	s.wg.Add(1)
	s.mu.Unlock()

	// Once accepted, the delivery is stored whether or not the client
	// waits.
	d, err := s.store(context.WithoutCancel(ctx), j.checkout.ID, func(r report.Report, now evidence.SourceState, at time.Time) (report.Report, error) {
		next, err := transition(r, now, at)
		if err == nil {
			next.Delivery.AutoResolve = j.autoResolve
		}
		return next, err
	})
	if err != nil {
		s.wg.Done()
		switch {
		case errors.Is(err, report.ErrNotReviewable):
			return evidence.Delivery{}, &Error{Code: NotReviewable, Err: err}
		case errors.Is(err, report.ErrVersionMismatch):
			return evidence.Delivery{}, &Error{Code: VersionMismatch, Err: err}
		case errors.Is(err, report.ErrDelivering):
			return evidence.Delivery{}, &Error{Code: Delivering, Err: err}
		case errors.Is(err, report.ErrNoConflict):
			return evidence.Delivery{}, &Error{Code: NoConflict, Err: err}
		}
		return evidence.Delivery{}, &Error{Code: Internal, Err: err}
	}

	s.enqueue(j)
	return d, nil
}

func (s *Service) enqueue(j job) {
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
func (s *Service) work(repo string) {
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
func (s *Service) QueuePositions() map[string]int {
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

// store applies one transition to a checkout's report and announces the
// delivery it leaves.
func (s *Service) store(ctx context.Context, checkoutID string, transition func(report.Report, evidence.SourceState, time.Time) (report.Report, error)) (evidence.Delivery, error) {
	var stored evidence.Delivery
	view, err := s.deps.Reports.Change(ctx, checkoutID, func(r report.Report, now evidence.SourceState, at time.Time) (report.Report, error) {
		next, err := transition(r, now, at)
		if err == nil && next.Delivery != nil {
			stored = next.Delivery.Whole()
		}
		return next, err
	})
	if err != nil {
		return evidence.Delivery{}, err
	}
	if s.deps.Events != nil {
		// The event carries the delivery as it was stored, also when it
		// no longer stands for the code, with the state that follows.
		s.deps.Events.Publish(evidence.Event{Type: evidence.MergeState, At: s.deps.Clock.Now().UTC(), CheckoutID: checkoutID, State: string(view.State), Delivery: &stored})
	}
	if stored.State == evidence.DeliveryMerged && s.deps.OnMerged != nil {
		s.deps.OnMerged(ctx, checkoutID)
	}
	return stored, nil
}

// path is where a repository's merge worktree is kept.
func (s *Service) path(repo string) string {
	return filepath.Join(s.deps.Dir, ident.Repo(repo))
}

// Recover rebuilds local merge queues before the runtime accepts requests.
func (s *Service) Recover(ctx context.Context) {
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
		r, _, err := s.deps.Reports.Stored(ctx, id)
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
			_, _ = s.store(ctx, id, func(r report.Report, _ evidence.SourceState, at time.Time) (report.Report, error) {
				next, _ := report.Interrupted(r, at)
				return next, nil
			})
			continue
		}
		j := job{checkout: c, how: evidence.HowMerge, into: d.Into, autoResolve: d.AutoResolve || d.State == evidence.DeliveryResolving, recovered: true}
		jobs = append(jobs, pending{job: j, queued: d.State == evidence.DeliveryQueued, at: d.At})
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
func (s *Service) Settle(ctx context.Context) {
	for _, c := range s.deps.Checkouts.List() {
		if c.Base == nil || c.Repo == "" || c.Branch == "" {
			continue
		}
		stored, now, err := s.deps.Reports.Stored(ctx, c.ID)
		if err != nil || stored.Summary == nil || now.Commit == "" {
			continue
		}
		switch report.StateOf(stored, now) {
		case report.StateMerging, report.StateMerged, report.StatePROpen:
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
		_, _ = s.store(ctx, c.ID, func(r report.Report, now evidence.SourceState, at time.Time) (report.Report, error) {
			done := evidence.Delivery{State: evidence.DeliveryMerged, How: evidence.HowMerge, Into: into, Head: now.Commit, Conflicts: []string{}, Version: r.Version}
			return report.Landed(r, done, at), nil
		})
	}
}

// Close stops taking deliveries and waits for the accepted ones.
func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.wg.Wait()
}
