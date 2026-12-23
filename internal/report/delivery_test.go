package report

import (
	"errors"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

// reviewed is version 1, written on codeA and waiting for review.
func reviewed() Report {
	return Report{Version: 1, Summary: &Summary{Text: "done", At: t1, Source: codeA}}
}

// delivered gives r a delivery of its version on codeA's commit.
func delivered(r Report, state evidence.DeliveryState, reason evidence.DeliveryReason) Report {
	r.Delivery = &evidence.Delivery{State: state, How: evidence.HowMerge, Into: "main", Head: codeA.Commit, Reason: reason, Version: r.Version}
	return r
}

func withRequest(r Report, by string) Report {
	r.ChangeRequests = []ChangeRequest{{ID: 1, Body: "merge main in", Open: true, By: by, Version: 1}}
	return r
}

// withoutReport is work nobody submitted a summary for, delivered from codeA's
// commit in state.
func withoutReport(state evidence.DeliveryState) Report {
	return delivered(Report{}, state, "")
}

func TestStateOfWithADelivery(t *testing.T) {
	newer := func(r Report) Report {
		r.Version = 2
		return r
	}
	tests := []struct {
		name string
		r    Report
		now  evidence.SourceState
		want evidence.ReportState
	}{
		{name: "none", r: delivered(reviewed(), evidence.DeliveryStateNone, ""), now: codeA, want: evidence.ReportStateReview},
		{name: "queued", r: delivered(reviewed(), evidence.DeliveryStateQueued, ""), now: codeA, want: evidence.ReportStateMerging},
		{name: "merging, even on other code", r: delivered(reviewed(), evidence.DeliveryStateMerging, ""), now: codeB, want: evidence.ReportStateMerging},
		{name: "resolving", r: delivered(reviewed(), evidence.DeliveryStateResolving, ""), now: codeA, want: evidence.ReportStateMerging},
		{name: "merged", r: delivered(reviewed(), evidence.DeliveryStateMerged, ""), now: codeA, want: evidence.ReportStateMerged},
		{name: "merged stays when the code moves on", r: delivered(reviewed(), evidence.DeliveryStateMerged, ""), now: codeB, want: evidence.ReportStateMerged},
		{name: "merged, then a new summary starts a new round", r: newer(delivered(reviewed(), evidence.DeliveryStateMerged, "")), now: codeB, want: evidence.ReportStateReview},
		{name: "failed on its code", r: delivered(reviewed(), evidence.DeliveryStateFailed, evidence.DeliveryReasonTargetDirty), now: codeA, want: evidence.ReportStateMergeFailed},
		{name: "failed, with edits not committed", r: delivered(reviewed(), evidence.DeliveryStateFailed, evidence.DeliveryReasonUncommitted), now: editedA, want: evidence.ReportStateMergeFailed},
		{name: "failed, then other code", r: delivered(reviewed(), evidence.DeliveryStateFailed, evidence.DeliveryReasonTestsFailed), now: codeB, want: evidence.ReportStateReview},
		{name: "failed, then a new summary", r: newer(delivered(reviewed(), evidence.DeliveryStateFailed, evidence.DeliveryReasonTestsFailed)), now: codeA, want: evidence.ReportStateReview},
		{name: "failed, then a person asked for changes", r: withRequest(delivered(reviewed(), evidence.DeliveryStateFailed, evidence.DeliveryReasonTestsFailed), ""), now: codeA, want: evidence.ReportStateDraft},
		{name: "failed, the worktree cannot be read", r: delivered(reviewed(), evidence.DeliveryStateFailed, evidence.DeliveryReasonCanceled), now: evidence.SourceState{}, want: evidence.ReportStateReview},
		{name: "conflict with its change request", r: withRequest(delivered(reviewed(), evidence.DeliveryStateConflict, evidence.DeliveryReasonConflict), ByRedpact), now: codeA, want: evidence.ReportStateMergeFailed},
		{name: "conflict, then the agent merged the base in", r: withRequest(delivered(reviewed(), evidence.DeliveryStateConflict, evidence.DeliveryReasonConflict), ByRedpact), now: codeB, want: evidence.ReportStateDraft},
		{name: "conflict, then a new summary on new code", r: newer(delivered(reviewed(), evidence.DeliveryStateConflict, evidence.DeliveryReasonConflict)), now: codeB, want: evidence.ReportStateReview},
		{name: "pushing", r: delivered(reviewed(), evidence.DeliveryStatePushing, ""), now: codeA, want: evidence.ReportStateMerging},
		{name: "pull request open", r: delivered(reviewed(), evidence.DeliveryStatePROpen, ""), now: codeA, want: evidence.ReportStatePROpen},
		{name: "pull request open stays when the code moves on", r: delivered(reviewed(), evidence.DeliveryStatePROpen, ""), now: codeB, want: evidence.ReportStatePROpen},
		{name: "pull request open, then a new summary starts a new round", r: newer(delivered(reviewed(), evidence.DeliveryStatePROpen, "")), now: codeB, want: evidence.ReportStateReview},
		{name: "pull request closed on its code", r: delivered(reviewed(), evidence.DeliveryStateFailed, evidence.DeliveryReasonPRClosed), now: codeA, want: evidence.ReportStateMergeFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StateOf(tt.r, tt.now); got != tt.want {
				t.Fatalf("StateOf = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestStanding(t *testing.T) {
	failed := delivered(reviewed(), evidence.DeliveryStateFailed, evidence.DeliveryReasonTargetMoved)
	if got := Standing(failed, codeA); got.State != evidence.DeliveryStateFailed || got.Reason != evidence.DeliveryReasonTargetMoved || got.Conflicts == nil {
		t.Fatalf("Standing on its code = %+v, want the failed delivery with a list of conflicts", got)
	}
	for name, got := range map[string]evidence.Delivery{
		"other code":         Standing(failed, codeB),
		"a person's request": Standing(withRequest(failed, ""), codeA),
		"no delivery":        Standing(reviewed(), codeA),
	} {
		if !reflect.DeepEqual(got, evidence.NoDelivery()) {
			t.Errorf("Standing with %s = %+v, want none", name, got)
		}
	}
}

func TestHolds(t *testing.T) {
	d := evidence.Delivery{State: evidence.DeliveryStateQueued, Head: codeA.Commit, Version: 1}
	tests := []struct {
		name string
		r    Report
		d    evidence.Delivery
		now  evidence.SourceState
		want bool
	}{
		{name: "its version on its commit", r: reviewed(), d: d, now: codeA, want: true},
		{name: "edits not committed", r: reviewed(), d: d, now: editedA, want: true},
		{name: "beside the merge manager's request", r: withRequest(reviewed(), ByRedpact), d: d, now: codeA, want: true},
		{name: "a new commit", r: reviewed(), d: d, now: codeB},
		{name: "a newer version", r: Report{Version: 2, Summary: reviewed().Summary}, d: d, now: codeA},
		{name: "a person asked for changes", r: withRequest(reviewed(), ""), d: d, now: codeA},
		{name: "the worktree cannot be read", r: reviewed(), d: d, now: evidence.SourceState{}},
		{name: "no head on record", r: reviewed(), d: evidence.Delivery{Version: 1}, now: evidence.SourceState{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Holds(tt.r, tt.d, tt.now); got != tt.want {
				t.Fatalf("Holds = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRequestDelivery(t *testing.T) {
	ask := evidence.Delivery{State: evidence.DeliveryStateQueued, How: evidence.HowMerge, Into: "main"}
	conflicted := Conflicted(reviewed(), evidence.Delivery{State: evidence.DeliveryStateConflict, Head: codeA.Commit, Version: 1}, "merge main in", t2)
	tests := []struct {
		name    string
		r       Report
		version int
		// head is the commit the person saw; empty means the one there now.
		head    string
		now     evidence.SourceState
		wantErr error
	}{
		{name: "in review", r: reviewed(), version: 1, now: codeA},
		{name: "in review, edits not committed", r: reviewed(), version: 1, now: editedA},
		{name: "in review, code committed after the summary", r: reviewed(), version: 1, now: codeB},
		{name: "an older version than the person read", r: reviewed(), version: 0, now: codeA, wantErr: ErrVersionMismatch},
		{name: "no summary", r: Report{}, version: 0, now: codeA},
		{name: "no summary, but the person names a version", r: Report{}, version: 1, now: codeA, wantErr: ErrVersionMismatch},
		{name: "no summary, the worktree cannot be read", r: Report{}, version: 0, now: evidence.SourceState{}, wantErr: ErrNotReviewable},
		{name: "no summary, a person asked for changes", r: withRequest(Report{}, ""), version: 0, now: codeA, wantErr: ErrNotReviewable},
		{name: "no summary, a conflict answered with new commits", r: withRequest(withoutReport(evidence.DeliveryStateConflict), ByRedpact), version: 0, now: codeB},
		{name: "no summary, already merged", r: withoutReport(evidence.DeliveryStateMerged), version: 0, now: codeA, wantErr: ErrNotReviewable},
		{name: "no summary, new commits after the merge", r: withoutReport(evidence.DeliveryStateMerged), version: 0, now: codeB},
		{name: "no summary, pull request open", r: withoutReport(evidence.DeliveryStatePROpen), version: 0, now: codeA, wantErr: ErrNotReviewable},
		{name: "no summary, new commits after the pull request", r: withoutReport(evidence.DeliveryStatePROpen), version: 0, now: codeB},
		{name: "no summary, new commits since the person looked", r: Report{}, version: 0, head: codeA.Commit, now: codeB, wantErr: ErrVersionMismatch},
		{name: "no summary, the person names no commit", r: Report{}, version: 0, head: "none", now: codeA, wantErr: ErrVersionMismatch},
		{name: "in review, on another commit than the one named", r: reviewed(), version: 1, head: codeA.Commit, now: codeB, wantErr: ErrVersionMismatch},
		{name: "a person asked for changes", r: withRequest(reviewed(), ""), version: 1, now: codeA, wantErr: ErrNotReviewable},
		{name: "queued", r: delivered(reviewed(), evidence.DeliveryStateQueued, ""), version: 1, now: codeA, wantErr: ErrDelivering},
		{name: "resolving", r: delivered(reviewed(), evidence.DeliveryStateResolving, ""), version: 1, now: codeA, wantErr: ErrDelivering},
		{name: "merged", r: delivered(reviewed(), evidence.DeliveryStateMerged, ""), version: 1, now: codeA, wantErr: ErrNotReviewable},
		{name: "pushing", r: delivered(reviewed(), evidence.DeliveryStatePushing, ""), version: 1, now: codeA, wantErr: ErrDelivering},
		{name: "pull request open", r: delivered(reviewed(), evidence.DeliveryStatePROpen, ""), version: 1, now: codeA, wantErr: ErrNotReviewable},
		{name: "again after a failure that still stands", r: delivered(reviewed(), evidence.DeliveryStateFailed, evidence.DeliveryReasonTargetDirty), version: 1, now: codeA},
		{name: "again after a failure, on other code", r: delivered(reviewed(), evidence.DeliveryStateFailed, evidence.DeliveryReasonTestsFailed), version: 1, now: codeB},
		{name: "again after a conflict that still stands", r: conflicted, version: 1, now: codeA},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			head := tt.head
			switch head {
			case "":
				head = tt.now.Commit
			case "none":
				head = ""
			}
			got, err := RequestDelivery(tt.r, tt.version, head, tt.now, ask, t3)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			want := evidence.Delivery{State: evidence.DeliveryStateQueued, How: evidence.HowMerge, Into: "main", Head: tt.now.Commit, Version: tt.version, At: t3}
			if got.Delivery == nil || !reflect.DeepEqual(*got.Delivery, want) || got.UpdatedAt != t3 {
				t.Fatalf("delivery = %+v, updated %v; want %+v at %v", got.Delivery, got.UpdatedAt, want, t3)
			}
			if StateOf(got, tt.now) != evidence.ReportStateMerging {
				t.Fatalf("state = %q, want merging", StateOf(got, tt.now))
			}
		})
	}
}

func TestConflictedFixAndLanded(t *testing.T) {
	d := evidence.Delivery{State: evidence.DeliveryStateConflict, How: evidence.HowMerge, Into: "main", Head: codeA.Commit, Reason: evidence.DeliveryReasonConflict, Conflicts: []string{"a.txt"}, Version: 1}
	r := Conflicted(delivered(reviewed(), evidence.DeliveryStateMerging, ""), d, "merge main in", t3)
	// The conflict stands for the delivery's code: the person may retry.
	if !Holds(r, *r.Delivery, codeA) || r.Delivery.State != evidence.DeliveryStateConflict || !r.Delivery.At.Equal(t3) || r.UpdatedAt != t3 {
		t.Fatalf("after a conflict: %+v, delivery %+v", r, r.Delivery)
	}
	want := []ChangeRequest{{ID: 1, Body: "merge main in", At: t3, Open: true, By: ByRedpact, Version: 1}}
	if !reflect.DeepEqual(r.ChangeRequests, want) {
		t.Fatalf("change requests = %+v, want %+v", r.ChangeRequests, want)
	}
	// A second conflict on the same code does not ask twice.
	if again := Conflicted(r, d, "merge main in", t3); len(again.ChangeRequests) != 1 {
		t.Fatalf("change requests after a second conflict = %+v", again.ChangeRequests)
	}

	if _, err := RequestFix(reviewed(), codeA, t3); !errors.Is(err, ErrNoConflict) {
		t.Fatalf("fix without a delivery: %v, want ErrNoConflict", err)
	}
	if _, err := RequestFix(delivered(reviewed(), evidence.DeliveryStateFailed, evidence.DeliveryReasonAgentFailed), codeA, t3); !errors.Is(err, ErrNoConflict) {
		t.Fatalf("fix of a failed delivery: %v, want ErrNoConflict", err)
	}
	// Tests the merge broke go to the merge agent like a conflict.
	broken, err := RequestFix(delivered(reviewed(), evidence.DeliveryStateFailed, evidence.DeliveryReasonTestsFailed), codeA, t3)
	if err != nil || broken.Delivery.State != evidence.DeliveryStateQueued || broken.Delivery.Reason != "" {
		t.Fatalf("fix of broken tests = %+v, %v; want it queued", broken.Delivery, err)
	}
	// The conflict stands only for the code it was tried on.
	if _, err := RequestFix(r, codeB, t3); !errors.Is(err, ErrNoConflict) {
		t.Fatalf("fix on other code: %v, want ErrNoConflict", err)
	}
	fixing, err := RequestFix(r, codeA, t3)
	if err != nil {
		t.Fatal(err)
	}
	if fixing.Delivery.State != evidence.DeliveryStateQueued || fixing.Delivery.Reason != "" || fixing.Delivery.Into != "main" || r.Delivery.State != evidence.DeliveryStateConflict {
		t.Fatalf("fixing = %+v (was %+v)", fixing.Delivery, r.Delivery)
	}

	merged := d
	merged.State, merged.Reason, merged.Commit = evidence.DeliveryStateMerged, "", "m1"
	person := append([]ChangeRequest{{ID: 7, Body: "by a person", Open: true}}, fixing.ChangeRequests...)
	fixing.ChangeRequests = person
	landed := Landed(fixing, merged, t3)
	if landed.Delivery.State != evidence.DeliveryStateMerged || landed.Delivery.Commit != "m1" {
		t.Fatalf("landed = %+v", landed.Delivery)
	}
	// Redpact's own request is answered by the merge; a person's is not.
	if !landed.ChangeRequests[0].Open || landed.ChangeRequests[1].Open || !fixing.ChangeRequests[1].Open {
		t.Fatalf("change requests after landing = %+v", landed.ChangeRequests)
	}
}

func TestInterrupted(t *testing.T) {
	for _, state := range []evidence.DeliveryState{evidence.DeliveryStateQueued, evidence.DeliveryStateMerging, evidence.DeliveryStateResolving} {
		got, changed := Interrupted(delivered(reviewed(), state, ""), t3)
		if !changed || got.Delivery.State != evidence.DeliveryStateFailed || got.Delivery.Reason != evidence.DeliveryReasonCanceled || !got.Delivery.At.Equal(t3) {
			t.Errorf("Interrupted(%s) = %+v, %v; want failed: canceled", state, got.Delivery, changed)
		}
	}
	for _, r := range []Report{reviewed(), delivered(reviewed(), evidence.DeliveryStateMerged, ""), delivered(reviewed(), evidence.DeliveryStateConflict, evidence.DeliveryReasonConflict)} {
		if _, changed := Interrupted(r, t3); changed {
			t.Errorf("Interrupted changed %+v", r.Delivery)
		}
	}
}

func TestOverreach(t *testing.T) {
	tests := []struct {
		name               string
		changed, conflicts []string
		want               []string
	}{
		{name: "only the conflicted files", changed: []string{"b.txt", "a.txt"}, conflicts: []string{"a.txt", "b.txt"}},
		{name: "fewer than conflicted", changed: []string{"a.txt"}, conflicts: []string{"a.txt", "b.txt"}},
		{name: "nothing changed", conflicts: []string{"a.txt"}},
		{name: "another file", changed: []string{"z.txt", "a.txt", "new/file.go", "z.txt"}, conflicts: []string{"a.txt"}, want: []string{"new/file.go", "z.txt"}},
		{name: "a path is matched whole", changed: []string{"a.txt.bak", "dir/a.txt"}, conflicts: []string{"a.txt"}, want: []string{"a.txt.bak", "dir/a.txt"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Overreach(tt.changed, tt.conflicts); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Overreach = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBroken(t *testing.T) {
	test := func(name, result string, state evidence.TestState) evidence.Test {
		return evidence.Test{Name: name, Result: result, State: state}
	}
	tests := []struct {
		name           string
		tests          []evidence.Test
		wantBroken     []string
		wantUnverified []string
	}{
		{name: "all passed", tests: []evidence.Test{test("unit", "passed", evidence.TestStateHealthy)}},
		{name: "the merge broke it", tests: []evidence.Test{test("unit", "failed", evidence.TestStateNewFailure), test("lint", "passed", evidence.TestStateHealthy)}, wantBroken: []string{"unit"}},
		{name: "the target has no result to compare with", tests: []evidence.Test{test("unit", "failed", evidence.TestStateNotCompared)}, wantBroken: []string{"unit"}},
		{name: "the target fails it too", tests: []evidence.Test{test("unit", "failed", evidence.TestStateBrokenOnBase)}},
		{name: "the target fails it too, but the failures cannot be told apart", tests: []evidence.Test{{Name: "unit", Result: "failed", State: evidence.TestStateNotCompared, Base: &evidence.BaseTest{Result: "failed"}}}, wantUnverified: []string{"unit"}},
		{name: "flaky", tests: []evidence.Test{test("unit", "failed", evidence.TestStateFlaky)}},
		{name: "a program is missing in the merge worktree", tests: []evidence.Test{test("web", "runner_failed", ""), test("unit", "passed", evidence.TestStateHealthy)}, wantUnverified: []string{"web"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			broken, unverified := Broken(tt.tests)
			if !reflect.DeepEqual(broken, tt.wantBroken) || !reflect.DeepEqual(unverified, tt.wantUnverified) {
				t.Fatalf("Broken = %v, %v; want %v, %v", broken, unverified, tt.wantBroken, tt.wantUnverified)
			}
		})
	}
}

func TestStandingOfADeliveredVersionIgnoresTheCode(t *testing.T) {
	const url = "https://github.com/acme/shop/pull/1"
	codes := []evidence.SourceState{
		{},
		{Commit: "h1", Tree: "t1"},
		{Commit: "h9", Tree: "t9", Changes: "dirty"},
	}
	for _, state := range []evidence.DeliveryState{evidence.DeliveryStatePROpen, evidence.DeliveryStateMerged} {
		r := Report{Version: 2, Delivery: &evidence.Delivery{State: state, Head: "h1", URL: url, Version: 2}}
		for _, now := range codes {
			if got := Standing(r, now); got.State != state {
				t.Errorf("Standing(%s) on %+v = %s, want it to stand", state, now, got.State)
			}
		}
	}
}

// No summary marks the next round of work without a report, so its landed
// delivery stands for its commit only, or while the worktree cannot be read.
func TestStandingOfDeliveredWorkWithoutAReport(t *testing.T) {
	for _, state := range []evidence.DeliveryState{evidence.DeliveryStatePROpen, evidence.DeliveryStateMerged} {
		for _, tt := range []struct {
			name string
			now  evidence.SourceState
			want evidence.DeliveryState
		}{
			{"its commit", codeA, state},
			{"edits not committed", editedA, state},
			{"the worktree cannot be read", evidence.SourceState{}, state},
			{"a new commit", codeB, evidence.DeliveryStateNone},
		} {
			if got := Standing(withoutReport(state), tt.now); got.State != tt.want {
				t.Errorf("Standing(%s) on %s = %s, want %s", state, tt.name, got.State, tt.want)
			}
		}
	}
}
