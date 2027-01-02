package report

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
)

// Errors the API and the CLI map to codes.
var (
	// ErrNotFound: no checkout has that ID.
	ErrNotFound = errors.New("unknown checkout")
	// ErrNotTested: the worktree has no run yet, so it has no report.
	ErrNotTested = errors.New("this worktree has no run yet")
	// ErrInvalid: a summary without text or in an unknown format.
	ErrInvalid = errors.New("invalid request")
)

// Git reads a worktree.
type Git interface {
	Source(ctx context.Context, dir string) (evidence.SourceState, error)
	Log(ctx context.Context, dir, base string, limit int) ([]git.Commit, error)
	// DiffStat sums what differs between the merge base and the worktree.
	DiffStat(ctx context.Context, dir, base string) (git.DiffStat, error)
}

// Checkouts reads a known checkout as it stands now.
type Checkouts interface {
	Get(id string) (evidence.Checkout, bool)
}

// readSource reads the code the worktree at dir holds, as Git.Source does.
type readSource = func(ctx context.Context, dir string) (evidence.SourceState, error)

// ReportCheckouts also finds a checkout for a caller that reads its code
// itself, so one request does not hash a worktree twice.
type ReportCheckouts interface {
	Checkouts
	// Locate finds a checkout's path without reading the code it holds.
	Locate(id string) (evidence.Checkout, bool)
	// GetWith is Get reading the code through source.
	GetWith(id string, source readSource) (evidence.Checkout, bool)
}

// Runs lists stored runs newest first, optionally for one checkout and at
// most limit (0 means all).
type Runs interface {
	Latest(checkout string, limit int) []evidence.Run
}

// Verdicts gives commits the verdict of the run that tested their tree.
type Verdicts interface {
	Fill(ctx context.Context, dir string, commits []git.Commit)
}

// Store keeps the stored part of reports, by checkout ID.
type Store interface {
	SaveReport(checkoutID string, r Report) error
	LoadReport(checkoutID string) (r Report, found bool, err error)
	// ReportIDs lists the checkouts that have a stored report.
	ReportIDs() ([]string, error)
}

// Deps are what the service works with. Every field is required but
// Events.
type Deps struct {
	Git       Git
	Checkouts ReportCheckouts
	Runs      Runs
	Verdicts  Verdicts
	Store     Store
	Clock     evidence.Clock
	// Events hears of every change; nil means nobody is listening.
	Events evidence.Publisher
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
	// The report is loaded before the code is read: a summary submitted in
	// between must not look stale against the code from before it.
	s.mu.Lock()
	r, err := s.load(id)
	s.mu.Unlock()
	if err != nil {
		return View{}, err
	}
	// The verdict and the report are shown as of the same code.
	source := readOnce(s.deps.Git.Source)
	c, known := s.deps.Checkouts.GetWith(id, source)
	if !known {
		// A saved link can outlive both the checkout and its run records.
		if r.Summary == nil || StateOf(r, evidence.SourceState{}) != evidence.ReportStateMerged {
			return View{}, ErrNotFound
		}
		var facts Facts
		if r.Snapshot != nil {
			facts = *r.Snapshot
		}
		return NewView(id, r, r.Summary.Source, facts), nil
	}
	// A worktree that is gone reads as zero: its report is still shown.
	now, _ := source(ctx, c.Path)
	return s.view(ctx, c, r, now), nil
}

// readOnce remembers the first answer of read, for one request about one
// worktree. An error is not kept: the next caller may have more time.
func readOnce(read readSource) readSource {
	var kept *evidence.SourceState
	return func(ctx context.Context, dir string) (evidence.SourceState, error) {
		if kept != nil {
			return *kept, nil
		}
		now, err := read(ctx, dir)
		if err == nil {
			kept = &now
		}
		return now, err
	}
}

// Submit stores a summary in format for a known checkout, written on the
// code its worktree holds now.
func (s *Service) Submit(ctx context.Context, id, text string, format Format) (View, error) {
	// The verdict in the snapshot and the summary are of the same code.
	source := readOnce(s.deps.Git.Source)
	c, ok := s.deps.Checkouts.GetWith(id, source)
	// A report sums up tested work: a worktree the runtime knows but never
	// ran, such as a new worktree of a known repository, has nothing to show.
	if !ok || c.LastRunID == nil {
		return View{}, ErrNotTested
	}
	snapshot := s.facts(ctx, c, evidence.SourceState{})
	r, now, err := s.change(ctx, c, source, true, func(r Report, now evidence.SourceState, at time.Time) (Report, error) {
		next, err := Submit(r, text, format, now, at)
		if err != nil {
			return r, err
		}
		snapshot.Head = now.Commit
		next.Snapshot = &snapshot
		next.RepoID, next.ProjectID = c.RepoID, c.ProjectID
		return next, nil
	})
	if err != nil {
		return View{}, err
	}
	return NewView(c.ID, r, now, *r.Snapshot), nil
}

