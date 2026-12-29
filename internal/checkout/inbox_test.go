package checkout

import (
	"slices"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

func verdictWith(s evidence.State, reasons ...evidence.Reason) *evidence.Verdict {
	return &evidence.Verdict{State: s, Reasons: reasons}
}

func report(state evidence.ReportState) *evidence.ReportRef {
	return &evidence.ReportRef{ID: "r", State: state}
}

func delivery(state evidence.DeliveryState) evidence.Delivery {
	return evidence.Delivery{State: state}
}

func TestClassify(t *testing.T) {
	failed := &evidence.Run{
		Info: evidence.Info{Status: evidence.StatusFinished, Conflicts: []string{"build.gradle.kts"}},
		Tests: []evidence.Test{
			{Name: "unit", State: evidence.TestStateNewFailure},
			{Name: "api", State: evidence.TestStateNewFailure},
			{Name: "lint", State: evidence.TestStateBrokenOnBase},
			{Name: "e2e", State: evidence.TestStateHealthy},
		},
	}
	running := &evidence.Run{
		Info:  evidence.Info{ID: "run2", Status: evidence.StatusRunning},
		Tests: []evidence.Test{{Name: "unit", Status: evidence.StatusFinished, Result: "passed"}, {Name: "api", Status: evidence.StatusRunning}},
	}
	tests := []struct {
		name    string
		item    Item
		last    *evidence.Run
		full    *evidence.Run
		group   Group
		reasons []Kind
	}{
		{
			name:    "a run under way",
			item:    Item{Verdict: verdictWith(evidence.StateReady), Report: report("review")},
			last:    running,
			group:   GroupInProgress,
			reasons: []Kind{KindRunning},
		},
		{
			name:    "queued",
			item:    Item{QueuePosition: ptr(2)},
			group:   GroupInProgress,
			reasons: []Kind{KindQueued},
		},
		{
			name:    "merging",
			item:    Item{Delivery: delivery(evidence.DeliveryStateMerging), Report: report("merging")},
			group:   GroupInProgress,
			reasons: []Kind{KindDelivering},
		},
		{
			name:    "merged",
			item:    Item{Delivery: delivery(evidence.DeliveryStateMerged), Report: report("merged")},
			group:   GroupDone,
			reasons: []Kind{KindMerged},
		},
		{
			name:    "pushing for a pull request",
			item:    Item{Delivery: delivery(evidence.DeliveryStatePushing), Verdict: verdictWith(evidence.StateReady), Report: report("pushing")},
			group:   GroupInProgress,
			reasons: []Kind{KindDelivering},
		},
		{
			// An open pull request is as far as Redpact takes the work:
			// what is left is for people on GitHub.
			name:    "pull request open",
			item:    Item{Delivery: evidence.Delivery{State: evidence.DeliveryStatePROpen, URL: "https://github.com/acme/shop/pull/1"}, Verdict: verdictWith(evidence.StateReady), Report: report("pr_open")},
			group:   GroupDone,
			reasons: []Kind{KindPROpen},
		},
		{
			name:    "merge conflict",
			item:    Item{Delivery: evidence.Delivery{State: evidence.DeliveryStateConflict, Conflicts: []string{"a.go"}}},
			group:   GroupBlocked,
			reasons: []Kind{KindDeliveryFailed},
		},
		{
			name:    "new failures and a conflict",
			item:    Item{Verdict: verdictWith(evidence.StateBlocked, evidence.ReasonNewFailures, evidence.ReasonConflict), Report: report("review")},
			full:    failed,
			group:   GroupBlocked,
			reasons: []Kind{KindNewFailures, KindConflict, KindBaseFailures},
		},
		{
			name:    "flaky",
			item:    Item{Verdict: verdictWith(evidence.StateUnverified, evidence.ReasonFlaky)},
			group:   GroupBlocked,
			reasons: []Kind{Kind(evidence.ReasonFlaky)},
		},
		{
			name:    "ready for review",
			item:    Item{Verdict: verdictWith(evidence.StateReady), Report: report("review"), Uncommitted: &Uncommitted{Files: 2}},
			group:   GroupNeedsYou,
			reasons: []Kind{KindReview, KindUncommitted},
		},
		{
			name:    "in review while the base moved",
			item:    Item{Verdict: verdictWith(evidence.StateStale, evidence.ReasonBaseMoved), Report: report("review"), Behind: ptr(3)},
			group:   GroupNeedsYou,
			reasons: []Kind{KindReview, KindBaseMoved},
		},
		{
			name:    "Redpact asked for changes",
			item:    Item{Verdict: verdictWith(evidence.StateReady), Report: &evidence.ReportRef{ID: "r", State: "draft", OpenRequests: 2}},
			group:   GroupInProgress,
			reasons: []Kind{KindChangesRequested},
		},
		{
			name: "new failed cases in a test that also fails on base",
			item: Item{Verdict: verdictWith(evidence.StateReady), Report: report("review")},
			full: &evidence.Run{Info: evidence.Info{Status: evidence.StatusFinished}, Tests: []evidence.Test{
				{Name: "unit", State: evidence.TestStateBrokenOnBase, NewFailures: 2, BaseFailures: 1},
			}},
			group:   GroupNeedsYou,
			reasons: []Kind{KindReview, KindNewFailures, KindBaseFailures},
		},
		{
			name:    "ready without a report",
			item:    Item{Verdict: verdictWith(evidence.StateReady)},
			group:   GroupInProgress,
			reasons: []Kind{KindNoReport},
		},
		{
			name:    "code changed since the run",
			item:    Item{Verdict: verdictWith(evidence.StateStale, evidence.ReasonSourceChanged)},
			group:   GroupInProgress,
			reasons: []Kind{Kind(evidence.ReasonSourceChanged)},
		},
		{
			name:    "never tested",
			item:    Item{},
			group:   GroupIdle,
			reasons: []Kind{KindNotTested},
		},
		{
			name:    "an agent at work on untested code",
			item:    Item{AgentState: AgentStateEditing},
			group:   GroupInProgress,
			reasons: []Kind{KindNotTested, KindAgentActive},
		},
		{
			name:    "review while an agent works",
			item:    Item{Verdict: verdictWith(evidence.StateReady), Report: report("review"), AgentState: AgentStateWorking, AgentID: "a1"},
			group:   GroupNeedsYou,
			reasons: []Kind{KindReview, KindAgentActive},
		},
		{
			name:    "merge failed",
			item:    Item{Verdict: verdictWith(evidence.StateReady), Report: report("merge_failed")},
			group:   GroupBlocked,
			reasons: []Kind{KindDeliveryFailed},
		},
		// Work is followed by git: a branch's own commits that reached the
		// base are merged, whoever merged them; a branch with work of its
		// own that Redpact has neither tested nor heard about is listed apart.
		{
			name:    "merged outside Redpact",
			item:    Item{Ahead: ptr(0), Landed: true},
			group:   GroupDone,
			reasons: []Kind{KindMerged},
		},
		{
			name:    "merged outside Redpact after its report was submitted",
			item:    Item{Ahead: ptr(0), Landed: true, Verdict: verdictWith(evidence.StateReady), Report: report("review")},
			group:   GroupDone,
			reasons: []Kind{KindMerged},
		},
		{
			name:    "commits nobody tested or reported",
			item:    Item{Ahead: ptr(2)},
			group:   GroupUnsubmitted,
			reasons: []Kind{KindUnsubmittedWork},
		},
		{
			name:    "only uncommitted changes nobody tested",
			item:    Item{Ahead: ptr(0), Uncommitted: &Uncommitted{Files: 1}},
			group:   GroupUnsubmitted,
			reasons: []Kind{KindUnsubmittedWork, KindUncommitted},
		},
		{
			name:    "unsubmitted work an agent is writing",
			item:    Item{Ahead: ptr(1), AgentState: AgentStateEditing},
			group:   GroupInProgress,
			reasons: []Kind{KindUnsubmittedWork, KindAgentActive},
		},
		{
			name:    "a worktree with nothing of its own",
			item:    Item{Ahead: ptr(0)},
			group:   GroupIdle,
			reasons: []Kind{KindNotTested},
		},
		{
			name:    "tested work with no report stays in progress",
			item:    Item{Ahead: ptr(2), Verdict: verdictWith(evidence.StateReady)},
			group:   GroupInProgress,
			reasons: []Kind{KindNoReport},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			row := Classify(tt.item, tt.last, tt.full)
			var kinds []Kind
			for _, r := range row.Reasons {
				kinds = append(kinds, r.Kind)
			}
			if row.Group != tt.group || !slices.Equal(kinds, tt.reasons) {
				t.Fatalf("got %s %v, want %s %v", row.Group, kinds, tt.group, tt.reasons)
			}
		})
	}
}

