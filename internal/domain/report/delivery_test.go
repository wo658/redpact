package report

import (
	"errors"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/verdict"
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

func TestStateOfWithADelivery(t *testing.T) {
	newer := func(r Report) Report {
		r.Version = 2
		return r
	}
	tests := []struct {
		name string
		r    Report
		now  evidence.SourceState
		want State
	}{
		{name: "none", r: delivered(reviewed(), evidence.NotDelivered, ""), now: codeA, want: Review},
		{name: "queued", r: delivered(reviewed(), evidence.DeliveryQueued, ""), now: codeA, want: StateMerging},
		{name: "merging, even on other code", r: delivered(reviewed(), evidence.DeliveryMerging, ""), now: codeB, want: StateMerging},
		{name: "resolving", r: delivered(reviewed(), evidence.DeliveryResolving, ""), now: codeA, want: StateMerging},
		{name: "merged", r: delivered(reviewed(), evidence.DeliveryMerged, ""), now: codeA, want: StateMerged},
		{name: "merged stays when the code moves on", r: delivered(reviewed(), evidence.DeliveryMerged, ""), now: codeB, want: StateMerged},
		{name: "merged, then a new summary starts a new round", r: newer(delivered(reviewed(), evidence.DeliveryMerged, "")), now: codeB, want: Review},
		{name: "failed on its code", r: delivered(reviewed(), evidence.DeliveryFailed, evidence.ReasonTargetDirty), now: codeA, want: StateMergeFailed},
		{name: "failed, with edits not committed", r: delivered(reviewed(), evidence.DeliveryFailed, evidence.ReasonUncommitted), now: editedA, want: StateMergeFailed},
		{name: "failed, then other code", r: delivered(reviewed(), evidence.DeliveryFailed, evidence.ReasonTestsFailed), now: codeB, want: Review},
		{name: "failed, then a new summary", r: newer(delivered(reviewed(), evidence.DeliveryFailed, evidence.ReasonTestsFailed)), now: codeA, want: Review},
		{name: "failed, then a person asked for changes", r: withRequest(delivered(reviewed(), evidence.DeliveryFailed, evidence.ReasonTestsFailed), ""), now: codeA, want: Draft},
		{name: "failed, the worktree cannot be read", r: delivered(reviewed(), evidence.DeliveryFailed, evidence.ReasonCanceled), now: evidence.SourceState{}, want: Review},
		{name: "conflict with its change request", r: withRequest(delivered(reviewed(), evidence.DeliveryConflict, evidence.ReasonConflict), ByRedpact), now: codeA, want: StateMergeFailed},
		{name: "conflict, then the agent merged the base in", r: withRequest(delivered(reviewed(), evidence.DeliveryConflict, evidence.ReasonConflict), ByRedpact), now: codeB, want: Draft},
		{name: "conflict, then a new summary on new code", r: newer(delivered(reviewed(), evidence.DeliveryConflict, evidence.ReasonConflict)), now: codeB, want: Review},
		{name: "pushing", r: delivered(reviewed(), evidence.DeliveryPushing, ""), now: codeA, want: StateMerging},
		{name: "pull request open", r: delivered(reviewed(), evidence.DeliveryPROpen, ""), now: codeA, want: StatePROpen},
		{name: "pull request open stays when the code moves on", r: delivered(reviewed(), evidence.DeliveryPROpen, ""), now: codeB, want: StatePROpen},
		{name: "pull request open, then a new summary starts a new round", r: newer(delivered(reviewed(), evidence.DeliveryPROpen, "")), now: codeB, want: Review},
		{name: "pull request closed on its code", r: delivered(reviewed(), evidence.DeliveryFailed, evidence.ReasonPRClosed), now: codeA, want: StateMergeFailed},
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
	failed := delivered(reviewed(), evidence.DeliveryFailed, evidence.ReasonTargetMoved)
	if got := Standing(failed, codeA); got.State != evidence.DeliveryFailed || got.Reason != evidence.ReasonTargetMoved || got.Conflicts == nil {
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
	d := evidence.Delivery{State: evidence.DeliveryQueued, Head: codeA.Commit, Version: 1}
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
	ask := evidence.Delivery{State: evidence.DeliveryQueued, How: evidence.HowMerge, Into: "main"}
	conflicted := Conflicted(reviewed(), evidence.Delivery{State: evidence.DeliveryConflict, Head: codeA.Commit, Version: 1}, "merge main in", t2)
	tests := []struct {
		name    string
		r       Report
		version int
		now     evidence.SourceState
		wantErr error
	}{
		{name: "in review", r: reviewed(), version: 1, now: codeA},
		{name: "in review, edits not committed", r: reviewed(), version: 1, now: editedA},
		{name: "in review, code committed after the summary", r: reviewed(), version: 1, now: codeB},
		{name: "an older version than the person read", r: reviewed(), version: 0, now: codeA, wantErr: ErrVersionMismatch},
		{name: "no summary", r: Report{}, version: 0, now: codeA, wantErr: ErrNotReviewable},
		{name: "a person asked for changes", r: withRequest(reviewed(), ""), version: 1, now: codeA, wantErr: ErrNotReviewable},
		{name: "queued", r: delivered(reviewed(), evidence.DeliveryQueued, ""), version: 1, now: codeA, wantErr: ErrDelivering},
		{name: "resolving", r: delivered(reviewed(), evidence.DeliveryResolving, ""), version: 1, now: codeA, wantErr: ErrDelivering},
		{name: "merged", r: delivered(reviewed(), evidence.DeliveryMerged, ""), version: 1, now: codeA, wantErr: ErrNotReviewable},
		{name: "pushing", r: delivered(reviewed(), evidence.DeliveryPushing, ""), version: 1, now: codeA, wantErr: ErrDelivering},
		{name: "pull request open", r: delivered(reviewed(), evidence.DeliveryPROpen, ""), version: 1, now: codeA, wantErr: ErrNotReviewable},
		{name: "again after a failure that still stands", r: delivered(reviewed(), evidence.DeliveryFailed, evidence.ReasonTargetDirty), version: 1, now: codeA},
		{name: "again after a failure, on other code", r: delivered(reviewed(), evidence.DeliveryFailed, evidence.ReasonTestsFailed), version: 1, now: codeB},
		{name: "again after a conflict that still stands", r: conflicted, version: 1, now: codeA},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := RequestDelivery(tt.r, tt.version, tt.now, ask, t3)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			want := evidence.Delivery{State: evidence.DeliveryQueued, How: evidence.HowMerge, Into: "main", Head: tt.now.Commit, Version: 1, At: t3}
			if got.Delivery == nil || !reflect.DeepEqual(*got.Delivery, want) || got.UpdatedAt != t3 {
				t.Fatalf("delivery = %+v, updated %v; want %+v at %v", got.Delivery, got.UpdatedAt, want, t3)
			}
			if StateOf(got, tt.now) != StateMerging {
				t.Fatalf("state = %q, want merging", StateOf(got, tt.now))
			}
		})
	}
}

func TestConflictedFixAndLanded(t *testing.T) {
	d := evidence.Delivery{State: evidence.DeliveryConflict, How: evidence.HowMerge, Into: "main", Head: codeA.Commit, Reason: evidence.ReasonConflict, Conflicts: []string{"a.txt"}, Version: 1}
	r := Conflicted(delivered(reviewed(), evidence.DeliveryMerging, ""), d, "merge main in", t3)
	// The conflict stands for the delivery's code: the person may retry.
	if !Holds(r, *r.Delivery, codeA) || r.Delivery.State != evidence.DeliveryConflict || !r.Delivery.At.Equal(t3) || r.UpdatedAt != t3 {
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
	if _, err := RequestFix(delivered(reviewed(), evidence.DeliveryFailed, evidence.ReasonAgentFailed), codeA, t3); !errors.Is(err, ErrNoConflict) {
		t.Fatalf("fix of a failed delivery: %v, want ErrNoConflict", err)
	}
	// Tests the merge broke go to the merge agent like a conflict.
	broken, err := RequestFix(delivered(reviewed(), evidence.DeliveryFailed, evidence.ReasonTestsFailed), codeA, t3)
	if err != nil || broken.Delivery.State != evidence.DeliveryQueued || broken.Delivery.Reason != "" {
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
	if fixing.Delivery.State != evidence.DeliveryQueued || fixing.Delivery.Reason != "" || fixing.Delivery.Into != "main" || r.Delivery.State != evidence.DeliveryConflict {
		t.Fatalf("fixing = %+v (was %+v)", fixing.Delivery, r.Delivery)
	}

	merged := d
	merged.State, merged.Reason, merged.Commit = evidence.DeliveryMerged, "", "m1"
	person := append([]ChangeRequest{{ID: 7, Body: "by a person", Open: true}}, fixing.ChangeRequests...)
	fixing.ChangeRequests = person
	landed := Landed(fixing, merged, t3)
	if landed.Delivery.State != evidence.DeliveryMerged || landed.Delivery.Commit != "m1" {
		t.Fatalf("landed = %+v", landed.Delivery)
	}
	// Redpact's own request is answered by the merge; a person's is not.
	if !landed.ChangeRequests[0].Open || landed.ChangeRequests[1].Open || !fixing.ChangeRequests[1].Open {
		t.Fatalf("change requests after landing = %+v", landed.ChangeRequests)
	}
}

func TestInterrupted(t *testing.T) {
	for _, state := range []evidence.DeliveryState{evidence.DeliveryQueued, evidence.DeliveryMerging, evidence.DeliveryResolving} {
		got, changed := Interrupted(delivered(reviewed(), state, ""), t3)
		if !changed || got.Delivery.State != evidence.DeliveryFailed || got.Delivery.Reason != evidence.ReasonCanceled || !got.Delivery.At.Equal(t3) {
			t.Errorf("Interrupted(%s) = %+v, %v; want failed: canceled", state, got.Delivery, changed)
		}
	}
	for _, r := range []Report{reviewed(), delivered(reviewed(), evidence.DeliveryMerged, ""), delivered(reviewed(), evidence.DeliveryConflict, evidence.ReasonConflict)} {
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
	test := func(name, result string, state verdict.TestState) evidence.Test {
		return evidence.Test{Name: name, Result: result, State: state}
	}
	tests := []struct {
		name           string
		tests          []evidence.Test
		wantBroken     []string
		wantUnverified []string
	}{
		{name: "all passed", tests: []evidence.Test{test("unit", "passed", verdict.Healthy)}},
		{name: "the merge broke it", tests: []evidence.Test{test("unit", "failed", verdict.NewFailure), test("lint", "passed", verdict.Healthy)}, wantBroken: []string{"unit"}},
		{name: "the target has no result to compare with", tests: []evidence.Test{test("unit", "failed", verdict.Uncompared)}, wantBroken: []string{"unit"}},
		{name: "the target fails it too", tests: []evidence.Test{test("unit", "failed", verdict.BrokenOnBase)}},
		{name: "flaky", tests: []evidence.Test{test("unit", "failed", verdict.FlakyTest)}},
		{name: "a program is missing in the merge worktree", tests: []evidence.Test{test("web", "runner_failed", ""), test("unit", "passed", verdict.Healthy)}, wantUnverified: []string{"web"}},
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

func TestCarried(t *testing.T) {
	// The merge agent resolved a conflict with the base on the branch: the
	// worktree now holds the resolution commit, clean.
	resolved := evidence.SourceState{Commit: "m", Tree: "tm"}
	r := delivered(reviewed(), evidence.DeliveryPushing, "")
	if Holds(r, *r.Delivery, resolved) {
		t.Fatal("the delivery holds on the resolution before it is carried")
	}
	got := Carried(r, "m", t3)
	if !Holds(got, *got.Delivery, resolved) {
		t.Fatalf("delivery = %+v, want it to hold on the resolution commit", got.Delivery)
	}
	if Holds(got, *got.Delivery, codeB) {
		t.Fatal("the carried delivery holds on other code")
	}
	if r.Delivery.Head != codeA.Commit {
		t.Fatal("Carried changed the report it was given")
	}
	if got.UpdatedAt != t3 {
		t.Fatalf("updated = %v, want %v", got.UpdatedAt, t3)
	}
	if none := Carried(Report{Version: 1}, "m", t3); none.Delivery != nil {
		t.Fatal("Carried made a delivery")
	}
}

// Follow reads no worktree to find open pull requests: a delivered pull
// request or merge must stand on what was stored, whatever code the
// worktree holds or whether it can be read at all.
func TestStandingOfADeliveredVersionIgnoresTheCode(t *testing.T) {
	const url = "https://github.com/acme/shop/pull/1"
	codes := []evidence.SourceState{
		{},
		{Commit: "h1", Tree: "t1"},
		{Commit: "h9", Tree: "t9", Changes: "dirty"},
	}
	for _, state := range []evidence.DeliveryState{evidence.DeliveryPROpen, evidence.DeliveryMerged} {
		r := Report{Version: 2, Delivery: &evidence.Delivery{State: state, Head: "h1", URL: url, Version: 2}}
		for _, now := range codes {
			if got := Standing(r, now); got.State != state {
				t.Errorf("Standing(%s) on %+v = %s, want it to stand", state, now, got.State)
			}
		}
	}
}
