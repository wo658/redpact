package report

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

// newReviewHarness is a merge harness whose repository wants to read what a
// merge agent wrote, with the branch checked out in its worktree.
func newReviewHarness(t *testing.T) *mergeHarness {
	t.Helper()
	h := newMergeHarness(t)
	h.git.checkedOut["feature"] = feature
	h.deps.ReviewConflicts = func(_ context.Context, dir string) bool { return dir == feature }
	return h
}

func conflicting(h *mergeHarness) {
	h.git.conflicts = []string{"a.txt"}
	h.git.touched = []string{"a.txt"}
	h.git.held = map[string]bool{}
}

func TestConflictsAreReviewed(t *testing.T) {
	tests := []struct {
		name       string
		how        evidence.How
		setup      func(h *mergeHarness)
		wantState  evidence.DeliveryState
		wantReason evidence.DeliveryReason
		wantReport evidence.ReportState
		wantHead   string
		// wantInto and wantConflicts describe the resolution; an empty
		// wantInto wants none.
		wantInto      string
		wantConflicts []string
		wantPush      []string
	}{
		{
			name: "a resolved conflict waits on the branch", how: "merge", setup: conflicting,
			wantState: evidence.DeliveryStateResolved, wantReport: evidence.ReportStateReview, wantHead: "b1",
			wantInto: "main", wantConflicts: []string{"a.txt"},
		},
		{
			name: "tests the agent fixed wait too", how: "merge",
			setup: func(h *mergeHarness) {
				h.git.held = map[string]bool{}
				h.recorder.results = [][]evidence.Test{broke}
				h.git.touched = []string{"calc.go"}
			},
			wantState: evidence.DeliveryStateResolved, wantReport: evidence.ReportStateReview, wantHead: "b1",
			wantInto: "main", wantConflicts: []string{},
		},
		{
			name: "a clean merge lands at once", how: "merge",
			setup:     func(h *mergeHarness) { h.git.held = map[string]bool{} },
			wantState: evidence.DeliveryStateMerged, wantReport: evidence.ReportStateMerged, wantHead: "h1",
		},
		{
			name: "uncommitted changes keep the branch where it is", how: "merge",
			setup: func(h *mergeHarness) {
				conflicting(h)
				h.git.dirty[feature] = true
			},
			wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonUncommitted, wantReport: evidence.ReportStateMergeFailed, wantHead: "h1",
		},
		{
			name: "a commit made meanwhile ends it", how: "merge",
			setup: func(h *mergeHarness) {
				conflicting(h)
				h.agents.work = func() {
					h.git.set(func() {
						h.git.branches["feature"] = "h9"
						h.git.source[feature] = evidence.SourceState{Commit: "h9", Tree: "tree-h9"}
					})
				}
			},
			wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonStale, wantReport: evidence.ReportStateReview, wantHead: "h9",
		},
		{
			name: "an unresolved conflict changes nothing", how: "merge",
			setup: func(h *mergeHarness) {
				conflicting(h)
				h.git.markers = []string{"a.txt"}
			},
			wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonAgentFailed, wantReport: evidence.ReportStateMergeFailed, wantHead: "h1",
		},
		{
			name: "a pull request's conflict is not pushed", how: "pr", setup: conflicting,
			wantState: evidence.DeliveryStateResolved, wantReport: evidence.ReportStateReview, wantHead: "b1",
			wantInto: "origin/main", wantConflicts: []string{"a.txt"},
		},
		{
			name: "a pull request that is only behind goes out", how: "pr",
			setup:     func(h *mergeHarness) { h.git.held = map[string]bool{} },
			wantState: evidence.DeliveryStatePROpen, wantReport: evidence.ReportStatePROpen, wantHead: "b1",
			wantPush: []string{"push b1 to feature"},
		},
		{
			name: "a diverged remote is told before anything is merged", how: "pr",
			setup: func(h *mergeHarness) {
				conflicting(h)
				h.git.remote["feature"] = "r9"
			},
			wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonRemoteDiverged, wantReport: evidence.ReportStateMergeFailed, wantHead: "h1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newReviewHarness(t)
			tt.setup(h)
			var d evidence.Delivery
			if tt.how == evidence.HowPR {
				d = h.pr(t, false)
			} else {
				d = h.deliver(t, true)
			}
			if d.State != tt.wantState || d.Reason != tt.wantReason {
				t.Fatalf("delivery = %+v, want %s %s", d, tt.wantState, tt.wantReason)
			}
			if got := h.state(mergeID); got != tt.wantReport {
				t.Fatalf("report state = %q, want %q", got, tt.wantReport)
			}
			if got := h.git.branch("feature"); got != tt.wantHead {
				t.Fatalf("feature is at %s, want %s", got, tt.wantHead)
			}
			if tt.wantState != evidence.DeliveryStateMerged && h.git.branch("main") != "m0" {
				t.Fatalf("main moved to %s", h.git.branch("main"))
			}
			if got := h.git.did("push"); !reflect.DeepEqual(got, tt.wantPush) {
				t.Fatalf("pushes = %v, want %v", got, tt.wantPush)
			}
			r, now, _ := h.reports.Stored(context.Background(), mergeID)
			view := NewView(mergeID, r, now, Facts{})
			if tt.wantInto == "" {
				if len(view.Resolutions) != 0 {
					t.Fatalf("resolutions = %+v, want none", view.Resolutions)
				}
			} else {
				want := []Resolution{{Version: 1, Into: tt.wantInto, Commit: "b1", Conflicts: tt.wantConflicts, At: mergeT0}}
				if !reflect.DeepEqual(view.Resolutions, want) {
					t.Fatalf("resolutions = %+v, want %+v", view.Resolutions, want)
				}
				if d.Head != "b1" || d.Commit != "b1" || d.AgentID == "" || d.RunID == "" {
					t.Fatalf("delivery = %+v, want the merge, its agent and its run", d)
				}
			}
			// The summary describes the same work after the target came in.
			if tt.wantHead == "b1" && view.Summary.Stale {
				t.Fatal("the summary went stale by Redpact's own merge")
			}
		})
	}
}

