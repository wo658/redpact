package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
)

// RecordWorktree reports the code a worktree holds.
type RecordWorktree interface {
	Source(ctx context.Context, root string) (evidence.SourceState, error)
}

// BaseRunner runs commands on the base branch of a worktree's repository.
type BaseRunner interface {
	Ref(ctx context.Context, root string) (Ref, error)
	// Run runs defs on ref's commit. contained says whether they ran in a
	// workspace container in the worktree; the error is set when the base
	// branch cannot run them in the same kind of place.
	Run(ctx context.Context, ref Ref, defs []config.Def, contained bool, env []string, obs Observer) ([]TestRun, error)
	// Conflicts lists the paths that conflict when the worktree's HEAD is
	// merged into ref; none when there is nothing to merge into.
	Conflicts(ctx context.Context, root string, ref Ref) ([]string, error)
}

// Records lists stored runs newest first, optionally for one checkout and
// at most limit (0 means all).
type Records interface {
	Latest(checkout string, limit int) []evidence.Run
}

// Store keeps run records and logs.
type Store interface {
	SaveRun(run evidence.Run) error
	CreateLog(id, test string) (io.WriteCloser, error)
	// SaveChanged writes the run's changed files, one per line, and returns
	// the file's path.
	SaveChanged(id string, files []string) (string, error)
}

// Recorder records runs. Every field is required but Events, Base, Records
// and Finished.
type Recorder struct {
	Runner   Tester
	Worktree RecordWorktree
	Store    Store
	Clock    evidence.Clock
	// Random supplies the random part of run IDs.
	Random io.Reader
	// Events receives progress; nil means nobody is watching.
	Events evidence.Publisher
	// Base compares failures with the base branch; nil leaves them
	// uncompared.
	Base BaseRunner
	// Records tells how a command did before on the same code; nil means
	// every run stands alone.
	Records Records
	// Finished, when set, receives every run that ends, before its
	// run.finished event, so listeners find it already known.
	Finished func(evidence.Run)
}

// RecordRequest asks for a recorded run.
type RecordRequest struct {
	Dir   string
	Names []string
	// Scope is what to run when no names are given; zero means full.
	Scope config.Scope
	// Env is the caller's environment, filtered per test by the runner;
	// nil inherits the executor's own.
	Env []string
	// Checkout names the checkout the run belongs to when that is not the
	// worktree at Dir: the merge manager tests a checkout's work in its own
	// merge worktree. Empty means the worktree at Dir.
	Checkout string
	// Purpose is evidence.PurposeMerge for such a run.
	Purpose string
}

// Test queues and executes a run in one go.
func (s Recorder) Test(ctx context.Context, req RecordRequest) (evidence.Run, error) {
	run, err := s.Queue(ctx, req)
	if err != nil {
		return evidence.Run{}, err
	}
	return s.Execute(ctx, run, req.Env)
}

// Queue checks a request, gives the run its IDs and saves it as queued.
// Requests that cannot run return a *Error and leave no record.
func (s Recorder) Queue(ctx context.Context, req RecordRequest) (evidence.Run, error) {
	plan, err := s.Runner.Check(ctx, Request{Dir: req.Dir, Names: req.Names, Scope: req.Scope, FullRunSettings: s.fullRunSettings})
	if err != nil {
		return evidence.Run{}, err
	}
	run, err := s.newRun(plan)
	if err != nil {
		return evidence.Run{}, err
	}
	if req.Checkout != "" {
		run.CheckoutID = req.Checkout
	}
	run.Purpose = req.Purpose
	if err := s.Store.SaveRun(run); err != nil {
		return evidence.Run{}, err
	}
	s.publish(evidence.Event{Type: evidence.RunQueued, RunID: run.ID, CheckoutID: run.CheckoutID})
	return run, nil
}

// fullRunSettings returns the settings digest of the last full run of the
// worktree at root, "" when none recorded it. The merge manager's runs carry a
// checkout's ID but ran elsewhere.
func (s Recorder) fullRunSettings(root string) string {
	if s.Records == nil {
		return ""
	}
	for _, run := range s.Records.Latest(evidence.CheckoutID(root), 0) {
		if run.Settings != "" && run.Status == evidence.StatusFinished && run.Scope == config.ScopeFull && run.Purpose != evidence.PurposeMerge {
			return run.Settings
		}
	}
	return ""
}

