package runner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sync"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
)

// ErrClosed means the runtime is shutting down and takes no new runs.
var ErrClosed = errors.New("the runtime is shutting down")

// ErrNotFound means the run, log or checkout does not exist.
var ErrNotFound = errors.New("not found")

// RunQueue queues and executes recorded runs.
type RunQueue interface {
	Queue(ctx context.Context, req RecordRequest) (evidence.Run, error)
	Execute(ctx context.Context, run evidence.Run, env []string) (evidence.Run, error)
}

// QueueRecords reads stored runs and logs. Missing ones are fs.ErrNotExist
// errors.
type QueueRecords interface {
	LoadRun(id string) (evidence.Run, error)
	ReadLog(id, test string) ([]byte, error)
}

// Checkouts learns checkouts from runs.
type Checkouts interface {
	Note(ctx context.Context, run evidence.Run)
	// Locate finds a checkout's path without reading the code it holds.
	Locate(id string) (evidence.Checkout, bool)
}

// Deps are what the scheduler works with.
type Deps struct {
	Recorder  RunQueue
	Records   QueueRecords
	Checkouts Checkouts
	// Env is the environment for runs nobody's shell asked for, such as a
	// retest from the web; the runner filters it per test.
	Env []string
	// Limit is how many worktrees may run at once; below 1 means 1.
	Limit int
}

// DefaultLimit is half the CPUs, at least one.
func DefaultLimit(cpus int) int { return max(1, cpus/2) }

// Scheduler is safe for concurrent use.
type Scheduler struct {
	deps Deps
	// ctx bounds every run: canceling it stops the commands.
	ctx context.Context

	limit int

	mu      sync.Mutex
	closed  bool
	pending []job
	// busy marks worktrees with a run executing now.
	busy map[string]bool
	// live marks runs executing now, by ID.
	live    map[string]bool
	running int
	wg      sync.WaitGroup
}

type job struct {
	run evidence.Run
	env []string
}

// NewScheduler returns a scheduler whose runs live as long as ctx.
func NewScheduler(ctx context.Context, deps Deps) *Scheduler {
	return &Scheduler{deps: deps, ctx: ctx, limit: max(1, deps.Limit), busy: map[string]bool{}, live: map[string]bool{}}
}

// Submit queues a run of the tests in the worktree containing req.Dir.
// Requests that cannot run return the recorder's *Error.
func (s *Scheduler) Submit(ctx context.Context, req RecordRequest) (evidence.Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return evidence.Run{}, ErrClosed
	}
	run, err := s.deps.Recorder.Queue(ctx, req)
	if err != nil {
		return evidence.Run{}, err
	}
	s.deps.Checkouts.Note(s.ctx, run)
	s.wg.Add(1)
	s.pending = append(s.pending, job{run: run, env: req.Env})
	s.dispatch()
	return run, nil
}

// dispatch starts queued runs in the order they came, skipping worktrees
// that are busy, while fewer than limit run. s.mu must be held.
func (s *Scheduler) dispatch() {
	for i := 0; i < len(s.pending) && s.running < s.limit; {
		j := s.pending[i]
		if s.busy[j.run.Worktree] {
			i++
			continue
		}
		s.pending = append(s.pending[:i], s.pending[i+1:]...)
		s.busy[j.run.Worktree] = true
		s.live[j.run.ID] = true
		s.running++
		go s.execute(j)
	}
}

func (s *Scheduler) execute(j job) {
	defer s.wg.Done()
	done, err := s.deps.Recorder.Execute(s.ctx, j.run, j.env)
	if err != nil {
		done.Warnings = append(done.Warnings, fmt.Sprintf("cannot save the run: %v", err))
	}
	s.deps.Checkouts.Note(context.WithoutCancel(s.ctx), done)

	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.busy, j.run.Worktree)
	delete(s.live, j.run.ID)
	s.running--
	s.dispatch()
}

// QueuePositions returns, for each checkout with a run waiting, the place
// of its first waiting run in the queue (1 is next).
func (s *Scheduler) QueuePositions() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]int{}
	for i, j := range s.pending {
		if _, ok := out[j.run.CheckoutID]; !ok {
			out[j.run.CheckoutID] = i + 1
		}
	}
	return out
}

// Live reports whether run id is executing in this scheduler now. A run's
// containers on the engine belong to a run that is live, or to nobody.
func (s *Scheduler) Live(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.live[id]
}

// Retest runs a known checkout's default tests again, whole: a person who
// asks wants evidence.
func (s *Scheduler) Retest(ctx context.Context, checkoutID string) (evidence.Run, error) {
	// Only its path is used; the run reads the code it tests.
	c, ok := s.deps.Checkouts.Locate(checkoutID)
	if !ok {
		return evidence.Run{}, fmt.Errorf("checkout %s: %w", checkoutID, ErrNotFound)
	}
	return s.Submit(ctx, RecordRequest{Dir: c.Path, Scope: config.ScopeFull, Env: s.deps.Env})
}

// Run returns one run.
func (s *Scheduler) Run(id string) (evidence.Run, error) {
	run, err := s.deps.Records.LoadRun(id)
	return run, notFound(err, "no run %s", id)
}

// Log returns a test's log.
func (s *Scheduler) Log(id, test string) ([]byte, error) {
	data, err := s.deps.Records.ReadLog(id, test)
	return data, notFound(err, "run %s has no log for %s", id, test)
}

// notFound says what is missing in words for API clients; the file error
// would show where the runtime keeps its records.
func notFound(err error, format string, args ...any) error {
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: %s", ErrNotFound, fmt.Sprintf(format, args...))
	}
	return err
}

// Close stops taking runs and waits for the accepted ones to finish.
func (s *Scheduler) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.wg.Wait()
}
