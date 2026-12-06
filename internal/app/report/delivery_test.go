package report

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/ident"
	domain "github.com/wo658/redpact/internal/domain/report"
)

// submit submits version 1 of the harness's checkout on codeA.
func submit(t *testing.T, h *harness) {
	t.Helper()
	if _, err := h.Submit(context.Background(), root, "done", domain.Markdown); err != nil {
		t.Fatal(err)
	}
	h.events.list = nil
}

func TestChangeStoresADelivery(t *testing.T) {
	h := newHarness()
	submit(t, h)
	ctx := context.Background()
	ask := evidence.Delivery{State: evidence.DeliveryQueued, How: evidence.HowMerge, Into: "main"}
	queue := func(r domain.Report, now evidence.SourceState, at time.Time) (domain.Report, error) {
		return domain.RequestDelivery(r, 1, now, ask, at)
	}

	v, err := h.Change(ctx, id, queue)
	if err != nil {
		t.Fatal(err)
	}
	want := evidence.Delivery{State: evidence.DeliveryQueued, How: evidence.HowMerge, Into: "main", Head: codeA.Commit, Conflicts: []string{}, Version: 1, At: t0}
	if v.State != domain.StateMerging || !reflect.DeepEqual(v.Delivery, want) {
		t.Fatalf("view: state %q, delivery %+v; want merging and %+v", v.State, v.Delivery, want)
	}
	if got := h.store.reports[id].Delivery; got == nil || got.State != evidence.DeliveryQueued {
		t.Fatalf("stored delivery = %+v", got)
	}
	if wantEvents := []evidence.Event{{Type: evidence.ReportUpdated, At: t0, ReportID: id, CheckoutID: id}}; !reflect.DeepEqual(h.events.list, wantEvents) {
		t.Fatalf("events = %+v, want %+v", h.events.list, wantEvents)
	}
	if stored, now, err := h.Stored(ctx, id); err != nil || stored.Delivery == nil || stored.Delivery.State != evidence.DeliveryQueued || now != codeA {
		t.Fatalf("Stored = %+v, %+v, %v", stored, now, err)
	}

	// A refusal comes back as it is and changes nothing.
	saves := len(h.store.saved)
	if _, err := h.Change(ctx, id, queue); !errors.Is(err, domain.ErrDelivering) {
		t.Fatalf("second request: %v, want ErrDelivering", err)
	}
	if len(h.store.saved) != saves || len(h.events.list) != 1 {
		t.Fatalf("a refused change was saved or announced")
	}
	if _, err := h.Change(ctx, ident.Checkout("/wt/unknown"), queue); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown checkout: %v, want ErrNotFound", err)
	}

	// A view shows the delivery only while it stands for the code.
	failed := func(r domain.Report, _ evidence.SourceState, at time.Time) (domain.Report, error) {
		d := *r.Delivery
		d.State, d.Reason = evidence.DeliveryFailed, evidence.ReasonTestsFailed
		return domain.SetDelivery(r, d, at), nil
	}
	if v, err := h.Change(ctx, id, failed); err != nil || v.State != domain.StateMergeFailed || v.Delivery.Reason != evidence.ReasonTestsFailed {
		t.Fatalf("failed: %+v, %v", v, err)
	}
	h.git.source = codeB
	if v, _ := h.Get(ctx, id); v.State != domain.Review || v.Delivery.State != evidence.NotDelivered {
		t.Fatalf("on other code: state %q, delivery %+v; want review and none", v.State, v.Delivery)
	}
}

func TestRefCarriesTheStandingDelivery(t *testing.T) {
	h := newHarness()
	now := func() evidence.SourceState { return codeA }
	if ref, d := h.Ref(id, now); ref != nil || d.State != evidence.NotDelivered || d.Conflicts == nil {
		t.Fatalf("Ref without a report = %+v, %+v", ref, d)
	}
	submit(t, h)
	_, err := h.Change(context.Background(), id, func(r domain.Report, _ evidence.SourceState, at time.Time) (domain.Report, error) {
		return domain.SetDelivery(r, evidence.Delivery{State: evidence.DeliveryFailed, Reason: evidence.ReasonTargetDirty, Into: "main", Head: codeA.Commit, Version: 1}, at), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ref, d := h.Ref(id, now)
	if ref == nil || ref.State != "merge_failed" || d.State != evidence.DeliveryFailed || d.Reason != evidence.ReasonTargetDirty {
		t.Fatalf("Ref = %+v, %+v", ref, d)
	}
	ref, d = h.Ref(id, func() evidence.SourceState { return codeB })
	if ref == nil || ref.State != "review" || d.State != evidence.NotDelivered {
		t.Fatalf("Ref on other code = %+v, %+v", ref, d)
	}
}

// The merge manager's run carries the checkout's ID, but the facts are
// about the checkout's own code (decision 0015).
func TestFactsLeaveOutMergeRuns(t *testing.T) {
	h := newHarness()
	merge := evidence.Run{Info: evidence.Info{ID: "merge-run", Status: evidence.Finished, Purpose: evidence.PurposeMerge, Conflicts: []string{"x"}}}
	own := evidence.Run{Info: evidence.Info{ID: "own-run", Status: evidence.Finished}}
	*h.runs = fakeRuns{merge, own}
	v, err := h.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if v.Facts.RunID == nil || *v.Facts.RunID != "own-run" || len(v.Facts.Conflicts) != 0 {
		t.Fatalf("facts: run %v, conflicts %v; want the checkout's own run", v.Facts.RunID, v.Facts.Conflicts)
	}
}

func TestDelivering(t *testing.T) {
	h := newHarness()
	other := ident.Checkout("/wt/other")
	h.store.reports[id] = domain.Report{Version: 1, Delivery: &evidence.Delivery{State: evidence.DeliveryResolving}}
	h.store.reports[other] = domain.Report{Version: 1, Delivery: &evidence.Delivery{State: evidence.DeliveryMerged}}
	h.store.reports[ident.Checkout("/wt/plain")] = domain.Report{Version: 1}
	got, err := h.Delivering()
	if err != nil || !reflect.DeepEqual(got, []string{id}) {
		t.Fatalf("Delivering = %v, %v; want %v", got, err, []string{id})
	}
}