// Execute runs a queued run and saves it as it starts and when it ends. The
// error is set only when the record cannot be saved.
func (s Recorder) Execute(ctx context.Context, run evidence.Run, env []string) (evidence.Run, error) {
	return s.ExecuteOn(ctx, run, env, nil)
}

// ExecuteOn is Execute with failures compared against base instead of the
// repository's base branch; nil means the base branch. The merge manager
// compares with the branch it merges into.
func (s Recorder) ExecuteOn(ctx context.Context, run evidence.Run, env []string, base *Ref) (evidence.Run, error) {
	picks := make([]Pick, 0, len(run.Tests))
	for _, t := range run.Tests {
		picks = append(picks, Pick{Name: t.Name, Narrowed: t.Narrowed})
	}
	plan, err := s.Runner.Resume(ctx, run.Worktree, picks)
	if err != nil {
		// The settings changed after the run was queued.
		run.Status = evidence.StatusFinished
		run.StartedAt = s.Clock.Now().UTC()
		run.FinishedAt = run.StartedAt
		run.Result = evidence.ResultFailed
		// Nothing ran, so it is no full run of any settings.
		run.Settings = ""
		run.Warnings = append(run.Warnings, err.Error())
		for i := range run.Tests {
			run.Tests[i].Status = evidence.StatusFinished
		}
		return s.finish(run)
	}
	return s.execute(ctx, run, plan, env, base)
}

func (s Recorder) publish(e evidence.Event) {
	if s.Events == nil {
		return
	}
	if e.At.IsZero() {
		e.At = s.Clock.Now().UTC()
	}
	s.Events.Publish(e)
}

// finish saves a finished run and announces it.
func (s Recorder) finish(run evidence.Run) (evidence.Run, error) {
	err := s.Store.SaveRun(run)
	if s.Finished != nil {
		s.Finished(run)
	}
	s.publish(evidence.Event{Type: evidence.RunFinished, RunID: run.ID, CheckoutID: run.CheckoutID, Result: string(run.Result)})
	return run, err
}

// newRun gives a planned run its IDs and lists its tests as queued.
func (s Recorder) newRun(plan Plan) (evidence.Run, error) {
	random := make([]byte, evidence.RandomBytes)
	if _, err := io.ReadFull(s.Random, random); err != nil {
		return evidence.Run{}, fmt.Errorf("cannot create a run id: %w", err)
	}
	run := evidence.Run{Info: evidence.Info{
		ID:         evidence.RunID(s.Clock.Now(), random),
		CheckoutID: evidence.CheckoutID(plan.Root),
		Worktree:   plan.Root,
		Status:     evidence.StatusQueued,
		Verdict:    evidence.Verdict{State: evidence.StateUnverified, Reasons: []evidence.Reason{evidence.ReasonNotRun}},
		Warnings:   plan.Warnings,
		Scope:      plan.Scope,
		Escalated:  plan.Escalated,
		MergeBase:  plan.MergeBase,
		Skipped:    plan.Skipped,
		Settings:   plan.Settings,
	}, Tests: []evidence.Test{}}
	for _, def := range plan.Tests {
		run.Tests = append(run.Tests, evidence.Test{
			Name:     def.Name,
			Mode:     def.Mode,
			Command:  def.Command,
			Narrowed: def.Narrowed,
			Status:   evidence.StatusQueued,
		})
	}
	return run, nil
}

