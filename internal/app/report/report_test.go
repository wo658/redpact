package report

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/history"
	"github.com/wo658/redpact/internal/domain/ident"
	domain "github.com/wo658/redpact/internal/domain/report"
	"github.com/wo658/redpact/internal/domain/verdict"
)

const root = "/wt/feature"

var (
	id = ident.Checkout(root)
	t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	codeA = evidence.SourceState{Commit: "c1", Tree: "ta"}
	codeB = evidence.SourceState{Commit: "c2", Tree: "tb"}
)

type harness struct {
	*Service
	git    *fakeGit
	store  *fakeStore
	events *fakeEvents
	clock  *fakeClock
	runs   *fakeRuns
}

// newHarness knows one checkout, on branch feature two commits ahead of
// main, whose last finished run was ready.
func newHarness() *harness {
	base, ahead, behind := "main", 2, 1
	ready := evidence.Verdict{State: verdict.Ready, Reasons: []verdict.Reason{}}
	h := &harness{
		git:    &fakeGit{source: codeA},
		store:  &fakeStore{reports: map[string]domain.Report{}},
		events: &fakeEvents{},
		clock:  &fakeClock{now: t0},
		runs:   &fakeRuns{},
	}
	checkouts := fakeCheckouts{id: {ID: id, Repo: "/repo", Path: root, Branch: "feature", Base: &base, Ahead: &ahead, Behind: &behind, Verdict: &ready}}
	h.Service = New(Deps{Git: h.git, Checkouts: checkouts, Runs: h.runs, Verdicts: fakeVerdicts{}, Store: h.store, Clock: h.clock, Events: h.events})
	return h
}

func TestGetWithoutAReportIsADraft(t *testing.T) {
	h := newHarness()
	v, err := h.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if v.ID != id || v.CheckoutID != id || v.State != domain.Draft || v.Version != 0 || v.Summary != nil || v.SubmittedAt != nil {
		t.Fatalf("view = %+v, want a draft at version 0", v)
	}
	if len(h.store.saved) != 0 {
		t.Fatal("reading a report stored one")
	}
	if _, err := h.Get(context.Background(), "bbbbbbbbbbbb"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get of an unknown checkout: error = %v, want ErrNotFound", err)
	}
}

func TestFacts(t *testing.T) {
	h := newHarness()
	ready := verdict.Ready
	at := t0.Add(-time.Hour)
	h.git.commits = []history.Commit{
		{SHA: "k2", Parents: []string{"k1"}, Message: "second", Author: "sora", At: at},
		{SHA: "k1", Parents: []string{"b"}, Message: "first", Author: "sora", At: at},
	}
	h.git.files = domain.Files{Changed: 3, Insertions: 10, Deletions: 2}
	*h.runs = fakeRuns{
		{Info: evidence.Info{ID: "r3", CheckoutID: id, Status: evidence.Running}},
		{
			Info: evidence.Info{ID: "r2", CheckoutID: id, Status: evidence.Finished, Conflicts: []string{"a.txt"}},
			Tests: []evidence.Test{
				{Name: "unit", State: verdict.NewFailure},
				{Name: "lint", State: verdict.Healthy},
				{Name: "api", State: verdict.NewFailure},
			},
		},
		{Info: evidence.Info{ID: "r1", CheckoutID: id, Status: evidence.Finished}, Tests: []evidence.Test{{Name: "old", State: verdict.NewFailure}}},
	}
	h.git.source = evidence.SourceState{Commit: "c1", Changes: "h", Tree: "td"}
	v, err := h.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	run := "r2"
	want := domain.Facts{
		Branch: "feature", Base: "main", Head: "c1", Ahead: 2, Behind: 1,
		Commits: []domain.Commit{
			{SHA: "k2", Message: "second", Author: "sora", At: at, Verdict: &ready},
			{SHA: "k1", Message: "first", Author: "sora", At: at},
		},
		Files:       domain.Files{Changed: 3, Insertions: 10, Deletions: 2},
		Uncommitted: true,
		Verdict:     &evidence.Verdict{State: verdict.Ready, Reasons: []verdict.Reason{}},
		RunID:       &run,
		NewFailures: []string{"unit", "api"},
		Conflicts:   []string{"a.txt"},
	}
	if !reflect.DeepEqual(v.Facts, want) {
		t.Fatalf("facts =\n%+v\nwant\n%+v", v.Facts, want)
	}
	if h.git.logged != root+" main 50" || h.git.diffed != root+" main" {
		t.Fatalf("read log %q and diff %q", h.git.logged, h.git.diffed)
	}
}

// A worktree that is gone still shows its report, with what is known.
func TestFactsOfAWorktreeThatIsGone(t *testing.T) {
	h := newHarness()
	if _, err := h.Submit(context.Background(), root, "done", domain.Markdown); err != nil {
		t.Fatal(err)
	}
	h.git.err = errors.New("no such folder")
	v, err := h.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if v.Summary == nil || !v.Summary.Stale || v.Facts.Head != "" || len(v.Facts.Commits) != 0 || v.Facts.Branch != "feature" {
		t.Fatalf("view = %+v", v)
	}
}