// Asking again after reading the resolution delivers it as it is.
func TestReviewedResolutionLands(t *testing.T) {
	for _, how := range []evidence.How{evidence.HowMerge, evidence.HowPR} {
		t.Run(string(how), func(t *testing.T) {
			h := newReviewHarness(t)
			conflicting(h)
			ask := Ask{Version: 1, How: how, Into: "main", Remote: origin, AutoResolve: true}
			if _, err := h.Request(context.Background(), mergeID, ask); err != nil {
				t.Fatal(err)
			}
			h.wait()
			if d := h.delivery(mergeID); d.State != evidence.DeliveryStateResolved {
				t.Fatalf("delivery = %+v, want resolved", d)
			}
			// The branch now holds the target.
			h.git.set(func() {
				h.git.conflicts = nil
				h.git.held = map[string]bool{"m0": true, "om": true}
			})
			if _, err := h.Request(context.Background(), mergeID, ask); err != nil {
				t.Fatalf("asking again: %v", err)
			}
			h.Close()
			d := h.delivery(mergeID)
			if len(h.agents.starts()) != 1 || len(h.recorder.runs()) != 1 {
				t.Fatalf("agents %d, runs %d; want the reviewed merge not made again", len(h.agents.starts()), len(h.recorder.runs()))
			}
			if how == evidence.HowMerge {
				if d.State != evidence.DeliveryStateMerged || d.Head != "b1" {
					t.Fatalf("delivery = %+v, want b1 merged", d)
				}
				return
			}
			if d.State != evidence.DeliveryStatePROpen || len(h.github.created) != 1 {
				t.Fatalf("delivery = %+v, want the pull request open", d)
			}
			// The team reads on GitHub how the conflicts were resolved.
			for _, want := range []string{"origin/main", "b1", "a.txt"} {
				if !strings.Contains(h.github.created[0], want) {
					t.Errorf("pull request %q does not name %q", h.github.created[0], want)
				}
			}
		})
	}
}

// A merge agent loads the skill of its situation; the prompt holds only
// what this merge is.
func TestMergeAgentLoadsTheSkillOfItsSituation(t *testing.T) {
	tests := []struct {
		name  string
		setup func(h *mergeHarness)
		want  string
	}{
		{name: "conflicts", want: "redpact-merge:resolve-conflicts", setup: conflicting},
		{name: "broken tests", want: "redpact-merge:repair-tests", setup: func(h *mergeHarness) {
			h.git.held = map[string]bool{}
			h.recorder.results = [][]evidence.Test{broke}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newMergeHarness(t)
			tt.setup(h)
			h.deliver(t, true)
			starts := h.agents.starts()
			if len(starts) != 1 {
				t.Fatalf("agents = %d, want one", len(starts))
			}
			if got := starts[0]; !strings.Contains(got.Prompt, tt.want) || strings.Contains(got.Prompt, "Rules:") || got.Spec.Plugin != "/cache/plugin/merge" {
				t.Fatalf("plugin %q, prompt:\n%s\nwant the %s skill named and no rules repeated", got.Spec.Plugin, got.Prompt, tt.want)
			}
		})
	}
}

// Without its skill an agent would work without its limits.
func TestNoMergeAgentWithoutItsSkill(t *testing.T) {
	h := newMergeHarness(t)
	h.deps.Plugin = ""
	conflicting(h)
	d := h.deliver(t, true)
	if d.State != evidence.DeliveryStateFailed || d.Reason != evidence.DeliveryReasonInternal || len(h.agents.starts()) != 0 {
		t.Fatalf("delivery = %+v with %d agents, want failed and none started", d, len(h.agents.starts()))
	}
}

func TestBroughtInKeepsAStaleSummaryStale(t *testing.T) {
	r := mergeReviewed(evidence.SourceState{Commit: "h0", Tree: "tree-h0"})
	now := evidence.SourceState{Commit: "b1", Tree: "tree-b1"}
	if got := BroughtIn(r, "h1", now); got.Summary.Source.Commit != "h0" {
		t.Fatalf("source = %+v, want the code the summary was written on", got.Summary.Source)
	}
	if got := BroughtIn(r, "h0", now); got.Summary.Source != now || r.Summary.Source.Commit != "h0" {
		t.Fatalf("source = %+v, want %+v in a copy", got.Summary.Source, now)
	}
}