// execute runs a planned run and saves it as it starts and when it ends.
func (s Recorder) execute(ctx context.Context, run evidence.Run, plan Plan, env []string, base *Ref) (evidence.Run, error) {
	start, err := s.source(ctx, plan.Root)
	if err != nil {
		run.Warnings = append(run.Warnings, fmt.Sprintf("cannot read the source state at the start: %v", err))
	}
	run.Status = evidence.StatusRunning
	run.StartedAt = s.Clock.Now().UTC()
	run.Source = &evidence.Source{Start: start}
	// The run keeps the tests it picked when it was queued. With other
	// settings by now it covers neither version, so it names none.
	resettled := run.Settings != plan.Settings
	if resettled {
		run.Settings = ""
	}
	ref, err := s.baseRef(ctx, plan.Root, base)
	if err != nil {
		run.Warnings = append(run.Warnings, fmt.Sprintf("cannot read the base branch: %v", err))
	}
	if ref.Commit != "" {
		run.Base = &evidence.BaseRef{Branch: ref.Branch, Commit: ref.Commit}
	}
	for i := range run.Tests {
		run.Tests[i].Status = evidence.StatusRunning
	}
	if err := s.Store.SaveRun(run); err != nil {
		return run, err
	}
	s.publish(evidence.Event{Type: evidence.RunStarted, RunID: run.ID, CheckoutID: run.CheckoutID})

	rec := &recorder{id: run.ID, checkoutID: run.CheckoutID, store: s.Store, clock: s.Clock, events: s.Events, durations: map[string]int64{}}
	changedFiles, err := s.Store.SaveChanged(run.ID, plan.Changed)
	if err != nil {
		run.Warnings = append(run.Warnings, fmt.Sprintf("cannot write the changed files for REDPACT_CHANGED_FILES: %v", err))
	}
	sc := run.Scope
	if sc == "" {
		sc = config.ScopeFull
	}
	tests := s.Runner.RunIn(ctx, plan.Root, plan.Tests, plan.Workspace, env, Vars(sc, plan.MergeBase, changedFiles), rec)

	// The end state is read even after a cancel, so use a fresh context.
	end, endErr := s.source(context.WithoutCancel(ctx), plan.Root)
	run.FinishedAt = s.Clock.Now().UTC()
	run.Source = &evidence.Source{Start: start, End: end}
	run.Warnings = append(run.Warnings, rec.warnings...)
	if endErr != nil {
		run.Warnings = append(run.Warnings, fmt.Sprintf("cannot read the source state at the end: %v", endErr))
	}
	run.Status = evidence.StatusFinished
	if ctx.Err() != nil {
		run.Status = evidence.StatusCanceled
	}

	// A state that could not be read cannot prove the code stayed the same.
	changed := start == nil || end == nil || !start.Same(*end)
	c := comparison{ref: ref}
	if !changed {
		c.tree = end.Tree
	}
	if !changed && run.Status == evidence.StatusFinished {
		warning := s.compare(ctx, &c, plan, tests, env, rec)
		if warning != "" {
			run.Warnings = append(run.Warnings, warning)
		}
	}
	if s.Records != nil && c.tree != "" {
		c.history = s.Records.Latest("", 0)
	}

	facts := evidence.Facts{SourceChanged: changed, SettingsChanged: resettled, Partial: sc != config.ScopeFull}
	if s.Base != nil && run.Status == evidence.StatusFinished {
		conflicts, err := s.Base.Conflicts(ctx, plan.Root, ref)
		if err != nil {
			// An unknown is not a conflict: the merge itself will tell.
			run.Warnings = append(run.Warnings, fmt.Sprintf("cannot preview the merge into %s: %v", ref.Branch, err))
		}
		run.Conflicts = conflicts
		facts.Conflict = len(conflicts) > 0
	}
	run.Result = evidence.ResultPassed
	run.Tests = []evidence.Test{}
	for _, tr := range tests {
		t := testOf(tr, rec.durations[tr.Name])
		t.Status = run.Status
		if tr.ResultsNote != "" {
			run.Warnings = append(run.Warnings, tr.Name+": "+tr.ResultsNote)
		}
		if tr.Status != Passed {
			run.Result = evidence.ResultFailed
		}
		if tr.Status == RunnerFailed {
			facts.NotRun = true
			run.Tests = append(run.Tests, t)
			continue
		}
		if warning := c.compareCases(&t, tr); warning != "" {
			run.Warnings = append(run.Warnings, warning)
		}
		if warning := c.judge(&t, tr, rec.durations, &facts); warning != "" {
			run.Warnings = append(run.Warnings, warning)
		}
		run.Tests = append(run.Tests, t)
	}
	run.Verdict = evidence.Decide(facts)
	if run.Status == evidence.StatusCanceled {
		run.Result = ""
	}
	return s.finish(run)
}

func (s Recorder) baseRef(ctx context.Context, root string, given *Ref) (Ref, error) {
	if s.Base == nil {
		return Ref{}, nil
	}
	if given != nil {
		return *given, nil
	}
	return s.Base.Ref(ctx, root)
}

// comparison is what a run knows beyond its own results.
type comparison struct {
	// tree is the code the run tested, or "" when it is not known.
	tree string
	ref  Ref
	// base holds failed commands' results on the base branch, by name.
	base map[string]TestRun
	// history holds stored runs, to count results on the same code.
	history []evidence.Run
}

