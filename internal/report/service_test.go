package report

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
)

const root = "/wt/feature"

var (
	id = evidence.CheckoutID(root)
	t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	headA = evidence.SourceState{Commit: "c1", Tree: "ta"}
	headB = evidence.SourceState{Commit: "c2", Tree: "tb"}
)

type harness struct {
	*Service
	git    *fakeGit
	store  *fakeStore
	events *fakeEvents
	clock  *fakeClock
	runs   *fakeRuns
	// checkouts is what the runtime knows, by checkout id.
	checkouts fakeCheckouts
}

// newHarness knows one checkout, on branch feature two commits ahead of
// main, whose last finished run was ready.
func newHarness() *harness {
	base, ahead, behind, run := "main", 2, 1, "r1"
	ready := evidence.Verdict{State: evidence.StateReady, Reasons: []evidence.Reason{}}
	h := &harness{
		git:    &fakeGit{source: headA},
		store:  &fakeStore{reports: map[string]Report{}},
		events: &fakeEvents{},
		clock:  &fakeClock{now: t0},
		runs:   &fakeRuns{},
	}
	h.checkouts = fakeCheckouts{id: {ID: id, Repo: "/repo", Path: root, Branch: "feature", Base: &base, Ahead: &ahead, Behind: &behind, Verdict: &ready, LastRunID: &run}}
	h.Service = New(Deps{Git: h.git, Checkouts: h.checkouts, Runs: h.runs, Verdicts: fakeVerdicts{}, Store: h.store, Clock: h.clock, Events: h.events})
	return h
}

