// Package report keeps each checkout's work report: it stores what agents
// and people say, reads the facts Redpact knows and joins both into the
// report the API and the CLI show.
package report

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/history"
)

// Errors the API and the CLI map to codes.
var (
	// ErrNotFound: no checkout has that ID.
	ErrNotFound = errors.New("unknown checkout")
	// ErrNotTested: the worktree has no run yet, so it has no report.
	ErrNotTested = errors.New("this worktree has no run yet")
	// ErrNoWorktree: the folder is not inside a git worktree.
	ErrNoWorktree = errors.New("not inside a git worktree")
	// ErrInvalid: a summary or a change request without text.
	ErrInvalid = errors.New("invalid request")
)

// Git reads a worktree.
type Git interface {
	Root(ctx context.Context, dir string) (string, error)
	Source(ctx context.Context, dir string) (evidence.SourceState, error)
	Log(ctx context.Context, dir, base string, limit int) ([]history.Commit, error)
	// DiffStat sums what differs between the merge base and the worktree.
	DiffStat(ctx context.Context, dir, base string) (history.DiffStat, error)
	// Resolve returns the commit a revision names, "" when none.
	Resolve(ctx context.Context, dir, rev string) (string, error)
}

// Checkouts reads a known checkout as it stands now.
type Checkouts interface {
	Get(id string) (evidence.Checkout, bool)
}

// Runs lists stored runs newest first, optionally for one checkout and at
// most limit (0 means all).
type Runs interface {
	Latest(checkout string, limit int) []evidence.Run
}

// Verdicts gives commits the verdict of the run that tested their tree.
type Verdicts interface {
	Fill(ctx context.Context, dir string, commits []history.Commit)
}

// Store keeps the stored part of reports, by checkout ID.
type Store interface {
	SaveReport(checkoutID string, r Report) error
	LoadReport(checkoutID string) (r Report, found bool, err error)
	// ReportIDs lists the checkouts that have a stored report.
	ReportIDs() ([]string, error)
}

// Clock tells the time.
type Clock interface {
	Now() time.Time
}

// Publisher receives report events.
type Publisher interface {
	Publish(e evidence.Event)
}

// Deps are what the service works with. Every field is required but
// Events.
type Deps struct {
	Git       Git
	Checkouts Checkouts
	Runs      Runs
	Verdicts  Verdicts
	Store     Store
	Clock     Clock
	// Events hears of every change; nil means nobody is listening.
	Events Publisher
}

// Service is safe for concurrent use.
type Service struct {
	deps Deps

	// mu makes each change one read, rule and write.
	mu sync.Mutex
	// known remembers stored reports. Only this runtime writes them, so
	// they are read from disk once.
	known map[string]Report
}

// New returns a service.
func New(deps Deps) *Service {
	return &Service{deps: deps, known: map[string]Report{}}
}

// Get returns a known checkout's report; one nobody reported on yet is a
// draft at version 0.
func (s *Service) Get(ctx context.Context, id string) (View, error) {
	c, err := s.checkout(id)
	if err != nil {
		return View{}, err
	}
	s.mu.Lock()
	r, err := s.load(id)
	s.mu.Unlock()
	if err != nil {
		return View{}, err
	}
	// A worktree that is gone reads as zero: its report is still shown.
	now, _ := s.deps.Git.Source(ctx, c.Path)
	return s.view(ctx, c, r, now), nil
}

// Submit stores a summary in format for the worktree that contains dir,
// written on the code the worktree holds now.
func (s *Service) Submit(ctx context.Context, dir, text, format string) (View, error) {
	root, err := s.deps.Git.Root(ctx, dir)
	if err != nil {
		return View{}, fmt.Errorf("%w: %v", ErrNoWorktree, err)
	}
	c, ok := s.deps.Checkouts.Get(evidence.CheckoutID(root))
	if !ok {
		return View{}, fmt.Errorf("%w: %s", ErrNotTested, root)
	}
	base := s.baseTip(ctx, c)
	return s.change(ctx, c, true, func(r Report, now evidence.SourceState, at time.Time) (Report, error) {
		return Submit(r, text, format, now, base, at)
	})
}

// RequestChanges adds a person's change request.
func (s *Service) RequestChanges(ctx context.Context, id, body string) (View, error) {
	c, err := s.checkout(id)
	if err != nil {
		return View{}, err
	}
	return s.change(ctx, c, false, func(r Report, _ evidence.SourceState, at time.Time) (Report, error) {
		return RequestChanges(r, body, at)
	})
}

// Ref is a checkout's report in short, for checkouts and work items: nil
// until a summary was submitted. With it comes the delivery that still
// stands. now is asked only when a report exists.
func (s *Service) Ref(id string, now func() evidence.SourceState) (*evidence.ReportRef, evidence.Delivery) {
	s.mu.Lock()
	r, err := s.load(id)
	s.mu.Unlock()
	// Only a summary is reviewed, and only reviewed work is delivered.
	if err != nil || r.Summary == nil {
		return nil, evidence.NoDelivery()
	}
	code := now()
	return Ref(id, r, code), Standing(r, code)
}

// Change applies one transition to a known checkout's report, saves it and
// announces it, like the changes above. The merge manager moves a report's
// delivery through it; apply's error comes back as it is.
// now is zero when the worktree cannot be read.
func (s *Service) Change(ctx context.Context, id string, apply func(r Report, now evidence.SourceState, at time.Time) (Report, error)) (View, error) {
	c, err := s.checkout(id)
	if err != nil {
		return View{}, err
	}
	return s.change(ctx, c, false, apply)
}

