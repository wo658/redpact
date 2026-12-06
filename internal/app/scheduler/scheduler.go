// Package scheduler accepts run requests in the runtime and executes them in
// the background, so a run outlives the client that asked for it. A worktree
// runs one run at a time, since its runs share build folders; different
// worktrees run at once up to a limit.
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sync"

	"github.com/wo658/redpact/internal/app/record"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/scope"
)

// ErrClosed means the runtime is shutting down and takes no new runs.
var ErrClosed = errors.New("the runtime is shutting down")

// ErrNotFound means the run, log or checkout does not exist.
var ErrNotFound = errors.New("not found")

// Recorder queues and executes recorded runs.
type Recorder interface {
	Queue(ctx context.Context, req record.Request) (evidence.Run, error)
	Execute(ctx context.Context, run evidence.Run, env []string) (evidence.Run, error)
}

// Records reads stored runs and logs. Missing ones are fs.ErrNotExist
// errors.
type Records interface {
	// Latest lists runs newest first, optionally for one checkout and at
	// most limit (0 means all), without reading every record.
	Latest(checkout string, limit int) []evidence.Run
	LoadRun(id string) (evidence.Run, error)
	ReadLog(id, test string) ([]byte, error)
}

// Checkouts learns checkouts from runs.
type Checkouts interface {
	Note(ctx context.Context, run evidence.Run)
	Get(id string) (evidence.Checkout, bool)
}

// Deps are what the scheduler works with.
type Deps struct {
	Recorder  Recorder
	Records   Records
	Checkouts Checkouts
	// Env is the environment for runs nobody's shell asked for, such as a
	// retest from the web; the runner filters it per test.
	Env []string
	// Limit is how many worktrees may run at once; below 1 means 1.
	Limit int
}

// DefaultLimit is half the CPUs, at least one.
func DefaultLimit(cpus int) int { return max(1, cpus/2) }

// Service is safe for concurrent use.
type Service struct {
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

// New returns a scheduler whose runs live as long as ctx.
func New(ctx context.Context, deps Deps) *Service {
	return &Service{deps: deps, ctx: ctx, limit: max(1, deps.Limit), busy: map[string]bool{}, live: map[string]bool{}}
}

// Submit queues a run of the tests in the worktree containing req.Dir.
// Requests that cannot run return the recorder's *runner.Error.
func (s *Service) Submit(ctx context.Context, req record.Request) (evidence.Run, error) {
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
func (s *Service) dispatch() {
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

func (s *Service) execute(j job) {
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
func (s *Service) QueuePositions() map[string]int {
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
func (s *Service) Live(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.live[id]
}

// Retest runs a known checkout's default tests again, whole: a person who
// asks wants evidence (decision 0016).
func (s *Service) Retest(ctx context.Context, checkoutID string) (evidence.Run, error) {
	c, ok := s.deps.Checkouts.Get(checkoutID)
	if !ok {
		return evidence.Run{}, fmt.Errorf("checkout %s: %w", checkoutID, ErrNotFound)
	}
	return s.Submit(ctx, record.Request{Dir: c.Path, Scope: scope.Full, Env: s.deps.Env})
}

// Runs lists runs newest first, optionally for one checkout and at most
// limit (0 means all).
func (s *Service) Runs(checkout string, limit int) ([]evidence.Run, error) {
	return s.deps.Records.Latest(checkout, limit), nil
}

// Run returns one run.
func (s *Service) Run(id string) (evidence.Run, error) {
	run, err := s.deps.Records.LoadRun(id)
	return run, notFound(err, "no run %s", id)
}

// Log returns a test's log.
func (s *Service) Log(id, test string) ([]byte, error) {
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
func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.wg.Wait()
}
