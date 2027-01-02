package report

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/evidence"
)

// readingCheckouts reads the code as the registry does for a verdict, with
// something happening before or after that read.
type readingCheckouts struct {
	fakeCheckouts
	before, after func()
}

func (f readingCheckouts) GetWith(id string, source readSource) (evidence.Checkout, bool) {
	f.before()
	_, _ = source(context.Background(), root)
	f.after()
	return f.Get(id)
}

// Get shows one read of the code, which must not be older than the report,
// and must not be a read that failed.
func TestGetSharesTheSource(t *testing.T) {
	nothing := func() {}
	tests := []struct {
		name          string
		before, after func(h *harness)
		wantHead      string
	}{
		{name: "one read is shared", after: func(h *harness) { h.git.source = headB }, wantHead: "c1"},
		{
			name:     "a failed read is tried again",
			before:   func(h *harness) { h.git.err = errors.New("timed out") },
			after:    func(h *harness) { h.git.err = nil },
			wantHead: "c1",
		},
		{
			name: "a summary submitted meanwhile is not called stale",
			after: func(h *harness) {
				h.git.source = headB
				// The submit finds the checkout without this hook.
				h.deps.Checkouts = h.checkouts
				if _, err := h.Submit(context.Background(), id, "second", FormatMarkdown); err != nil {
					t.Error(err)
				}
			},
			wantHead: "c1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness()
			if _, err := h.Submit(context.Background(), id, "first", FormatMarkdown); err != nil {
				t.Fatal(err)
			}
			hook := func(f func(*harness)) func() {
				if f == nil {
					return nothing
				}
				return func() { f(h) }
			}
			h.deps.Checkouts = readingCheckouts{fakeCheckouts: h.checkouts, before: hook(tt.before), after: hook(tt.after)}
			v, err := h.Get(context.Background(), id)
			if err != nil {
				t.Fatal(err)
			}
			if v.Facts.Head != tt.wantHead || v.Summary.Stale {
				t.Fatalf("head %q, stale %v; want %q, not stale", v.Facts.Head, v.Summary.Stale, tt.wantHead)
			}
		})
	}
}

// Merges are decided on what Stored returns, so it reads the code each time.
func TestStoredReadsTheSourceAfresh(t *testing.T) {
	h := newHarness()
	for _, want := range []evidence.SourceState{headA, headB} {
		h.git.source = want
		if _, now, err := h.Stored(context.Background(), id); err != nil || now != want {
			t.Fatalf("Stored read %+v, %v; want %+v", now, err, want)
		}
	}
	if _, _, err := h.Stored(context.Background(), "bbbbbbbbbbbb"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Stored of an unknown checkout: error = %v, want ErrNotFound", err)
	}
}

// countingGit counts how often the worktree's code is read.
type countingGit struct {
	*fakeGit
	sources int
}

func (g *countingGit) Source(ctx context.Context, dir string) (evidence.SourceState, error) {
	g.sources++
	return g.fakeGit.Source(ctx, dir)
}

// registryCheckouts reads the code where the registry does: Get for the
// verdict and the report, GetWith through the caller's read, Locate never.
type registryCheckouts struct {
	fakeCheckouts
	git Git
}

func (f registryCheckouts) Get(id string) (evidence.Checkout, bool) {
	return f.GetWith(id, f.git.Source)
}

func (f registryCheckouts) GetWith(id string, source readSource) (evidence.Checkout, bool) {
	c, ok := f.fakeCheckouts.Get(id)
	if ok {
		_, _ = source(context.Background(), c.Path)
	}
	return c, ok
}

func countingHarness() (*harness, *countingGit) {
	h := newHarness()
	counted := &countingGit{fakeGit: h.git}
	h.deps.Git = counted
	h.deps.Checkouts = registryCheckouts{fakeCheckouts: h.checkouts, git: counted}
	return h, counted
}

// A summary is bound to one read of the code: the verdict it shows and the
// source it is written on are the same.
func TestSubmitReadsTheSourceOnce(t *testing.T) {
	h, git := countingHarness()
	v, err := h.Submit(context.Background(), id, "done", FormatMarkdown)
	if err != nil || v.Version != 1 || v.Facts.Head != headA.Commit {
		t.Fatalf("Submit = %+v, %v", v, err)
	}
	if git.sources != 1 {
		t.Fatalf("a submit read the code %d times, want 1", git.sources)
	}
}

// A delivery is moved through Change, on one read of the code, and through
// Record, which reads none; neither builds the checkout's state for a view.
func TestChangeAndRecordReadNoMoreThanTheyUse(t *testing.T) {
	ctx := context.Background()
	h, git := countingHarness()
	submit(t, h)
	git.sources, h.git.logged, h.git.diffed = 0, "", ""

	queued, err := h.Change(ctx, id, func(r Report, now evidence.SourceState, at time.Time) (Report, error) {
		return RequestDelivery(r, 1, "", now, evidence.Delivery{State: evidence.DeliveryStateQueued, How: evidence.HowMerge, Into: "main"}, at)
	})
	if err != nil || queued.Delivery == nil || queued.Delivery.Head != headA.Commit {
		t.Fatalf("Change = %+v, %v", queued, err)
	}
	if git.sources != 1 {
		t.Fatalf("a change read the code %d times, want 1", git.sources)
	}

	moved, err := h.Record(id, func(r Report, at time.Time) (Report, error) {
		d := *r.Delivery
		d.State = evidence.DeliveryStateMerging
		return SetDelivery(r, d, at), nil
	})
	if err != nil || moved.Delivery.State != evidence.DeliveryStateMerging || h.store.reports[id].Delivery.State != evidence.DeliveryStateMerging {
		t.Fatalf("Record = %+v, %v", moved, err)
	}
	if git.sources != 1 {
		t.Fatalf("a record read the code: %d reads, want still 1", git.sources)
	}
	if h.git.logged != "" || h.git.diffed != "" {
		t.Fatalf("storing a delivery read the log %q and the diff %q", h.git.logged, h.git.diffed)
	}
	if want := []evidence.Event{{Type: evidence.ReportUpdated, At: t0, CheckoutID: id}, {Type: evidence.ReportUpdated, At: t0, CheckoutID: id}}; !reflect.DeepEqual(h.events.list, want) {
		t.Fatalf("events = %+v, want one report.updated each", h.events.list)
	}
	if _, err := h.Record("not-an-id", func(r Report, _ time.Time) (Report, error) { return r, nil }); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Record of a bad ID: %v, want ErrNotFound", err)
	}
}
