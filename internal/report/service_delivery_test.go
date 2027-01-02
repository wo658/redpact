package report

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/evidence"
)

// submit submits version 1 of the harness's checkout on headA.
func submit(t *testing.T, h *harness) {
	t.Helper()
	if _, err := h.Submit(context.Background(), id, "done", FormatMarkdown); err != nil {
		t.Fatal(err)
	}
	h.events.list = nil
}

func TestChangeStoresADelivery(t *testing.T) {
	h := newHarness()
	submit(t, h)
	ctx := context.Background()
	ask := evidence.Delivery{State: evidence.DeliveryStateQueued, How: evidence.HowMerge, Into: "main"}
	queue := func(r Report, now evidence.SourceState, at time.Time) (Report, error) {
		return RequestDelivery(r, 1, "", now, ask, at)
	}

	stored, err := h.Change(ctx, id, queue)
	if err != nil {
		t.Fatal(err)
	}
	want := evidence.Delivery{State: evidence.DeliveryStateQueued, How: evidence.HowMerge, Into: "main", Head: headA.Commit, Conflicts: []string{}, Version: 1, At: t0}
	if stored.Delivery == nil || !reflect.DeepEqual(stored.Delivery.Whole(), want) {
		t.Fatalf("stored delivery %+v, want %+v", stored.Delivery, want)
	}
	if v, err := h.Get(ctx, id); err != nil || v.State != evidence.ReportStateMerging || !reflect.DeepEqual(v.Delivery, want) {
		t.Fatalf("view: state %q, delivery %+v, %v; want merging and %+v", v.State, v.Delivery, err, want)
	}
	if got := h.store.reports[id].Delivery; got == nil || got.State != evidence.DeliveryStateQueued {
		t.Fatalf("stored delivery = %+v", got)
	}
	if wantEvents := []evidence.Event{{Type: evidence.ReportUpdated, At: t0, CheckoutID: id}}; !reflect.DeepEqual(h.events.list, wantEvents) {
		t.Fatalf("events = %+v, want %+v", h.events.list, wantEvents)
	}
	if stored, now, err := h.Stored(ctx, id); err != nil || stored.Delivery == nil || stored.Delivery.State != evidence.DeliveryStateQueued || now != headA {
		t.Fatalf("Stored = %+v, %+v, %v", stored, now, err)
	}

	// A refusal comes back as it is and changes nothing.
	saves := len(h.store.saved)
	if _, err := h.Change(ctx, id, queue); !errors.Is(err, ErrDelivering) {
		t.Fatalf("second request: %v, want ErrDelivering", err)
	}
	if len(h.store.saved) != saves || len(h.events.list) != 1 {
		t.Fatalf("a refused change was saved or announced")
	}
	if _, err := h.Change(ctx, evidence.CheckoutID("/wt/unknown"), queue); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown checkout: %v, want ErrNotFound", err)
	}

	// A view shows the delivery only while it stands for the code.
	failed := func(r Report, _ evidence.SourceState, at time.Time) (Report, error) {
		d := *r.Delivery
		d.State, d.Reason = evidence.DeliveryStateFailed, evidence.DeliveryReasonTestsFailed
		return SetDelivery(r, d, at), nil
	}
	if _, err := h.Change(ctx, id, failed); err != nil {
		t.Fatal(err)
	}
	if v, err := h.Get(ctx, id); err != nil || v.State != evidence.ReportStateMergeFailed || v.Delivery.Reason != evidence.DeliveryReasonTestsFailed {
		t.Fatalf("failed: %+v, %v", v, err)
	}
	h.git.source = headB
	if v, _ := h.Get(ctx, id); v.State != evidence.ReportStateReview || v.Delivery.State != evidence.DeliveryStateNone {
		t.Fatalf("on other code: state %q, delivery %+v; want review and none", v.State, v.Delivery)
	}
}

func TestRefCarriesTheStandingDelivery(t *testing.T) {
	h := newHarness()
	now := func() evidence.SourceState { return headA }
	if ref, d := h.Ref(id, now); ref != nil || d.State != evidence.DeliveryStateNone || d.Conflicts == nil {
		t.Fatalf("Ref without a report = %+v, %+v", ref, d)
	}
	submit(t, h)
	_, err := h.Change(context.Background(), id, func(r Report, _ evidence.SourceState, at time.Time) (Report, error) {
		return SetDelivery(r, evidence.Delivery{State: evidence.DeliveryStateFailed, Reason: evidence.DeliveryReasonTargetDirty, Into: "main", Head: headA.Commit, Version: 1}, at), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ref, d := h.Ref(id, now)
	if ref == nil || ref.State != "merge_failed" || d.State != evidence.DeliveryStateFailed || d.Reason != evidence.DeliveryReasonTargetDirty {
		t.Fatalf("Ref = %+v, %+v", ref, d)
	}
	ref, d = h.Ref(id, func() evidence.SourceState { return headB })
	if ref == nil || ref.State != "review" || d.State != evidence.DeliveryStateNone {
		t.Fatalf("Ref on other code = %+v, %+v", ref, d)
	}
}

func TestRefCarriesTheDeliveryOfWorkWithoutAReport(t *testing.T) {
	h := newHarness()
	h.store.reports[id] = Report{Delivery: &evidence.Delivery{State: evidence.DeliveryStateMerging, Into: "main", Head: headA.Commit}}
	ref, d := h.Ref(id, func() evidence.SourceState { return headA })
	if ref != nil || d.State != evidence.DeliveryStateMerging {
		t.Fatalf("Ref = %+v, %+v; want no report and the merging delivery", ref, d)
	}
}

// The merge manager's run carries the checkout's ID, but the facts are
// about the checkout's own code.
func TestFactsLeaveOutMergeRuns(t *testing.T) {
	h := newHarness()
	merge := evidence.Run{Info: evidence.Info{ID: "merge-run", Status: evidence.StatusFinished, Purpose: evidence.PurposeMerge, Conflicts: []string{"x"}}}
	own := evidence.Run{Info: evidence.Info{ID: "own-run", Status: evidence.StatusFinished}}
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
	other := evidence.CheckoutID("/wt/other")
	h.store.reports[id] = Report{Version: 1, Delivery: &evidence.Delivery{State: evidence.DeliveryStateResolving}}
	h.store.reports[other] = Report{Version: 1, Delivery: &evidence.Delivery{State: evidence.DeliveryStateMerged}}
	h.store.reports[evidence.CheckoutID("/wt/plain")] = Report{Version: 1}
	got, err := h.Delivering()
	if err != nil || !reflect.DeepEqual(got, []string{id}) {
		t.Fatalf("Delivering = %v, %v; want %v", got, err, []string{id})
	}
}