func TestSubmit(t *testing.T) {
	h := newHarness()
	ctx := context.Background()
	v, err := h.Submit(ctx, root+"/sub", "what and why", domain.Markdown)
	if err != nil {
		t.Fatal(err)
	}
	if v.State != domain.Review || v.Version != 1 || v.Summary == nil || v.Summary.Text != "what and why" || v.Summary.Stale || !v.SubmittedAt.Equal(t0) {
		t.Fatalf("view = %+v", v)
	}
	stored := h.store.reports[id]
	if stored.Summary == nil || stored.Summary.Source != codeA || len(h.store.saved) != 1 {
		t.Fatalf("stored = %+v after %d saves; want the summary bound to the code", stored, len(h.store.saved))
	}
	want := []evidence.Event{{Type: evidence.ReportUpdated, At: t0, ReportID: id, CheckoutID: id}}
	if !reflect.DeepEqual(h.events.list, want) {
		t.Fatalf("events = %+v, want %+v", h.events.list, want)
	}

	// The code moves on: the summary is stale, and a new one is version 2.
	h.git.source = codeB
	if v, _ := h.Get(ctx, id); !v.Summary.Stale || v.State != domain.Review {
		t.Fatalf("after an edit: %+v, want a stale summary still in review", v)
	}
	if v, err := h.Submit(ctx, root, "again", domain.Markdown); err != nil || v.Version != 2 || v.Summary.Stale {
		t.Fatalf("second submit = %+v, %v", v, err)
	}
}

func TestSubmitRefusals(t *testing.T) {
	tests := []struct {
		name    string
		dir     string
		text    string
		format  string
		break_  func(h *harness)
		wantErr error
	}{
		{name: "an empty summary", dir: root, text: " \n", wantErr: ErrInvalid},
		{name: "an unknown format", dir: root, text: "s", format: "pdf", wantErr: ErrInvalid},
		{name: "outside a worktree", dir: "/elsewhere", text: "s", break_: func(h *harness) { h.git.rootErr = errors.New("not a git repository") }, wantErr: ErrNoWorktree},
		{name: "a worktree without a run", dir: "/wt/other", text: "s", wantErr: ErrNotTested},
		{name: "changes not committed", dir: root, text: "s", break_: func(h *harness) { h.git.source = evidence.SourceState{Commit: "c1", Changes: "h", Tree: "td"} }, wantErr: ErrUncommitted},
		{name: "a worktree that cannot be read", dir: root, text: "s", break_: func(h *harness) { h.git.err = errBroken }, wantErr: errBroken},
		{name: "a report that cannot be saved", dir: root, text: "s", break_: func(h *harness) { h.store.saveErr = errBroken }, wantErr: errBroken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness()
			if tt.break_ != nil {
				tt.break_(h)
			}
			format := tt.format
			if format == "" {
				format = domain.Markdown
			}
			if _, err := h.Submit(context.Background(), tt.dir, tt.text, format); !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if len(h.events.list) != 0 {
				t.Fatalf("events = %+v, want none", h.events.list)
			}
			// A change that was not saved is not remembered either.
			h.store.saveErr, h.git.err, h.git.rootErr = nil, nil, nil
			if v, err := h.Get(context.Background(), id); err != nil || v.Version != 0 {
				t.Fatalf("after the refusal: %+v, %v; want the report untouched", v, err)
			}
		})
	}
}

func TestRequestChanges(t *testing.T) {
	h := newHarness()
	ctx := context.Background()
	if _, err := h.Submit(ctx, root, "done", domain.Markdown); err != nil {
		t.Fatal(err)
	}
	// A change request binds to no code, so it needs no readable worktree.
	h.git.err = errBroken
	v, err := h.RequestChanges(ctx, id, "rename it")
	if err != nil || v.State != domain.Draft || len(v.ChangeRequests) != 1 || !v.ChangeRequests[0].Open || v.ChangeRequests[0].ID != 1 {
		t.Fatalf("RequestChanges = %+v, %v", v, err)
	}
	if n := len(h.events.list); n != 2 || h.events.list[1].Type != evidence.ReportUpdated {
		t.Fatalf("events = %+v, want one per change", h.events.list)
	}
	h.git.err = nil
	if _, err := h.RequestChanges(ctx, id, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("an empty change request: error = %v, want ErrInvalid", err)
	}
	if _, err := h.RequestChanges(ctx, "bbbbbbbbbbbb", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a change request for an unknown checkout: error = %v, want ErrNotFound", err)
	}
	// The next summary closes the request.
	if v, err := h.Submit(ctx, root, "renamed", domain.Markdown); err != nil || v.State != domain.Review || v.ChangeRequests[0].Open || v.Version != 2 {
		t.Fatalf("resubmit = %+v, %v", v, err)
	}
}