func TestGetWithoutAReportIsADraft(t *testing.T) {
	h := newHarness()
	v, err := h.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if v.ID != id || v.CheckoutID != id || v.State != evidence.ReportStateDraft || v.Version != 0 || v.Summary != nil || v.SubmittedAt != nil {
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
	ready := evidence.StateReady
	at := t0.Add(-time.Hour)
	h.git.commits = []git.Commit{
		{SHA: "k2", Parents: []string{"k1"}, Message: "second", Author: "sora", At: at},
		{SHA: "k1", Parents: []string{"b"}, Message: "first", Author: "sora", At: at},
	}
	h.git.files = git.DiffStat{Changed: 3, Insertions: 10, Deletions: 2}
	*h.runs = fakeRuns{
		{Info: evidence.Info{ID: "r3", CheckoutID: id, Status: evidence.StatusRunning}},
		{
			Info: evidence.Info{ID: "r2", CheckoutID: id, Status: evidence.StatusFinished, Conflicts: []string{"a.txt"}},
			Tests: []evidence.Test{
				{Name: "unit", State: evidence.TestStateNewFailure},
				{Name: "lint", State: evidence.TestStateHealthy},
				{Name: "api", State: evidence.TestStateNewFailure},
			},
		},
		{Info: evidence.Info{ID: "r1", CheckoutID: id, Status: evidence.StatusFinished}, Tests: []evidence.Test{{Name: "old", State: evidence.TestStateNewFailure}}},
	}
	h.git.source = evidence.SourceState{Commit: "c1", Changes: "h", Tree: "td"}
	v, err := h.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	run := "r2"
	want := Facts{
		Branch: "feature", Base: "main", Head: "c1", Ahead: 2, Behind: 1,
		Commits: []Commit{
			{SHA: "k2", Message: "second", Author: "sora", At: at, Verdict: &ready},
			{SHA: "k1", Message: "first", Author: "sora", At: at},
		},
		Files:       git.DiffStat{Changed: 3, Insertions: 10, Deletions: 2},
		Uncommitted: true,
		Verdict:     &evidence.Verdict{State: evidence.StateReady, Reasons: []evidence.Reason{}},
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
	if _, err := h.Submit(context.Background(), id, "done", FormatMarkdown); err != nil {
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

func TestServiceSubmit(t *testing.T) {
	h := newHarness()
	ctx := context.Background()
	v, err := h.Submit(ctx, id, "what and why", FormatMarkdown)
	if err != nil {
		t.Fatal(err)
	}
	if v.State != evidence.ReportStateReview || v.Version != 1 || v.Summary == nil || v.Summary.Text != "what and why" || v.Summary.Stale || !v.SubmittedAt.Equal(t0) {
		t.Fatalf("view = %+v", v)
	}
	stored := h.store.reports[id]
	if stored.Summary == nil || stored.Summary.Source != headA || len(h.store.saved) != 1 {
		t.Fatalf("stored = %+v after %d saves; want the summary bound to the code", stored, len(h.store.saved))
	}
	want := []evidence.Event{{Type: evidence.ReportUpdated, At: t0, CheckoutID: id}}
	if !reflect.DeepEqual(h.events.list, want) {
		t.Fatalf("events = %+v, want %+v", h.events.list, want)
	}

	// The code moves on: the summary is stale, and a new one is version 2.
	h.git.source = headB
	if v, _ := h.Get(ctx, id); !v.Summary.Stale || v.State != evidence.ReportStateReview {
		t.Fatalf("after an edit: %+v, want a stale summary still in review", v)
	}
	if v, err := h.Submit(ctx, id, "again", FormatMarkdown); err != nil || v.Version != 2 || v.Summary.Stale {
		t.Fatalf("second submit = %+v, %v", v, err)
	}
}

func TestSubmitRefusals(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		text    string
		format  Format
		break_  func(h *harness)
		wantErr error
	}{
		{name: "an empty summary", id: id, text: " \n", wantErr: ErrInvalid},
		{name: "an unknown format", id: id, text: "s", format: "pdf", wantErr: ErrInvalid},
		{name: "a worktree the runtime does not know", id: evidence.CheckoutID("/wt/other"), text: "s", wantErr: ErrNotTested},
		{name: "a known worktree that never ran", id: id, text: "s", break_: func(h *harness) {
			c := h.checkouts[id]
			c.LastRunID = nil
			h.checkouts[id] = c
		}, wantErr: ErrNotTested},
		{name: "changes not committed", id: id, text: "s", break_: func(h *harness) { h.git.source = evidence.SourceState{Commit: "c1", Changes: "h", Tree: "td"} }, wantErr: ErrUncommitted},
		{name: "a worktree that cannot be read", id: id, text: "s", break_: func(h *harness) { h.git.err = errBroken }, wantErr: errBroken},
		{name: "a report that cannot be saved", id: id, text: "s", break_: func(h *harness) { h.store.saveErr = errBroken }, wantErr: errBroken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness()
			if tt.break_ != nil {
				tt.break_(h)
			}
			format := tt.format
			if format == "" {
				format = FormatMarkdown
			}
			if _, err := h.Submit(context.Background(), tt.id, tt.text, format); !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if len(h.events.list) != 0 {
				t.Fatalf("events = %+v, want none", h.events.list)
			}
			// A change that was not saved is not remembered either.
			h.store.saveErr, h.git.err = nil, nil
			if v, err := h.Get(context.Background(), id); err != nil || v.Version != 0 {
				t.Fatalf("after the refusal: %+v, %v; want the report untouched", v, err)
			}
		})
	}
}

func TestServiceRef(t *testing.T) {
	h := newHarness()
	asked := 0
	now := func() evidence.SourceState {
		asked++
		return headA
	}
	if ref, _ := h.Ref(id, now); ref != nil || asked != 0 {
		t.Fatalf("Ref without a report = %+v after reading the worktree %d times; want nil and no read", ref, asked)
	}
	if _, err := h.Submit(context.Background(), id, "done", FormatMarkdown); err != nil {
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
	h.store.reports[id] = Report{Version: 3, Summary: &Summary{Text: "s", At: t0, Source: headA}, SubmittedAt: t0, UpdatedAt: t0}
	v, err := h.Get(context.Background(), id)
	if err != nil || v.Version != 3 || v.State != evidence.ReportStateReview {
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
	commits []git.Commit
	files   git.DiffStat
	logged  string
	diffed  string
}

func (g *fakeGit) Source(context.Context, string) (evidence.SourceState, error) {
	if g.err != nil {
		return evidence.SourceState{}, g.err
	}
	return g.source, nil
}

func (g *fakeGit) Log(_ context.Context, dir, base string, limit int) ([]git.Commit, error) {
	g.logged = fmt.Sprintf("%s %s %d", dir, base, limit)
	return g.commits, g.err
}

func (g *fakeGit) DiffStat(_ context.Context, dir, base string) (git.DiffStat, error) {
	g.diffed = dir + " " + base
	return g.files, g.err
}

type fakeCheckouts map[string]evidence.Checkout

func (f fakeCheckouts) Get(id string) (evidence.Checkout, bool) {
	c, ok := f[id]
	return c, ok
}

func (f fakeCheckouts) Locate(id string) (evidence.Checkout, bool) { return f.Get(id) }

func (f fakeCheckouts) GetWith(id string, _ readSource) (evidence.Checkout, bool) {
	return f.Get(id)
}

type fakeRuns []evidence.Run

func (r *fakeRuns) Latest(string, int) []evidence.Run { return *r }

// fakeVerdicts calls the newest commit ready.
type fakeVerdicts struct{}

func (fakeVerdicts) Fill(_ context.Context, _ string, commits []git.Commit) {
	if len(commits) > 0 {
		ready := evidence.StateReady
		commits[0].Verdict = &ready
	}
}

type fakeStore struct {
	reports map[string]Report
	saved   []Report
	saveErr error
	loadErr error
}

func (s *fakeStore) SaveReport(id string, r Report) error {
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

func (s *fakeStore) LoadReport(id string) (Report, bool, error) {
	r, ok := s.reports[id]
	return r, ok, s.loadErr
}

type fakeEvents struct{ list []evidence.Event }

func (e *fakeEvents) Publish(ev evidence.Event) { e.list = append(e.list, ev) }

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func TestMergedReportKeepsSubmittedContext(t *testing.T) {
	h := newHarness()
	h.git.commits = []git.Commit{{SHA: "c1", Message: "original change"}}
	v, err := h.Submit(t.Context(), id, "<p>Why this matters</p>", FormatHTML)
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.Change(t.Context(), id, func(r Report, now evidence.SourceState, at time.Time) (Report, error) {
		return Landed(r, evidence.Delivery{State: evidence.DeliveryStateMerged, Version: r.Version, Head: now.Commit, Into: "main"}, at), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	h.git.commits = nil
	h.git.source = headB
	got, err := New(h.deps).Get(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != evidence.ReportStateMerged || got.Summary == nil || got.Summary.Stale || !reflect.DeepEqual(got.Facts, v.Facts) {
		t.Fatalf("lost submitted context: %+v", got)
	}

	delete(h.checkouts, id)
	archived, err := New(h.deps).Get(t.Context(), id)
	if err != nil || !reflect.DeepEqual(archived, got) {
		t.Fatalf("archive unavailable: %+v %v", archived, err)
	}
}