func TestClassifyCountsAndDetails(t *testing.T) {
	full := &evidence.Run{
		Info:  evidence.Info{Status: evidence.StatusFinished, Conflicts: []string{"build.gradle.kts"}},
		Tests: []evidence.Test{{Name: "unit", State: evidence.TestStateNewFailure}, {Name: "api", State: evidence.TestStateNewFailure}, {Name: "lint", State: evidence.TestStateBrokenOnBase}},
	}
	row := Classify(Item{Verdict: verdictWith(evidence.StateBlocked, evidence.ReasonNewFailures, evidence.ReasonConflict), Behind: ptr(4)}, nil, full)
	want := []Reason{
		{Kind: KindNewFailures, Count: 2, Tests: []string{"unit", "api"}},
		{Kind: KindConflict, Count: 1, Paths: []string{"build.gradle.kts"}},
		{Kind: KindBaseFailures, Count: 1, Tests: []string{"lint"}},
	}
	if len(row.Reasons) != len(want) {
		t.Fatalf("reasons = %+v", row.Reasons)
	}
	for i := range want {
		got := row.Reasons[i]
		if got.Kind != want[i].Kind || got.Count != want[i].Count || !slices.Equal(got.Tests, want[i].Tests) || !slices.Equal(got.Paths, want[i].Paths) {
			t.Fatalf("reason %d = %+v, want %+v", i, got, want[i])
		}
	}

	full.Tests[0].NewFailures, full.Tests[1].NewFailures, full.Tests[2].BaseFailures = 2, 1, 4
	row = Classify(Item{Verdict: verdictWith(evidence.StateBlocked, evidence.ReasonNewFailures)}, nil, full)
	if row.Reasons[0].Cases != 3 || row.Reasons[1].Kind != KindBaseFailures || row.Reasons[1].Cases != 4 {
		t.Fatalf("case counts = %+v", row.Reasons)
	}

	running := &evidence.Run{
		Info:  evidence.Info{ID: "run2", Status: evidence.StatusRunning},
		Tests: []evidence.Test{{Name: "unit", Status: evidence.StatusFinished, Result: "passed"}, {Name: "api", Status: evidence.StatusRunning}},
	}
	row = Classify(Item{}, running, nil)
	if row.Run == nil || row.Run.ID != "run2" || len(row.Run.Tests) != 2 || row.Run.Tests[0] != (Progress{Test: "unit", Status: "finished", Result: "passed"}) {
		t.Fatalf("run = %+v", row.Run)
	}

	row = Classify(Item{Verdict: verdictWith(evidence.StateStale, evidence.ReasonBaseMoved), Report: report("review"), Behind: ptr(3)}, nil, nil)
	if row.Reasons[1].Count != 3 {
		t.Fatalf("base moved count = %+v", row.Reasons)
	}
}