// Stored returns a known checkout's stored report and the code its worktree
// holds now, zero when it cannot be read.
func (s *Service) Stored(ctx context.Context, id string) (Report, evidence.SourceState, error) {
	c, err := s.checkout(id)
	if err != nil {
		return Report{}, evidence.SourceState{}, err
	}
	s.mu.Lock()
	r, err := s.load(id)
	s.mu.Unlock()
	if err != nil {
		return Report{}, evidence.SourceState{}, err
	}
	now, _ := s.deps.Git.Source(ctx, c.Path)
	return r, now, nil
}

// Saved returns a checkout's stored report without reading its worktree:
// for a caller that needs only what was recorded, such as the delivery.
func (s *Service) Saved(id string) (Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load(id)
}

// Delivering lists the checkouts whose stored delivery is queued or under
// way. A runtime that starts finds there what one before it left undone.
func (s *Service) Delivering() ([]string, error) {
	ids, err := s.deps.Store.ReportIDs()
	if err != nil {
		return nil, err
	}
	var out []string
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		// A record that cannot be read is nothing to resume.
		if r, err := s.load(id); err == nil && r.Delivery != nil && r.Delivery.InProgress() {
			out = append(out, id)
		}
	}
	return out, nil
}

func (s *Service) checkout(id string) (evidence.Checkout, error) {
	c, ok := s.deps.Checkouts.Get(id)
	if !ok {
		return evidence.Checkout{}, ErrNotFound
	}
	return c, nil
}

// change applies one transition to c's report, saves it and announces it.
// needsSource refuses the change when the worktree cannot be read: a
// summary bound to no code would bind nothing.
func (s *Service) change(ctx context.Context, c evidence.Checkout, needsSource bool, apply func(r Report, now evidence.SourceState, at time.Time) (Report, error)) (View, error) {
	now, err := s.deps.Git.Source(ctx, c.Path)
	if err != nil && needsSource {
		return View{}, fmt.Errorf("cannot read the worktree's code: %w", err)
	}
	at := s.deps.Clock.Now().UTC()

	s.mu.Lock()
	r, err := s.load(c.ID)
	if err == nil {
		r, err = apply(r, now, at)
	}
	if err == nil {
		err = s.deps.Store.SaveReport(c.ID, r)
	}
	if err == nil {
		s.known[c.ID] = r
	}
	s.mu.Unlock()
	if errors.Is(err, ErrEmpty) || errors.Is(err, ErrFormat) {
		return View{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if err != nil {
		return View{}, err
	}
	if s.deps.Events != nil {
		s.deps.Events.Publish(evidence.Event{Type: evidence.ReportUpdated, At: at, ReportID: c.ID, CheckoutID: c.ID})
	}
	return s.view(ctx, c, r, now), nil
}

// load returns a stored report, or the zero report when there is none.
// s.mu must be held.
func (s *Service) load(id string) (Report, error) {
	if r, ok := s.known[id]; ok {
		return r, nil
	}
	if !evidence.ValidCheckoutID(id) {
		return Report{}, ErrNotFound
	}
	r, _, err := s.deps.Store.LoadReport(id)
	if err != nil {
		return Report{}, err
	}
	s.known[id] = r
	return r, nil
}

// view joins a stored report with the facts as they are now. What Git
// cannot tell, such as about a worktree that is gone, stays empty.
func (s *Service) view(ctx context.Context, c evidence.Checkout, r Report, now evidence.SourceState) View {
	facts := Facts{
		Branch:      c.Branch,
		Head:        now.Commit,
		Uncommitted: now.Changes != "",
		Verdict:     c.Verdict,
	}
	if c.Base != nil {
		facts.Base = *c.Base
	}
	if c.Ahead != nil {
		facts.Ahead = *c.Ahead
	}
	if c.Behind != nil {
		facts.Behind = *c.Behind
	}
	for _, run := range s.deps.Runs.Latest(c.ID, 0) {
		// The merge manager's runs tested merged code, not this worktree's.
		if run.Status != evidence.Finished || run.Purpose == evidence.PurposeMerge {
			continue
		}
		id := run.ID
		facts.RunID = &id
		facts.Conflicts = run.Conflicts
		for _, t := range run.Tests {
			if t.State == evidence.NewFailure {
				facts.NewFailures = append(facts.NewFailures, t.Name)
			}
		}
		break
	}
	if facts.Base != "" {
		if commits, err := s.deps.Git.Log(ctx, c.Path, facts.Base, MaxCommits); err == nil {
			s.deps.Verdicts.Fill(ctx, c.Path, commits)
			for _, k := range commits {
				facts.Commits = append(facts.Commits, Commit{SHA: k.SHA, Message: k.Message, Author: k.Author, At: k.At, Verdict: k.Verdict})
			}
		}
		if files, err := s.deps.Git.DiffStat(ctx, c.Path, facts.Base); err == nil {
			facts.Files = files
		}
	}
	return NewView(c.ID, r, now, facts)
}

// baseTip is the commit c's base branch is at now, "" when it has none or
// it cannot be read: a missing base only leaves the record shorter.
func (s *Service) baseTip(ctx context.Context, c evidence.Checkout) string {
	if c.Base == nil || *c.Base == "" {
		return ""
	}
	tip, err := s.deps.Git.Resolve(ctx, c.Path, *c.Base+"^{commit}")
	if err != nil {
		return ""
	}
	return tip
}