// compare runs the commands that failed here on the base branch. A run on
// the base branch's own code needs no second run: its results are the base
// branch's. A narrowed command is left uncompared: it picks its cases from
// this branch's changes, so on the base branch it would not run the same
// cases. It returns a warning when the comparison could
// not be made.
func (s Recorder) compare(ctx context.Context, c *comparison, plan Plan, runs []TestRun, env []string, rec *recorder) string {
	var failed []config.Def
	for i, tr := range runs {
		if tr.Status == Failed && i < len(plan.Tests) && !plan.Tests[i].Narrowed {
			failed = append(failed, plan.Tests[i])
		}
	}
	if len(failed) == 0 || s.Base == nil || c.ref.Commit == "" {
		return ""
	}
	c.base = map[string]TestRun{}
	if c.tree != "" && c.tree == c.ref.Tree {
		for _, tr := range runs {
			if tr.Status == Failed {
				c.base[tr.Name] = tr
			}
		}
		return ""
	}
	base, err := s.Base.Run(ctx, c.ref, failed, plan.Workspace != nil, env, baseObserver{rec})
	if err != nil {
		return fmt.Sprintf("cannot compare failures with %s: %v", c.ref.Branch, err)
	}
	for i, tr := range base {
		c.base[failed[i].Name] = tr
	}
	return ""
}

// judge gives a test that ran to its end its state, counts it in facts and
// returns a warning when its state deserves one.
func (c comparison) judge(t *evidence.Test, tr TestRun, durations map[string]int64, facts *evidence.Facts) string {
	passes, fails := evidence.Tally(c.history, c.tree, tr.Name, tr.Command, tr.Conditions)
	if tr.Status == Failed {
		fails++
	} else {
		passes++
	}
	if b, ok := c.base[tr.Name]; ok {
		t.Base = baseOf(b, durations)
	}
	t.State = t.Classify(c.tree != "" && c.tree == c.ref.Tree, passes, fails)
	t.Runs = passes + fails
	if tr.Status == Passed {
		if t.State == evidence.TestStateFlaky {
			return fmt.Sprintf("%s passed, but failed %d of %d times on this same code.", t.Name, fails, t.Runs)
		}
		return ""
	}
	switch t.State {
	case evidence.TestStateNewFailure:
		facts.NewFailures++
	case evidence.TestStateFlaky:
		facts.FlakyFailures++
		return fmt.Sprintf("%s failed, but passed %d of %d times on this same code.", t.Name, passes, t.Runs)
	case evidence.TestStateBrokenOnBase:
		return fmt.Sprintf("%s fails on %s too (%s), so this worktree did not break it.", t.Name, c.ref.Branch, short(c.ref.Commit))
	default:
		facts.Uncompared++
	}
	return ""
}

// compareCases marks a failed command's kept cases against the same
// command's cases on the base branch and counts new and base failures over
// all its failed cases, kept or not. It returns a warning
// when the base branch's cases could not be read.
func (c comparison) compareCases(t *evidence.Test, tr TestRun) string {
	b, ok := c.base[tr.Name]
	if !ok || tr.Status != Failed || !tr.CasesRead || b.Status == RunnerFailed {
		return ""
	}
	if !b.CasesRead {
		note := b.ResultsNote
		if note == "" {
			note = "cannot read the results"
		}
		return fmt.Sprintf("%s on %s: %s; its cases were not compared.", tr.Name, c.ref.Branch, note)
	}
	t.Cases, _, _ = evidence.MarkCases(t.Cases, b.Cases)
	_, t.NewFailures, t.BaseFailures = evidence.MarkCases(tr.Cases, b.Cases)
	t.CasesCompared = true
	return ""
}

func baseOf(tr TestRun, durations map[string]int64) *evidence.BaseTest {
	b := &evidence.BaseTest{Result: string(tr.Status), Detail: tr.Detail}
	code := tr.ExitCode
	b.ExitCode = &code
	// A result remembered from an earlier run was not timed in this one.
	if d, ok := durations[evidence.BaseLog(tr.Name)]; ok {
		b.DurationMs = &d
	}
	return b
}

func short(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

// baseObserver records a command's run on the base branch under its base
// log name, so its log and events stay apart from the worktree's.
type baseObserver struct{ rec *recorder }

// RunID is the run the base commands are recorded in.
func (o baseObserver) RunID() string { return o.rec.id }

var (
	_ RunIDer = (*recorder)(nil)
	_ RunIDer = baseObserver{}
)

func (o baseObserver) TestStarted(name, command string) {
	o.rec.TestStarted(evidence.BaseLog(name), command)
}

func (o baseObserver) TestOutput(name string, p []byte) {
	o.rec.TestOutput(evidence.BaseLog(name), p)
}

func (o baseObserver) TestFinished(run TestRun) {
	run.Name = evidence.BaseLog(run.Name)
	o.rec.TestFinished(run)
}

func (s Recorder) source(ctx context.Context, root string) (*evidence.SourceState, error) {
	state, err := s.Worktree.Source(ctx, root)
	if err != nil {
		return nil, err
	}
	return &state, nil
}

func testOf(tr TestRun, durationMs int64) evidence.Test {
	code := tr.ExitCode
	var cases []evidence.Case
	var counts *evidence.CaseCounts
	// Results read only in part still name real failures.
	if tr.CasesRead || len(tr.Cases) > 0 {
		failed, n := evidence.Failures(tr.Cases)
		cases, counts = failed, &n
	}
	return evidence.Limit(evidence.Test{
		Cases:      cases,
		CaseCounts: counts,
		Name:       tr.Name,
		Mode:       tr.Mode,
		Command:    tr.Command,
		Narrowed:   tr.Narrowed,
		Conditions: tr.Conditions,
		Status:     evidence.StatusFinished,
		Result:     string(tr.Status),
		ExitCode:   &code,
		Detail:     tr.Detail,
		DurationMs: &durationMs,
	})
}

// maxLogChunk bounds a test.log event when a command prints without
// newlines.
const maxLogChunk = 64 * 1024

// recorder times each test, writes its log and publishes test events.
type recorder struct {
	id         string
	checkoutID string
	store      Store
	clock      evidence.Clock
	events     evidence.Publisher

	mu        sync.Mutex
	started   time.Time
	log       io.WriteCloser
	pending   []byte
	durations map[string]int64
	warnings  []string
}

// RunID labels what the run starts on the container engine.
func (r *recorder) RunID() string { return r.id }

func (r *recorder) event(e evidence.Event) {
	if r.events == nil {
		return
	}
	e.RunID, e.CheckoutID = r.id, r.checkoutID
	e.At = r.clock.Now().UTC()
	r.events.Publish(e)
}

func (r *recorder) TestStarted(name, command string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.started = r.clock.Now()
	log, err := r.store.CreateLog(r.id, name)
	if err != nil {
		r.warnings = append(r.warnings, fmt.Sprintf("cannot write the log of %s: %v", name, err))
	}
	r.log = log
	r.event(evidence.Event{Type: evidence.TestStarted, Test: name, Command: command})
}

func (r *recorder) TestOutput(name string, p []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.log != nil {
		_, _ = r.log.Write(p)
	}
	// Events carry whole lines; a partial line waits for the rest.
	r.pending = append(r.pending, p...)
	cut := bytes.LastIndexByte(r.pending, '\n') + 1
	if cut == 0 && len(r.pending) >= maxLogChunk {
		cut = len(r.pending)
	}
	if cut > 0 {
		r.event(evidence.Event{Type: evidence.TestLog, Test: name, Text: string(r.pending[:cut])})
		r.pending = append(r.pending[:0], r.pending[cut:]...)
	}
}

func (r *recorder) TestFinished(run TestRun) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.pending) > 0 {
		r.event(evidence.Event{Type: evidence.TestLog, Test: run.Name, Text: string(r.pending)})
		r.pending = r.pending[:0]
	}
	r.durations[run.Name] = r.clock.Now().Sub(r.started).Milliseconds()
	if r.log != nil {
		if err := r.log.Close(); err != nil {
			r.warnings = append(r.warnings, fmt.Sprintf("cannot write the log of %s: %v", run.Name, err))
		}
		r.log = nil
	}
	r.event(evidence.Event{Type: evidence.TestFinished, Test: run.Name, Result: string(run.Status)})
}

// Recover closes the runs a previous runtime left queued or running and saves
// them. Only one runtime holds the lock, so at its start no other process can
// still be working on them. It returns runs with those records replaced.
func (s Recorder) Recover(runs []evidence.Run) ([]evidence.Run, error) {
	now := s.Clock.Now().UTC()
	out := make([]evidence.Run, len(runs))
	var errs []error
	for i, run := range runs {
		out[i] = run
		if !run.Unfinished() {
			continue
		}
		out[i] = evidence.Abandon(run, now)
		if err := s.Store.SaveRun(out[i]); err != nil {
			errs = append(errs, fmt.Errorf("cannot save abandoned run %s: %w", run.ID, err))
		}
	}
	return out, errors.Join(errs...)
}
