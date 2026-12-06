package record

import (
	"context"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/app/baseline"
	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/ident"
)

// The merge manager's run happens in its own worktree but belongs to the
// checkout it delivers, and is compared with the branch it merges into
// (decision 0015).
func TestMergeRunBelongsToTheDeliveringCheckout(t *testing.T) {
	h := newHarness(t)
	h.worktree.states = []sourceState{{commit: "c1", tree: "merged"}, {commit: "c1", tree: "merged"}}
	repoBase := baseline.Ref{Repo: "/main", Branch: "main", Commit: "m1", Tree: "main-tree"}
	into := baseline.Ref{Repo: "/main", Branch: "release", Commit: "r1", Tree: "release-tree"}
	base := &fakeBaseline{ref: repoBase, status: runner.Passed}
	h.service.Base = base
	ctx := context.Background()
	delivering := ident.Checkout("/wt/feature")

	queued, err := h.service.Queue(ctx, Request{Dir: root, Checkout: delivering, Purpose: evidence.PurposeMerge})
	if err != nil {
		t.Fatalf("Queue: %v", err)
	}
	if queued.CheckoutID != delivering || queued.Purpose != evidence.PurposeMerge || queued.Worktree != root {
		t.Fatalf("queued run = %+v, want the delivering checkout's merge run in %s", queued.Info, root)
	}
	run, err := h.service.ExecuteOn(ctx, queued, nil, &into)
	if err != nil {
		t.Fatalf("ExecuteOn: %v", err)
	}
	if run.CheckoutID != delivering || run.Purpose != evidence.PurposeMerge || run.Status != evidence.Finished {
		t.Fatalf("run = %+v", run.Info)
	}
	if want := (&evidence.BaseRef{Branch: "release", Commit: "r1"}); !reflect.DeepEqual(run.Base, want) {
		t.Fatalf("base = %+v, want %+v", run.Base, want)
	}
	// unit fails here and is compared with release, not with main.
	if len(base.calls) != 1 || !reflect.DeepEqual(base.merged, []baseline.Ref{into}) {
		t.Fatalf("base runs %d, merged against %+v; want one comparison with %+v", len(base.calls), base.merged, into)
	}
	for _, e := range h.events.list {
		if e.CheckoutID != delivering {
			t.Fatalf("event %+v is not the delivering checkout's", e)
		}
	}

	// A run of the worktree itself is as before.
	h2 := newHarness(t)
	plain, err := h2.service.Queue(ctx, Request{Dir: root})
	if err != nil || plain.CheckoutID != ident.Checkout(root) || plain.Purpose != "" {
		t.Fatalf("plain run = %+v, %v", plain.Info, err)
	}
}
