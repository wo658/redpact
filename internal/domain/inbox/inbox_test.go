package inbox

import (
	"slices"
	"testing"

	"github.com/wo658/redpact/internal/domain/board"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/verdict"
)

func ptr[T any](v T) *T { return &v }

func verdictOf(s verdict.State, reasons ...verdict.Reason) *evidence.Verdict {
	return &evidence.Verdict{State: s, Reasons: reasons}
}

func report(state string) *evidence.ReportRef { return &evidence.ReportRef{ID: "r", State: state} }

func delivery(state evidence.DeliveryState) evidence.Delivery {
	return evidence.Delivery{State: state}
}

func TestClassify(t *testing.T) {
	failed := &evidence.Run{
		Info: evidence.Info{Status: evidence.Finished, Conflicts: []string{"build.gradle.kts"}},
		Tests: []evidence.Test{
			{Name: "unit", State: verdict.NewFailure},
			{Name: "api", State: verdict.NewFailure},
			{Name: "lint", State: verdict.BrokenOnBase},
			{Name: "e2e", State: verdict.Healthy},
		},
	}
	running := &evidence.Run{
		Info:  evidence.Info{ID: "run2", Status: evidence.Running},
		Tests: []evidence.Test{{Name: "unit", Status: evidence.Finished, Result: "passed"}, {Name: "api", Status: evidence.Running}},
	}
	tests := []struct {
		name    string
		item    board.Item
		last    *evidence.Run
		full    *evidence.Run
		group   Group
		reasons []Kind
	}{
		{
			name:    "a run under way",
			item:    board.Item{Verdict: verdictOf(verdict.Ready), Report: report("review")},
			last:    running,
			group:   InProgress,
			reasons: []Kind{Running},
		},
		{
			name:    "queued",
			item:    board.Item{QueuePosition: ptr(2)},
			group:   InProgress,
			reasons: []Kind{Queued},
		},
		{
			name:    "merging",
			item:    board.Item{Delivery: delivery(evidence.DeliveryMerging), Report: report("merging")},
			group:   InProgress,
			reasons: []Kind{Delivering},
		},
		{
			name:    "merged",
			item:    board.Item{Delivery: delivery(evidence.DeliveryMerged), Report: report("merged")},
			group:   Done,
			reasons: []Kind{Merged},
		},
		{
			name:    "pushing for a pull request",
			item:    board.Item{Delivery: delivery(evidence.DeliveryPushing), Verdict: verdictOf(verdict.Ready), Report: report("pushing")},
			group:   InProgress,
			reasons: []Kind{Delivering},
		},
		{
			// An open pull request is as far as Redpact takes the work:
			// what is left is for people on GitHub.
			name:    "pull request open",
			item:    board.Item{Delivery: evidence.Delivery{State: evidence.DeliveryPROpen, URL: "https://github.com/acme/shop/pull/1"}, Verdict: verdictOf(verdict.Ready), Report: report("pr_open")},
			group:   Done,
			reasons: []Kind{PROpen},
		},
		{
			name:    "merge conflict",
			item:    board.Item{Delivery: evidence.Delivery{State: evidence.DeliveryConflict, Conflicts: []string{"a.go"}}},
			group:   Blocked,
			reasons: []Kind{DeliveryFailed},
		},
		{
			name:    "new failures and a conflict",
			item:    board.Item{Verdict: verdictOf(verdict.Blocked, verdict.NewFailures, verdict.Conflict), Report: report("review")},
			full:    failed,
			group:   Blocked,
			reasons: []Kind{NewFailures, Conflict, BaseFailures},
		},
		{
			name:    "flaky",
			item:    board.Item{Verdict: verdictOf(verdict.Unverified, verdict.Flaky)},
			group:   Blocked,
			reasons: []Kind{Kind(verdict.Flaky)},
		},
		{
			name:    "ready for review",
			item:    board.Item{Verdict: verdictOf(verdict.Ready), Report: report("review"), Uncommitted: &board.Uncommitted{Files: 2}},
			group:   NeedsYou,
			reasons: []Kind{Review, Uncommitted},
		},
		{
			name:    "in review while the base moved",
			item:    board.Item{Verdict: verdictOf(verdict.Stale, verdict.BaseMoved), Report: report("review"), Behind: ptr(3)},
			group:   NeedsYou,
			reasons: []Kind{Review, BaseMoved},
		},
		{
			name:    "a person asked for changes",
			item:    board.Item{Verdict: verdictOf(verdict.Ready), Report: &evidence.ReportRef{ID: "r", State: "draft", OpenRequests: 2}},
			group:   InProgress,
			reasons: []Kind{ChangesRequested},
		},
		{
			name: "new failed cases in a test that also fails on base",
			item: board.Item{Verdict: verdictOf(verdict.Ready), Report: report("review")},
			full: &evidence.Run{Info: evidence.Info{Status: evidence.Finished}, Tests: []evidence.Test{
				{Name: "unit", State: verdict.BrokenOnBase, NewFailures: 2, BaseFailures: 1},
			}},
			group:   NeedsYou,
			reasons: []Kind{Review, NewFailures, BaseFailures},
		},
		{
			name:    "ready without a report",
			item:    board.Item{Verdict: verdictOf(verdict.Ready)},
			group:   InProgress,
			reasons: []Kind{NoReport},
		},
		{
			name:    "code changed since the run",
			item:    board.Item{Verdict: verdictOf(verdict.Stale, verdict.SourceChanged)},
			group:   InProgress,
			reasons: []Kind{Kind(verdict.SourceChanged)},
		},
		{
			name:    "never tested",
			item:    board.Item{},
			group:   Idle,
			reasons: []Kind{NotTested},
		},
		{
			name:    "an agent at work on untested code",
			item:    board.Item{AgentState: board.Editing},
			group:   InProgress,
			reasons: []Kind{NotTested, AgentActive},
		},
		{
			name:    "review while an agent works",
			item:    board.Item{Verdict: verdictOf(verdict.Ready), Report: report("review"), AgentState: board.Working, AgentID: "a1"},
			group:   NeedsYou,
			reasons: []Kind{Review, AgentActive},
		},
		{
			name:    "merge failed",
			item:    board.Item{Verdict: verdictOf(verdict.Ready), Report: report("merge_failed")},
			group:   Blocked,
			reasons: []Kind{DeliveryFailed},
		},
		// Work is followed by git: a branch's own commits that reached the
		// base are merged, whoever merged them; a branch with work of its
		// own that Redpact has neither tested nor heard about is listed apart.
		{
			name:    "merged outside Redpact",
			item:    board.Item{Ahead: ptr(0), Landed: true},
			group:   Done,
			reasons: []Kind{Merged},
		},
		{
			name:    "merged outside Redpact after its report was submitted",
			item:    board.Item{Ahead: ptr(0), Landed: true, Verdict: verdictOf(verdict.Ready), Report: report("review")},
			group:   Done,
			reasons: []Kind{Merged},
		},
		{
			name:    "commits nobody tested or reported",
			item:    board.Item{Ahead: ptr(2)},
			group:   Unsubmitted,
			reasons: []Kind{UnsubmittedWork},
		},
		{
			name:    "only uncommitted changes nobody tested",
			item:    board.Item{Ahead: ptr(0), Uncommitted: &board.Uncommitted{Files: 1}},
			group:   Unsubmitted,
			reasons: []Kind{UnsubmittedWork, Uncommitted},
		},
		{
			name:    "unsubmitted work an agent is writing",
			item:    board.Item{Ahead: ptr(1), AgentState: board.Editing},
			group:   InProgress,
			reasons: []Kind{UnsubmittedWork, AgentActive},
		},
		{
			name:    "a worktree with nothing of its own",
			item:    board.Item{Ahead: ptr(0)},
			group:   Idle,
			reasons: []Kind{NotTested},
		},
		{
			name:    "tested work with no report stays in progress",
			item:    board.Item{Ahead: ptr(2), Verdict: verdictOf(verdict.Ready)},
			group:   InProgress,
			reasons: []Kind{NoReport},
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
		Info:  evidence.Info{Status: evidence.Finished, Conflicts: []string{"build.gradle.kts"}},
		Tests: []evidence.Test{{Name: "unit", State: verdict.NewFailure}, {Name: "api", State: verdict.NewFailure}, {Name: "lint", State: verdict.BrokenOnBase}},
	}
	row := Classify(board.Item{Verdict: verdictOf(verdict.Blocked, verdict.NewFailures, verdict.Conflict), Behind: ptr(4)}, nil, full)
	want := []Reason{
		{Kind: NewFailures, Count: 2, Tests: []string{"unit", "api"}},
		{Kind: Conflict, Count: 1, Paths: []string{"build.gradle.kts"}},
		{Kind: BaseFailures, Count: 1, Tests: []string{"lint"}},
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
	row = Classify(board.Item{Verdict: verdictOf(verdict.Blocked, verdict.NewFailures)}, nil, full)
	if row.Reasons[0].Cases != 3 || row.Reasons[1].Kind != BaseFailures || row.Reasons[1].Cases != 4 {
		t.Fatalf("case counts = %+v", row.Reasons)
	}

	running := &evidence.Run{
		Info:  evidence.Info{ID: "run2", Status: evidence.Running},
		Tests: []evidence.Test{{Name: "unit", Status: evidence.Finished, Result: "passed"}, {Name: "api", Status: evidence.Running}},
	}
	row = Classify(board.Item{}, running, nil)
	if row.Run == nil || row.Run.ID != "run2" || len(row.Run.Tests) != 2 || row.Run.Tests[0] != (Progress{Test: "unit", Status: "finished", Result: "passed"}) {
		t.Fatalf("run = %+v", row.Run)
	}

	row = Classify(board.Item{Verdict: verdictOf(verdict.Stale, verdict.BaseMoved), Report: report("review"), Behind: ptr(3)}, nil, nil)
	if row.Reasons[1].Count != 3 {
		t.Fatalf("base moved count = %+v", row.Reasons)
	}
}

func TestSortPutsNeedsYouFirst(t *testing.T) {
	rows := []Row{{Group: Idle}, {Group: InProgress}, {Group: Done}, {Group: Blocked}, {Group: NeedsYou}}
	Sort(rows)
	var got []Group
	for _, r := range rows {
		got = append(got, r.Group)
	}
	if !slices.Equal(got, []Group{NeedsYou, Blocked, InProgress, Idle, Done}) {
		t.Fatalf("order = %v", got)
	}
}

// A delivery waiting in the merge queue tells its place; one under way
// has none.
func TestDeliveringCount(t *testing.T) {
	tests := []struct {
		name string
		d    evidence.Delivery
		want int
	}{
		{name: "third in line", d: evidence.Delivery{State: evidence.DeliveryQueued, Position: 3}, want: 3},
		{name: "merging", d: evidence.Delivery{State: evidence.DeliveryMerging}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, reasons := place(board.Item{Delivery: tt.d}, nil, nil)
			if len(reasons) != 1 || reasons[0].Kind != Delivering || reasons[0].Count != tt.want {
				t.Fatalf("reasons = %+v, want delivering with count %d", reasons, tt.want)
			}
		})
	}
}

// Unsubmitted work is open, so it comes before idle and merged work but
// after everything Redpact is asked about.
func TestSortPutsUnsubmittedAfterWorkInProgress(t *testing.T) {
	rows := []Row{{Group: Done}, {Group: Idle}, {Group: Unsubmitted}, {Group: InProgress}, {Group: NeedsYou}}
	Sort(rows)
	var got []Group
	for _, r := range rows {
		got = append(got, r.Group)
	}
	want := []Group{NeedsYou, InProgress, Unsubmitted, Idle, Done}
	if !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	if n := New("p", rows).Counts[Unsubmitted]; n != 1 {
		t.Fatalf("unsubmitted count = %d, want 1", n)
	}
}