func TestSortPutsNeedsYouFirst(t *testing.T) {
	rows := []Row{{Group: GroupIdle}, {Group: GroupInProgress}, {Group: GroupDone}, {Group: GroupBlocked}, {Group: GroupNeedsYou}}
	Sort(rows)
	var got []Group
	for _, r := range rows {
		got = append(got, r.Group)
	}
	if !slices.Equal(got, []Group{GroupNeedsYou, GroupBlocked, GroupInProgress, GroupIdle, GroupDone}) {
		t.Fatalf("order = %v", got)
	}
}

// A delivery waiting in the merge queue tells its place.
func TestDeliveringCount(t *testing.T) {
	d := evidence.Delivery{State: evidence.DeliveryStateQueued, Position: 3}
	_, reasons := place(Item{Delivery: d}, nil, nil)
	if len(reasons) != 1 || reasons[0].Kind != KindDelivering || reasons[0].Count != 3 {
		t.Fatalf("reasons = %+v, want delivering with count 3", reasons)
	}
}

// GroupUnsubmitted work is open, so it comes before idle and merged work but
// after everything Redpact is asked about.
func TestSortPutsUnsubmittedAfterWorkInProgress(t *testing.T) {
	rows := []Row{{Group: GroupDone}, {Group: GroupIdle}, {Group: GroupUnsubmitted}, {Group: GroupInProgress}, {Group: GroupNeedsYou}}
	Sort(rows)
	var got []Group
	for _, r := range rows {
		got = append(got, r.Group)
	}
	want := []Group{GroupNeedsYou, GroupInProgress, GroupUnsubmitted, GroupIdle, GroupDone}
	if !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	if n := NewInbox("p", rows).Counts[GroupUnsubmitted]; n != 1 {
		t.Fatalf("unsubmitted count = %d, want 1", n)
	}
}

// A verdict's reasons pass into the inbox under their own names, so each
// needs a Kind of the same value for clients that list every kind.
func TestKindPerVerdictReason(t *testing.T) {
	tests := []struct {
		reason evidence.Reason
		kind   Kind
	}{
		{evidence.ReasonNewFailures, KindNewFailures},
		{evidence.ReasonConflict, KindConflict},
		{evidence.ReasonBaseMoved, KindBaseMoved},
		{evidence.ReasonSourceChanged, KindSourceChanged},
		{evidence.ReasonSettingsChanged, KindSettingsChanged},
		{evidence.ReasonNotRun, KindNotRun},
		{evidence.ReasonNotCompared, KindNotCompared},
		{evidence.ReasonFlaky, KindFlaky},
		{evidence.ReasonPartial, KindPartial},
	}
	for _, tt := range tests {
		if string(tt.kind) != string(tt.reason) {
			t.Errorf("kind %q, want %q", tt.kind, tt.reason)
		}
	}
}

func TestMergedBranchWithNewWork(t *testing.T) {
	for _, it := range []Item{
		{Landed: true, Uncommitted: &Uncommitted{Files: 1}},
		{Report: report("merged"), Ahead: ptr(1)},
		{Delivery: delivery(evidence.DeliveryStateMerged), Uncommitted: &Uncommitted{Files: 1}},
	} {
		if got := Classify(it, nil, nil); got.Group != GroupUnsubmitted {
			t.Errorf("new work classified as %s", got.Group)
		}
	}
}
