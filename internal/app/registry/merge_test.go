package registry

import (
	"context"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/verdict"
)

// mergeRun is the merge manager's run for a checkout: it carries the
// checkout's ID but ran in the merge worktree, on merged code.
func mergeRun(id, checkout string) evidence.Run {
	r := run(id, checkout, "/home/state/merge/r1", evidence.Finished, t0.Add(2*time.Hour))
	r.Purpose = evidence.PurposeMerge
	r.Verdict = evidence.Verdict{State: verdict.Blocked, Reasons: []verdict.Reason{verdict.NewFailures}}
	return r
}

// A merge run is evidence for the delivery, never the checkout's last run
// or verdict (decision 0015).
func TestMergeRunsAreNotTheCheckoutsRuns(t *testing.T) {
	ctx := context.Background()
	own := run("r1", "aaaaaaaaaaaa", "/wt/a", evidence.Finished, t0)
	check := func(t *testing.T, r *Registry) {
		t.Helper()
		got, ok := r.Get("aaaaaaaaaaaa")
		if !ok {
			t.Fatal("checkout unknown")
		}
		if got.Path != "/wt/a" || *got.LastRunID != "r1" || got.Verdict == nil || got.Verdict.State != verdict.Ready {
			t.Fatalf("checkout = %+v (last run %s), want its own run r1, path and ready verdict", got, *got.LastRunID)
		}
		if n := len(r.List()); n != 1 {
			t.Fatalf("%d checkouts listed, want the one", n)
		}
	}

	t.Run("noted", func(t *testing.T) {
		r := New(&fakeGit{branches: map[string]string{"/wt/a": "feature"}}, &fakeStore{}, fakeClock{})
		r.Note(ctx, own)
		r.Note(ctx, mergeRun("r2", "aaaaaaaaaaaa"))
		check(t, r)
	})
	t.Run("loaded", func(t *testing.T) {
		r := New(&fakeGit{branches: map[string]string{"/wt/a": "feature"}}, &fakeStore{}, fakeClock{})
		r.Load(ctx, []evidence.Run{mergeRun("r2", "aaaaaaaaaaaa"), own})
		check(t, r)
	})
	t.Run("a checkout known only by a merge run is not made up", func(t *testing.T) {
		r := New(&fakeGit{}, &fakeStore{}, fakeClock{})
		r.Load(ctx, []evidence.Run{mergeRun("r2", "bbbbbbbbbbbb")})
		r.Note(ctx, mergeRun("r3", "bbbbbbbbbbbb"))
		if _, ok := r.Get("bbbbbbbbbbbb"); ok {
			t.Fatal("a merge run made a checkout known")
		}
	})
}

// A checkout carries the delivery that stands for its code now.
func TestCheckoutCarriesItsDelivery(t *testing.T) {
	r := New(&fakeGit{branches: map[string]string{"/wt/a": "feature"}}, &fakeStore{}, fakeClock{})
	r.Note(context.Background(), run("r1", "aaaaaaaaaaaa", "/wt/a", evidence.Finished, t0))
	if got, _ := r.Get("aaaaaaaaaaaa"); got.Delivery != nil {
		t.Fatalf("delivery without reports = %+v, want none", got.Delivery)
	}
	r.UseReports(fakeReports{"aaaaaaaaaaaa": true})
	got, _ := r.Get("aaaaaaaaaaaa")
	if got.Delivery == nil || got.Delivery.State != evidence.DeliveryMerged || got.Delivery.Into != "main" {
		t.Fatalf("delivery = %+v, want the report's", got.Delivery)
	}
	if list := r.List(); list[0].Delivery == nil || list[0].Delivery.State != evidence.DeliveryMerged {
		t.Fatalf("listed delivery = %+v", list[0].Delivery)
	}
}