// Ref is a checkout's report in short, for checkouts and work items: nil
// until a summary was submitted. With it comes the delivery that still
// stands, which work without a report can have too. now is asked only when
// there is a report or a delivery.
func (s *Service) Ref(id string, now func() evidence.SourceState) (*evidence.ReportRef, evidence.Delivery) {
	s.mu.Lock()
	r, err := s.load(id)
	s.mu.Unlock()
	if err != nil || (r.Summary == nil && r.Delivery == nil) {
		return nil, evidence.NoDelivery()
	}
	code := now()
	if r.Summary == nil {
		return nil, Standing(r, code)
	}
	ref := Ref(id, r, code)
	if ref.State == evidence.ReportStateMerged && r.Snapshot != nil {
		ref.ArchivedRepoID, ref.ArchivedProjectID, ref.ArchivedBranch = r.RepoID, r.ProjectID, r.Snapshot.Branch
	}
	return ref, Standing(r, code)
}

// Change applies one transition to a known checkout's report, saves it,
// announces it and returns what is stored. The merge manager moves a report's
// delivery through it; apply's error comes back as it is. now is the code the
// worktree holds, read once, zero when it cannot be read. A transition that
// does not depend on it goes through Record.
func (s *Service) Change(ctx context.Context, id string, apply func(r Report, now evidence.SourceState, at time.Time) (Report, error)) (Report, error) {
	c, ok := s.deps.Checkouts.Locate(id)
	if !ok {
		return Report{}, ErrNotFound
	}
	r, _, err := s.change(ctx, c, s.deps.Git.Source, false, apply)
	return r, err
}

// Record is Change for a transition that is the same whatever the worktree
// holds, such as a delivery's next step: it reads no worktree.
func (s *Service) Record(id string, apply func(r Report, at time.Time) (Report, error)) (Report, error) {
	return s.save(id, evidence.SourceState{}, func(r Report, _ evidence.SourceState, at time.Time) (Report, error) {
		return apply(r, at)
	})
}

// Stored returns a known checkout's stored report and the code its worktree
// holds now, zero when it cannot be read. Merges are decided on that code,
// so every call reads it afresh, after the report.
func (s *Service) Stored(ctx context.Context, id string) (Report, evidence.SourceState, error) {
	c, ok := s.deps.Checkouts.Locate(id)
	if !ok {
		return Report{}, evidence.SourceState{}, ErrNotFound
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

// change applies one transition to c's report on the code source reads,
// saves it and announces it. needsSource refuses the change when the worktree
// cannot be read: a summary bound to no code would bind nothing.
func (s *Service) change(ctx context.Context, c evidence.Checkout, source readSource, needsSource bool, apply func(r Report, now evidence.SourceState, at time.Time) (Report, error)) (Report, evidence.SourceState, error) {
	now, err := source(ctx, c.Path)
	if err != nil && needsSource {
		return Report{}, now, fmt.Errorf("cannot read the worktree's code: %w", err)
	}
	r, err := s.save(c.ID, now, apply)
	return r, now, err
}

// save is one read, rule and write of a checkout's report, announced once
// it is stored.
func (s *Service) save(id string, now evidence.SourceState, apply func(r Report, now evidence.SourceState, at time.Time) (Report, error)) (Report, error) {
	at := s.deps.Clock.Now().UTC()

	s.mu.Lock()
	r, err := s.load(id)
	if err == nil {
		r, err = apply(r, now, at)
	}
	if err == nil {
		err = s.deps.Store.SaveReport(id, r)
	}
	if err == nil {
		s.known[id] = r
	}
	s.mu.Unlock()
	if errors.Is(err, ErrEmpty) || errors.Is(err, ErrFormat) {
		return Report{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if err != nil {
		return Report{}, err
	}
	if s.deps.Events != nil {
		s.deps.Events.Publish(evidence.Event{Type: evidence.ReportUpdated, At: at, CheckoutID: id})
	}
	return r, nil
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
	if r.Snapshot != nil && r.Summary != nil && StateOf(r, now) == evidence.ReportStateMerged {
		return NewView(c.ID, r, r.Summary.Source, *r.Snapshot)
	}
	return NewView(c.ID, r, now, s.facts(ctx, c, now))
}

func (s *Service) facts(ctx context.Context, c evidence.Checkout, now evidence.SourceState) Facts {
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
		if run.Status != evidence.StatusFinished || run.Purpose == evidence.PurposeMerge {
			continue
		}
		id := run.ID
		facts.RunID = &id
		facts.Conflicts = run.Conflicts
		for _, t := range run.Tests {
			if t.State == evidence.TestStateNewFailure {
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
	return facts
}