func TestRef(t *testing.T) {
	h := newHarness()
	asked := 0
	now := func() evidence.SourceState {
		asked++
		return codeA
	}
	if ref, _ := h.Ref(id, now); ref != nil || asked != 0 {
		t.Fatalf("Ref without a report = %+v after reading the worktree %d times; want nil and no read", ref, asked)
	}
	if _, err := h.Submit(context.Background(), root, "done", domain.Markdown); err != nil {
		t.Fatal(err)
	}
	ref, _ := h.Ref(id, now)
	if ref == nil || ref.ID != id || ref.State != "review" || !ref.SubmittedAt.Equal(t0) {
		t.Fatalf("Ref = %+v", ref)
	}
	if ref, _ := h.Ref("not-an-id", now); ref != nil {
		t.Fatalf("Ref of a bad ID = %+v", ref)
	}
}

// A runtime that starts later reads what an earlier one stored.
func TestStoredReportIsRead(t *testing.T) {
	h := newHarness()
	h.store.reports[id] = domain.Report{Version: 3, Summary: &domain.Summary{Text: "s", At: t0, Source: codeA}, SubmittedAt: t0, UpdatedAt: t0}
	v, err := h.Get(context.Background(), id)
	if err != nil || v.Version != 3 || v.State != domain.Review {
		t.Fatalf("Get = %+v, %v", v, err)
	}
	other := newHarness()
	other.store.loadErr = errBroken
	if _, err := other.Get(context.Background(), id); !errors.Is(err, errBroken) {
		t.Fatalf("Get of an unreadable record: error = %v", err)
	}
}

var errBroken = errors.New("broken")

type fakeGit struct {
	source  evidence.SourceState
	err     error
	rootErr error
	commits []history.Commit
	files   domain.Files
	logged  string
	diffed  string

	tips       map[string]string
	ranged     []history.Commit
	rangeErr   error
	rangedArgs string
	stat       []domain.FileStat
	statArgs   string
	counts     map[string]int
}

// Resolve answers from tips: a revision it does not hold names nothing.
func (g *fakeGit) Resolve(_ context.Context, _, rev string) (string, error) {
	return g.tips[rev], nil
}

func (g *fakeGit) Range(_ context.Context, dir, from, to string, limit int) ([]history.Commit, error) {
	g.rangedArgs = fmt.Sprintf("%s %s %s %d", dir, from, to, limit)
	return slices.Clone(g.ranged), g.rangeErr
}

func (g *fakeGit) RangeStat(_ context.Context, dir, from, to string) ([]domain.FileStat, error) {
	g.statArgs = fmt.Sprintf("%s %s %s", dir, from, to)
	return g.stat, nil
}

// IsAncestor calls every branch rewritten.
func (g *fakeGit) IsAncestor(context.Context, string, string, string) (bool, error) {
	return false, nil
}

func (g *fakeGit) Count(_ context.Context, _, from, to string) (int, error) {
	n, ok := g.counts[from+".."+to]
	if !ok {
		return 0, errors.New("no count")
	}
	return n, nil
}

// Root answers the worktree root for any folder below it.
func (g *fakeGit) Root(_ context.Context, dir string) (string, error) {
	if g.rootErr != nil {
		return "", g.rootErr
	}
	if len(dir) >= len(root) && dir[:len(root)] == root {
		return root, nil
	}
	return dir, nil
}

func (g *fakeGit) Source(context.Context, string) (evidence.SourceState, error) {
	if g.err != nil {
		return evidence.SourceState{}, g.err
	}
	return g.source, nil
}

func (g *fakeGit) Log(_ context.Context, dir, base string, limit int) ([]history.Commit, error) {
	g.logged = fmt.Sprintf("%s %s %d", dir, base, limit)
	return g.commits, g.err
}

func (g *fakeGit) DiffStat(_ context.Context, dir, base string) (domain.Files, error) {
	g.diffed = dir + " " + base
	return g.files, g.err
}

type fakeCheckouts map[string]evidence.Checkout

func (f fakeCheckouts) Get(id string) (evidence.Checkout, bool) {
	c, ok := f[id]
	return c, ok
}

type fakeRuns []evidence.Run

func (r *fakeRuns) Latest(string, int) []evidence.Run { return *r }

// fakeVerdicts calls the newest commit ready.
type fakeVerdicts struct{}

func (fakeVerdicts) Fill(_ context.Context, _ string, commits []history.Commit) {
	if len(commits) > 0 {
		ready := verdict.Ready
		commits[0].Verdict = &ready
	}
}

type fakeStore struct {
	reports map[string]domain.Report
	saved   []domain.Report
	saveErr error
	loadErr error
}

func (s *fakeStore) SaveReport(id string, r domain.Report) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	s.reports[id] = r
	s.saved = append(s.saved, r)
	return nil
}

func (s *fakeStore) ReportIDs() ([]string, error) {
	var ids []string
	for id := range s.reports {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids, nil
}

func (s *fakeStore) LoadReport(id string) (domain.Report, bool, error) {
	r, ok := s.reports[id]
	return r, ok, s.loadErr
}

type fakeEvents struct{ list []evidence.Event }

func (e *fakeEvents) Publish(ev evidence.Event) { e.list = append(e.list, ev) }

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }
