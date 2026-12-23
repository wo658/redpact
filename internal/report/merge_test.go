package report

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/runner"
)

// The runtime merges through these; a mismatch fails here.
var (
	_ MergeGit    = git.CLI{}
	_ MergeAgents = (*agent.Launcher)(nil)
)

func TestRequestRefusals(t *testing.T) {
	tests := []struct {
		name     string
		checkout string
		how      evidence.How
		into     string
		setup    func(h *mergeHarness)
		want     MergeCode
	}{
		{name: "no way of delivering", checkout: mergeID, how: "", into: "main", want: MergeInvalid},
		{name: "an unknown way", checkout: mergeID, how: "rebase", into: "main", want: MergeInvalid},
		{name: "an unknown checkout", checkout: evidence.CheckoutID("/wt/none"), how: "merge", into: "main", want: MergeNotFound},
		{name: "no target", checkout: mergeID, how: "merge", into: "", want: MergeInvalid},
		{name: "its own branch", checkout: mergeID, how: "merge", into: "feature", want: MergeInvalid},
		{name: "not a local branch", checkout: mergeID, how: "merge", into: "origin/main", want: MergeInvalid},
		{
			name: "a detached worktree", checkout: mergeID, how: "merge", into: "main", want: MergeInvalid,
			setup: func(h *mergeHarness) { h.checkouts[0].Branch = "" },
		},
		{
			name: "a person asked for changes", checkout: mergeID, how: "merge", into: "main", want: NotReviewable,
			setup: func(h *mergeHarness) {
				r := mergeReviewed(mergeCodeA)
				r.ChangeRequests = []ChangeRequest{{ID: 1, Body: "rename it", Open: true, Version: 1}}
				h.reports.reports[mergeID] = r
			},
		},
		{
			name: "a newer summary than the person read", checkout: mergeID, how: "merge", into: "main", want: VersionMismatch,
			setup: func(h *mergeHarness) {
				r := mergeReviewed(mergeCodeA)
				r.Version = 2
				h.reports.reports[mergeID] = r
			},
		},
		{
			name: "already merged", checkout: mergeID, how: "merge", into: "main", want: NotReviewable,
			setup: func(h *mergeHarness) {
				r := mergeReviewed(mergeCodeA)
				r.Delivery = &evidence.Delivery{State: evidence.DeliveryStateMerged, Into: "main", Version: 1}
				h.reports.reports[mergeID] = r
			},
		},
		{
			name: "already queued", checkout: mergeID, how: "merge", into: "main", want: Delivering,
			setup: func(h *mergeHarness) {
				r := mergeReviewed(mergeCodeA)
				r.Delivery = &evidence.Delivery{State: evidence.DeliveryStateQueued, Into: "main", Version: 1}
				h.reports.reports[mergeID] = r
			},
		},
		{
			name: "a runtime that is stopping", checkout: mergeID, how: "merge", into: "main", want: MergeClosed,
			setup: func(h *mergeHarness) { h.Close() },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newMergeHarness(t)
			if tt.setup != nil {
				tt.setup(h)
			}
			before := h.delivery(mergeID)
			_, err := h.Request(context.Background(), tt.checkout, Ask{Version: 1, How: tt.how, Into: tt.into})
			var refused *MergeError
			if !errors.As(err, &refused) || refused.Code != tt.want {
				t.Fatalf("Request error = %v, want %s", err, tt.want)
			}
			h.Close()
			if after := h.delivery(mergeID); !reflect.DeepEqual(after, before) {
				t.Fatalf("a refused request changed the delivery to %+v", after)
			}
			if got := h.events.states(mergeID); len(got) != 0 {
				t.Fatalf("events = %v, want none", got)
			}
			if len(h.git.did("merge")) != 0 {
				t.Fatal("a refused request was merged")
			}
		})
	}
}

func TestDeliveryLands(t *testing.T) {
	h := newMergeHarness(t)
	base, other := "main", "release"
	ready := evidence.Verdict{State: evidence.StateReady, Reasons: []evidence.Reason{}}
	queued := 1
	h.checkouts = append(h.checkouts,
		evidence.Checkout{ID: "bbbbbbbbbbbb", Repo: repo, Path: "/wt/untested", Branch: "untested", Base: &base},
		evidence.Checkout{ID: "cccccccccccc", Repo: repo, Path: "/wt/onrelease", Branch: "hotfix", Base: &other, Verdict: &ready},
		evidence.Checkout{ID: "dddddddddddd", Repo: "/elsewhere", Path: "/wt/elsewhere", Branch: "x", Base: &base, Verdict: &ready},
		evidence.Checkout{ID: "eeeeeeeeeeee", Repo: repo, Path: "/wt/waiting", Branch: "waiting", Base: &base, Verdict: &ready, QueuePosition: &queued},
		evidence.Checkout{ID: "ffffffffffff", Repo: repo, Path: repo, Branch: "main", Base: &base, Verdict: &ready},
	)
	h.deps.Checkouts = h.checkouts

	first, err := h.Request(context.Background(), mergeID, Ask{Version: 1, How: "merge", Into: "main"})
	if err != nil {
		t.Fatalf("Request: %v", err)
	}
	if first.State != evidence.DeliveryStateQueued || first.How != "merge" || first.Into != "main" || first.Head != "h1" || first.Version != 1 || first.Conflicts == nil {
		t.Fatalf("answer = %+v, want the queued delivery of h1 into main", first)
	}
	h.Close()

	want := evidence.Delivery{State: evidence.DeliveryStateMerged, How: "merge", Into: "main", Head: "h1", Commit: "m1", Conflicts: []string{}, Version: 1, At: mergeT0}
	if got := h.delivery(mergeID); !reflect.DeepEqual(got, want) {
		t.Fatalf("delivery = %+v\nwant       %+v", got, want)
	}
	if h.state(mergeID) != evidence.ReportStateMerged || h.git.branch("main") != "m1" {
		t.Fatalf("state %q, main at %s; want merged and main at the merge commit", h.state(mergeID), h.git.branch("main"))
	}
	wantCalls := []string{
		"worktree /repo " + mergePath + " at m0",
		"merge h1 in " + mergePath,
		"commit Merge branch 'feature' into main",
		"update-ref main m1 from m0",
	}
	if got := h.git.did(""); !reflect.DeepEqual(got, wantCalls) {
		t.Fatalf("git calls = %q\nwant        %q", got, wantCalls)
	}
	if got, want := h.events.states(mergeID), []string{"queued/merging", "merging/merging", "merged/merged"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("merge.state events = %v, want %v", got, want)
	}
	for _, e := range h.events.list {
		if e.Type != evidence.MergeState || !e.At.Equal(mergeT0) || e.Delivery == nil || e.Delivery.Conflicts == nil {
			t.Fatalf("event = %+v", e)
		}
	}
	if len(h.agents.starts()) != 0 || len(h.reports.requests(mergeID)) != 0 {
		t.Fatal("a clean merge started an agent or asked for changes")
	}
}

func TestDeliveryOutcomes(t *testing.T) {

	tests := []struct {
		name        string
		autoResolve bool
		setup       func(h *mergeHarness)
		wantState   evidence.DeliveryState
		wantReason  evidence.DeliveryReason
		wantDetail  string
		wantReport  evidence.ReportState
		// wantMain is where main ends; "m0" means nothing moved.
		wantMain string
		check    func(t *testing.T, h *mergeHarness, d evidence.Delivery)
	}{
		{
			name:      "the target already holds the work",
			setup:     func(h *mergeHarness) { h.git.merged["h1"] = true },
			wantState: evidence.DeliveryStateMerged, wantReport: evidence.ReportStateMerged, wantMain: "m0",
			check: func(t *testing.T, h *mergeHarness, d evidence.Delivery) {
				if d.Commit != "" || len(h.git.did("merge")) != 0 {
					t.Fatalf("delivery %+v, merges %v; want no commit or merge", d, h.git.did("merge"))
				}
			},
		},
		{
			name: "the code moved on while the delivery waited",
			setup: func(h *mergeHarness) {
				h.reports.onStored = func(n int) {
					if n == 1 {
						h.git.set(func() { h.git.source[feature] = mergeCodeB })
					}
				}
			},
			wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonStale,
			// The failure stands for the code it was asked for only.
			wantReport: evidence.ReportStateReview, wantMain: "m0",
		},
		{
			// Only commits are merged; edits not committed stay in the
			// worktree.
			name: "changes not committed are left out",
			setup: func(h *mergeHarness) {
				h.git.source[feature] = evidence.SourceState{Commit: "h1", Changes: "x", Tree: "tree-dirty"}
			},
			wantState: evidence.DeliveryStateMerged, wantReport: evidence.ReportStateMerged, wantMain: "m1",
			check: func(t *testing.T, _ *mergeHarness, d evidence.Delivery) {
				if d.Head != "h1" {
					t.Fatalf("delivered head = %q, want h1", d.Head)
				}
			},
		},
		{
			name:      "a conflict goes back to the checkout's agent",
			setup:     func(h *mergeHarness) { h.git.conflicts = []string{"a.txt", "dir/b.txt"} },
			wantState: evidence.DeliveryStateConflict, wantReason: evidence.DeliveryReasonConflict, wantReport: evidence.ReportStateMergeFailed, wantMain: "m0",
			check: func(t *testing.T, h *mergeHarness, d evidence.Delivery) {
				if !reflect.DeepEqual(d.Conflicts, []string{"a.txt", "dir/b.txt"}) {
					t.Fatalf("conflicts = %v", d.Conflicts)
				}
				asked := h.reports.requests(mergeID)
				if len(asked) != 1 || !asked[0].Open || asked[0].By != ByRedpact {
					t.Fatalf("change requests = %+v, want one open request by Redpact", asked)
				}
				for _, want := range []string{"a.txt", "dir/b.txt", "main", "redpact test"} {
					if !strings.Contains(asked[0].Body, want) {
						t.Fatalf("change request %q does not name %q", asked[0].Body, want)
					}
				}
				// The conflict stands for the delivery's code, so the person
				// can retry; no agent starts unasked.
				if h.state(mergeID) != evidence.ReportStateMergeFailed || len(h.agents.starts()) != 0 {
					t.Fatal("the conflict does not stand, or an agent was started unasked")
				}
			},
		},
		{
			name:      "the merge is refused for another reason",
			setup:     func(h *mergeHarness) { h.git.mergeErr = errors.New("refusing to merge unrelated histories") },
			wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonInternal, wantDetail: "refusing to merge unrelated histories",
			wantReport: evidence.ReportStateMergeFailed, wantMain: "m0",
		},
		{
			name: "the target moves once",
			setup: func(h *mergeHarness) {
				h.git.beforeLand = func(n int) {
					if n == 1 {
						h.git.set(func() { h.git.branches["main"] = "moved" })
					}
				}
			},
			wantState: evidence.DeliveryStateMerged, wantReport: evidence.ReportStateMerged, wantMain: "m2",
			check: func(t *testing.T, h *mergeHarness, d evidence.Delivery) {
				// The second attempt starts from where the target is now.
				if got := h.git.did("worktree"); len(got) != 2 || !strings.HasSuffix(got[1], "at moved") {
					t.Fatalf("merge worktree resets = %v", got)
				}
				if d.Commit != "m2" {
					t.Fatalf("delivery = %+v, want the second attempt's commit", d)
				}
			},
		},
		{
			name: "the target keeps moving",
			setup: func(h *mergeHarness) {
				h.git.beforeLand = func(n int) {
					h.git.set(func() { h.git.branches["main"] = strings.Repeat("x", n) })
				}
			},
			wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonTargetMoved, wantDetail: "3 times",
			wantReport: evidence.ReportStateMergeFailed, wantMain: "xxx",
		},
		{
			name: "the target is checked out with uncommitted changes",
			setup: func(h *mergeHarness) {
				h.git.checkedOut["main"] = repo
				h.git.dirty[repo] = true
			},
			wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonTargetDirty, wantDetail: repo,
			wantReport: evidence.ReportStateMergeFailed, wantMain: "m0",
			check: func(t *testing.T, h *mergeHarness, _ evidence.Delivery) {
				if len(h.git.did("ff")) != 0 || len(h.git.did("update-ref")) != 0 {
					t.Fatal("the dirty target was moved")
				}
			},
		},
		{
			name:      "the target is checked out and clean",
			setup:     func(h *mergeHarness) { h.git.checkedOut["main"] = repo },
			wantState: evidence.DeliveryStateMerged, wantReport: evidence.ReportStateMerged, wantMain: "m1",
			check: func(t *testing.T, h *mergeHarness, _ evidence.Delivery) {
				// Its worktree is fast-forwarded instead of moving the
				// reference under it.
				if got := h.git.did("ff"); !reflect.DeepEqual(got, []string{"ff /repo to m1"}) || len(h.git.did("update-ref")) != 0 {
					t.Fatalf("fast-forwards %v, update-refs %v", got, h.git.did("update-ref"))
				}
			},
		},
		{
			name: "the merge agent resolves the conflict", autoResolve: true,
			setup: func(h *mergeHarness) {
				h.git.conflicts = []string{"a.txt", "b.txt"}
				h.git.touched = []string{"a.txt", "b.txt"}
			},
			wantState: evidence.DeliveryStateMerged, wantReport: evidence.ReportStateMerged, wantMain: "m1",
			check: func(t *testing.T, h *mergeHarness, d evidence.Delivery) {
				// The resolved paths stay on the delivery, with the agent.
				if !reflect.DeepEqual(d.Conflicts, []string{"a.txt", "b.txt"}) || d.AgentID != "agent-1" {
					t.Fatalf("delivery = %+v, want the resolved paths and the agent", d)
				}
				starts := h.agents.starts()
				wantSpec := agent.Spec{Role: evidence.RoleMerge, Harness: evidence.HarnessClaude, Worktree: mergePath, GitDir: "/repo/.git", Home: "/Users/me", DataDir: "/Users/me/.redpact", Plugin: "/cache/plugin/merge"}
				if len(starts) != 1 || starts[0].Checkout != mergeID || starts[0].Spec != wantSpec {
					t.Fatalf("agent starts = %+v, want one merge agent in the merge worktree", starts)
				}
				for _, want := range []string{"a.txt", "b.txt", "feature", "main"} {
					if !strings.Contains(starts[0].Prompt, want) {
						t.Fatalf("prompt %q does not name %q", starts[0].Prompt, want)
					}
				}
				// Redpact stages the conflicted files itself.
				if got := h.git.did("stage"); !reflect.DeepEqual(got, []string{"stage a.txt,b.txt"}) {
					t.Fatalf("staged = %v", got)
				}
				if len(h.reports.requests(mergeID)) != 0 {
					t.Fatal("a change request was added although the agent resolved the conflict")
				}
				// The code the agent wrote is tested: the run shows as its own step.
				want := []string{"queued/merging", "merging/merging", "resolving/merging", "resolving/merging", "merging/merging", "merging/merging", "merged/merged"}
				if got := h.events.states(mergeID); !reflect.DeepEqual(got, want) {
					t.Fatalf("merge.state events = %v, want %v", got, want)
				}
			},
		},
		{
			name: "the merge agent does not finish", autoResolve: true,
			setup: func(h *mergeHarness) {
				h.git.conflicts = []string{"a.txt"}
				h.agents.state = evidence.AgentStateFailed
			},
			wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonAgentFailed, wantDetail: "failed",
			wantReport: evidence.ReportStateMergeFailed, wantMain: "m0",
		},
		{
			name: "the agent CLI is not signed in", autoResolve: true,
			setup: func(h *mergeHarness) {
				h.git.conflicts = []string{"a.txt"}
				h.agents.state = evidence.AgentStateNotSignedIn
			},
			wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonAgentFailed, wantDetail: "not_signed_in",
			wantReport: evidence.ReportStateMergeFailed, wantMain: "m0",
		},
		{
			name: "the merge agent cannot be started", autoResolve: true,
			setup: func(h *mergeHarness) {
				h.git.conflicts = []string{"a.txt"}
				h.agents.startErr = &agent.Error{Code: agent.Busy, Err: errors.New("already running")}
			},
			wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonAgentFailed, wantDetail: "already running",
			wantReport: evidence.ReportStateMergeFailed, wantMain: "m0",
		},
		{
			name: "the merge agent leaves conflict markers", autoResolve: true,
			setup: func(h *mergeHarness) {
				h.git.conflicts = []string{"a.txt", "b.txt"}
				h.agents.work = func() {
					h.git.set(func() { h.git.markers, h.git.touched = []string{"b.txt"}, []string{"a.txt", "b.txt"} })
				}
			},
			wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonAgentFailed, wantDetail: "b.txt",
			wantReport: evidence.ReportStateMergeFailed, wantMain: "m0",
			check: func(t *testing.T, h *mergeHarness, d evidence.Delivery) {
				if len(h.git.did("stage")) != 0 || d.AgentID != "agent-1" || len(d.Conflicts) != 2 {
					t.Fatalf("staged %v, delivery %+v", h.git.did("stage"), d)
				}
			},
		},
		{
			name: "the merge agent leaves a path unmerged", autoResolve: true,
			setup: func(h *mergeHarness) {
				h.git.conflicts = []string{"a.txt", "gone.txt"}
				h.agents.work = func() { h.git.set(func() { h.git.unmerged = []string{"gone.txt"} }) }
			},
			wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonAgentFailed, wantDetail: "gone.txt",
			wantReport: evidence.ReportStateMergeFailed, wantMain: "m0",
		},
		{
			name: "the merge agent changes a file that did not conflict", autoResolve: true,
			setup: func(h *mergeHarness) {
				h.git.conflicts = []string{"a.txt"}
				h.agents.work = func() { h.git.set(func() { h.git.touched = []string{"a.txt", "tests/unit_test.go", "new.txt"} }) }
			},
			wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonAgentOverreach, wantDetail: "new.txt, tests/unit_test.go",
			wantReport: evidence.ReportStateMergeFailed, wantMain: "m0",
			check: func(t *testing.T, h *mergeHarness, _ evidence.Delivery) {
				if len(h.git.did("stage")) != 0 {
					t.Fatal("refused work was staged")
				}
			},
		},
		{
			name: "the merge worktree no longer names the repository", autoResolve: true,
			setup: func(h *mergeHarness) {
				h.git.conflicts = []string{"a.txt"}
				h.agents.work = func() { h.git.set(func() { h.git.verifyErr = errors.New("its .git names another Git folder") }) }
			},
			wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonAgentFailed, wantDetail: "another Git folder",
			wantReport: evidence.ReportStateMergeFailed, wantMain: "m0",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newMergeHarness(t)
			tt.setup(h)
			d := h.deliver(t, tt.autoResolve)
			if d.State != tt.wantState || d.Reason != tt.wantReason || !strings.Contains(d.Detail, tt.wantDetail) {
				t.Fatalf("delivery = %s: %s (%q); want %s: %s with %q", d.State, d.Reason, d.Detail, tt.wantState, tt.wantReason, tt.wantDetail)
			}
			if got := h.state(mergeID); got != tt.wantReport {
				t.Fatalf("report state = %q, want %q", got, tt.wantReport)
			}
			if got := h.git.branch("main"); got != tt.wantMain {
				t.Fatalf("main at %s, want %s", got, tt.wantMain)
			}
			states := h.events.states(mergeID)
			if last := states[len(states)-1]; last != string(tt.wantState)+"/"+string(tt.wantReport) {
				t.Fatalf("last merge.state = %s (all %v)", last, states)
			}
			if d.State != evidence.DeliveryStateMerged {
				// Nothing was landed, and the attempt is cleaned away.
				if len(h.git.did("clean")) == 0 && len(h.git.did("worktree")) > 0 {
					t.Fatalf("the merge worktree was not cleaned: %v", h.git.did(""))
				}
			}
			if tt.check != nil {
				tt.check(t, h, d)
			}
		})
	}
}

// One delivery per repository at a time, in the order they were asked for,
// so each is merged on what the one before it left.
func TestDeliveriesOfARepositoryTakeTurns(t *testing.T) {
	h := newMergeHarness(t)
	hold, started := make(chan struct{}), make(chan struct{}, 1)
	h.git.beforeLand = func(n int) {
		if n == 1 {
			started <- struct{}{}
			<-hold
		}
	}
	ctx := context.Background()
	if _, err := h.Request(ctx, mergeID, Ask{Version: 1, How: "merge", Into: "main"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Request(ctx, secondID, Ask{Version: 1, How: "merge", Into: "main"}); err != nil {
		t.Fatal(err)
	}
	<-started
	if d := h.delivery(mergeID); d.State != evidence.DeliveryStateMerging {
		t.Fatalf("first delivery = %+v, want merging", d)
	}
	// While the first is merged the second waits, and neither is taken
	// twice.
	if d := h.delivery(secondID); d.State != evidence.DeliveryStateQueued || h.state(secondID) != evidence.ReportStateMerging {
		t.Fatalf("second delivery = %+v (%s), want queued", d, h.state(secondID))
	}
	for _, checkout := range []string{mergeID, secondID} {
		var refused *MergeError
		if _, err := h.Request(ctx, checkout, Ask{Version: 1, How: "merge", Into: "main"}); !errors.As(err, &refused) || refused.Code != Delivering {
			t.Fatalf("second request for %s: %v, want %s", checkout, err, Delivering)
		}
	}
	close(hold)
	h.Close()

	if h.delivery(mergeID).Commit != "m1" || h.delivery(secondID).Commit != "m2" || h.git.branch("main") != "m2" {
		t.Fatalf("deliveries %+v and %+v, main at %s", h.delivery(mergeID), h.delivery(secondID), h.git.branch("main"))
	}
	resets := h.git.did("worktree")
	if len(resets) != 2 || !strings.HasSuffix(resets[0], "at m0") || !strings.HasSuffix(resets[1], "at m1") {
		t.Fatalf("merge worktree resets = %v, want the second on the first's merge", resets)
	}
}

// A delivery that landed nothing may be asked for again while it still
// stands for the code.
func TestRetryAfterAFailure(t *testing.T) {
	h := newMergeHarness(t)
	h.git.checkedOut["main"] = repo
	h.git.dirty[repo] = true
	ctx := context.Background()
	if _, err := h.Request(ctx, mergeID, Ask{Version: 1, How: "merge", Into: "main"}); err != nil {
		t.Fatal(err)
	}
	h.wait()
	if d := h.delivery(mergeID); d.Reason != evidence.DeliveryReasonTargetDirty || h.state(mergeID) != evidence.ReportStateMergeFailed {
		t.Fatalf("delivery = %+v (%s)", d, h.state(mergeID))
	}
	h.git.set(func() { h.git.dirty[repo] = false })
	again, err := h.Request(ctx, mergeID, Ask{Version: 1, How: "merge", Into: "main"})
	if err != nil || again.State != evidence.DeliveryStateQueued || again.Reason != "" {
		t.Fatalf("second request = %+v, %v; want it queued", again, err)
	}
	h.Close()
	if d := h.delivery(mergeID); d.State != evidence.DeliveryStateMerged || h.git.branch("main") != "m1" {
		t.Fatalf("delivery = %+v, main at %s", d, h.git.branch("main"))
	}
}

func TestFix(t *testing.T) {
	ctx := context.Background()
	code := func(err error) MergeCode {
		var refused *MergeError
		if errors.As(err, &refused) {
			return refused.Code
		}
		return ""
	}

	t.Run("refusals", func(t *testing.T) {
		h := newMergeHarness(t)
		if _, err := h.Fix(ctx, evidence.CheckoutID("/wt/none")); code(err) != MergeNotFound {
			t.Fatalf("unknown checkout: %v", err)
		}
		if _, err := h.Fix(ctx, mergeID); code(err) != NoConflict {
			t.Fatalf("no delivery: %v, want %s", err, NoConflict)
		}
		h.git.checkedOut["main"] = repo
		h.git.dirty[repo] = true
		if _, err := h.Request(ctx, mergeID, Ask{Version: 1, How: "merge", Into: "main"}); err != nil {
			t.Fatal(err)
		}
		h.wait()
		if _, err := h.Fix(ctx, mergeID); code(err) != NoConflict {
			t.Fatalf("a failed delivery: %v, want %s", err, NoConflict)
		}
	})

	t.Run("a pull request's conflict stays with the checkout's own agent", func(t *testing.T) {
		h := newMergeHarness(t)
		r := mergeReviewed(mergeCodeA)
		r.Delivery = &evidence.Delivery{State: evidence.DeliveryStateConflict, How: "pr", Into: "main", Head: "h1", Conflicts: []string{"a.txt"}, Version: 1}
		h.reports.reports[mergeID] = r
		if _, err := h.Fix(ctx, mergeID); code(err) != NoConflict {
			t.Fatalf("Fix = %v, want %s", err, NoConflict)
		}
		if starts := h.agents.starts(); len(starts) != 0 {
			t.Fatalf("agents = %+v, want none", starts)
		}
	})

	conflicted := func(t *testing.T) *mergeHarness {
		h := newMergeHarness(t)
		h.git.conflicts = []string{"a.txt"}
		h.git.touched = []string{"a.txt"}
		if _, err := h.Request(ctx, mergeID, Ask{Version: 1, How: "merge", Into: "main"}); err != nil {
			t.Fatal(err)
		}
		h.wait()
		if d := h.delivery(mergeID); d.State != evidence.DeliveryStateConflict {
			t.Fatalf("delivery = %+v, want a conflict", d)
		}
		return h
	}

	t.Run("launch errors come back as they are", func(t *testing.T) {
		for _, launchCode := range []agent.Code{agent.Busy, agent.NotSupported, agent.Invalid} {
			h := conflicted(t)
			h.agents.checkErr = &agent.Error{Code: launchCode, Err: errors.New("no")}
			if _, err := h.Fix(ctx, mergeID); code(err) != MergeCode(launchCode) {
				t.Fatalf("Fix error = %v, want %s", err, launchCode)
			}
			if d := h.delivery(mergeID); d.State != evidence.DeliveryStateConflict {
				t.Fatalf("a refused fix changed the delivery to %+v", d)
			}
		}
	})

	t.Run("the conflict no longer stands", func(t *testing.T) {
		h := conflicted(t)
		h.git.set(func() { h.git.source[feature] = mergeCodeB })
		if _, err := h.Fix(ctx, mergeID); code(err) != NoConflict {
			t.Fatalf("Fix on other code: %v, want %s", err, NoConflict)
		}
	})

	t.Run("the agent resolves it", func(t *testing.T) {
		h := conflicted(t)
		d, err := h.Fix(ctx, mergeID)
		if err != nil || d.State != evidence.DeliveryStateQueued || d.Into != "main" {
			t.Fatalf("Fix = %+v, %v; want the delivery queued again", d, err)
		}
		// The check asked about the agent that will be started.
		if len(h.agents.checked) != 1 || h.agents.checked[0].Checkout != mergeID || h.agents.checked[0].Spec.Worktree != mergePath {
			t.Fatalf("checked = %+v", h.agents.checked)
		}
		h.Close()
		got := h.delivery(mergeID)
		if got.State != evidence.DeliveryStateMerged || got.AgentID != "agent-1" || !reflect.DeepEqual(got.Conflicts, []string{"a.txt"}) || h.git.branch("main") != "m1" {
			t.Fatalf("delivery = %+v, main at %s", got, h.git.branch("main"))
		}
		// The merge answered the change request the conflict added.
		if asked := h.reports.requests(mergeID); len(asked) != 1 || asked[0].Open {
			t.Fatalf("change requests = %+v, want Redpact's closed", asked)
		}
	})
}

// A runtime that starts finds what the one before it left undone.
func TestMergeRecover(t *testing.T) {
	h := newMergeHarness(t)
	for checkout, state := range map[string]evidence.DeliveryState{mergeID: evidence.DeliveryStateResolving, secondID: evidence.DeliveryStateQueued} {
		r := h.reports.reports[checkout]
		r.Delivery = &evidence.Delivery{State: state, How: "merge", Into: "main", Head: r.Summary.Source.Commit, Version: 1}
		h.reports.reports[checkout] = r
	}
	h.Recover(context.Background())
	h.Close()
	if got, want := h.git.did("merge"), []string{"merge h1 in " + mergePath, "merge h2 in " + mergePath}; !reflect.DeepEqual(got, want) {
		t.Fatalf("restored merge order = %v, want %v", got, want)
	}
	for _, checkout := range []string{mergeID, secondID} {
		if d := h.delivery(checkout); d.State != evidence.DeliveryStateMerged {
			t.Fatalf("recovered delivery of %s = %+v, want merged", checkout, d)
		}
	}
}

// Work put on its base branch outside Redpact closes its report as merged,
// so a report does not wait with nothing left to merge.
func TestSettleClosesWorkAlreadyOnItsBase(t *testing.T) {
	h := newMergeHarness(t)
	h.git.merged["h1"] = true
	h.reports.reports[mergeID] = Report{Version: 1, Summary: &Summary{Text: "done", At: mergeT0, Source: mergeCodeA}}

	var ended []string
	h.deps.OnMerged = func(_ context.Context, checkout string) { ended = append(ended, checkout) }
	h.Settle(context.Background())
	if !slices.Equal(ended, []string{mergeID}) {
		t.Fatalf("merged checkout notifications = %v", ended)
	}

	d := h.delivery(mergeID)
	if d.State != evidence.DeliveryStateMerged || d.Into != "main" || d.Head != "h1" || d.Commit != "" || d.Version != 1 {
		t.Fatalf("delivery = %+v, want merged into main with no new commit", d)
	}
	if h.state(mergeID) != evidence.ReportStateMerged {
		t.Fatalf("report state = %q, want merged", h.state(mergeID))
	}
	// Work that is not on its base yet is left as it is.
	if h.state(secondID) != evidence.ReportStateReview {
		t.Fatalf("second report = %q, want it still in review", h.state(secondID))
	}
}

// The merged code is tested only when it is not the code that was tested
// and read, and only the delivered checkout's tests run.
func TestMergedCodeIsTested(t *testing.T) {
	moved := func(h *mergeHarness) { h.git.held = map[string]bool{} }
	tests := []struct {
		name        string
		autoResolve bool
		setup       func(h *mergeHarness)
		wantState   evidence.DeliveryState
		wantReason  evidence.DeliveryReason
		wantRuns    int
		wantAgents  int
		check       func(t *testing.T, h *mergeHarness, d evidence.Delivery)
	}{
		{
			name:      "the target did not move: the merged code is the code the person read",
			wantState: evidence.DeliveryStateMerged, wantRuns: 0,
		},
		{
			name: "the target moved and the merged code passes", setup: moved,
			wantState: evidence.DeliveryStateMerged, wantRuns: 1,
			check: func(t *testing.T, h *mergeHarness, d evidence.Delivery) {
				run := h.recorder.runs()[0]
				if run.Dir != mergePath || run.Checkout != mergeID || run.Purpose != evidence.PurposeMerge || len(run.Env) == 0 {
					t.Fatalf("run request = %+v, want the merge worktree for %s with purpose merge", run, mergeID)
				}
				want := runner.Ref{Repo: repo, Branch: "main", Commit: "m0", Tree: "tree-of-m0"}
				if got := h.recorder.bases[0]; got != want {
					t.Fatalf("compared with %+v, want %+v", got, want)
				}
				if d.RunID != "run-1" || d.Detail != "" {
					t.Fatalf("delivery = %+v, want run-1 and no detail", d)
				}
			},
		},
		{
			name: "a test that cannot start there is noted, not refused",
			setup: func(h *mergeHarness) {
				moved(h)
				h.recorder.results = [][]evidence.Test{{{Name: "unit", Result: "passed", State: evidence.TestStateHealthy}, {Name: "web", Result: "runner_failed"}}}
			},
			wantState: evidence.DeliveryStateMerged, wantRuns: 1,
			check: func(t *testing.T, _ *mergeHarness, d evidence.Delivery) {
				if !strings.Contains(d.Detail, "web") {
					t.Fatalf("detail = %q, want it to name web as not verified", d.Detail)
				}
			},
		},
		{
			name: "a failure the target has too does not refuse the merge",
			setup: func(h *mergeHarness) {
				moved(h)
				h.recorder.results = [][]evidence.Test{{{Name: "unit", Result: "failed", State: evidence.TestStateBrokenOnBase}}}
			},
			wantState: evidence.DeliveryStateMerged, wantRuns: 1,
		},
		{
			name: "a broken test goes back to the checkout's agent when asked to stop",
			setup: func(h *mergeHarness) {
				moved(h)
				h.recorder.results = [][]evidence.Test{broke}
			},
			wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonTestsFailed, wantRuns: 1,
			check: func(t *testing.T, h *mergeHarness, d evidence.Delivery) {
				asked := h.reports.requests(mergeID)
				if len(asked) != 1 || !asked[0].Open || asked[0].By != ByRedpact || !strings.Contains(asked[0].Body, "unit") || !strings.Contains(asked[0].Body, "main") {
					t.Fatalf("change requests = %+v, want one by Redpact naming unit and main", asked)
				}
				if !strings.Contains(d.Detail, "unit") || d.RunID != "run-1" || len(h.git.did("commit")) != 0 {
					t.Fatalf("delivery = %+v, commits %v; want unit named and nothing committed", d, h.git.did("commit"))
				}
			},
		},
		{
			name: "the merge agent fixes a broken test", autoResolve: true,
			setup: func(h *mergeHarness) {
				moved(h)
				h.recorder.results = [][]evidence.Test{broke}
				h.git.touched = []string{"internal/report_test.go"}
			},
			wantState: evidence.DeliveryStateMerged, wantRuns: 2, wantAgents: 1,
			check: func(t *testing.T, h *mergeHarness, d evidence.Delivery) {
				prompt := h.agents.starts()[0].Prompt
				for _, want := range []string{"unit", "go test ./...", "TestSubmit", "not enough arguments"} {
					if !strings.Contains(prompt, want) {
						t.Fatalf("agent prompt does not name %q:\n%s", want, prompt)
					}
				}
				if got := h.git.did("stage"); !reflect.DeepEqual(got, []string{"stage internal/report_test.go"}) {
					t.Fatalf("staged %v, want what the agent changed", got)
				}
				if d.AgentID != "agent-1" || d.RunID != "run-2" || !strings.Contains(d.Detail, "internal/report_test.go") {
					t.Fatalf("delivery = %+v, want the agent, the second run and the changed path", d)
				}
				if got := h.events.states(mergeID); !slices.Contains(got, "resolving/merging") {
					t.Fatalf("merge.state events = %v, want resolving", got)
				}
			},
		},
		{
			name: "the merge agent cannot fix it", autoResolve: true,
			setup: func(h *mergeHarness) {
				moved(h)
				h.recorder.results = [][]evidence.Test{broke, broke}
				h.git.touched = []string{"calc.go"}
			},
			wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonTestsFailed, wantRuns: 2, wantAgents: 1,
			check: func(t *testing.T, h *mergeHarness, d evidence.Delivery) {
				if len(h.reports.requests(mergeID)) != 1 || len(h.git.did("commit")) != 0 || h.git.branch("main") != "m0" {
					t.Fatal("a merge the agent could not fix asked no change, or landed")
				}
			},
		},
		{
			name: "the merge agent leaves conflict markers", autoResolve: true,
			setup: func(h *mergeHarness) {
				moved(h)
				h.recorder.results = [][]evidence.Test{broke}
				h.git.touched = []string{"calc.go"}
				h.git.markers = []string{"calc.go"}
			},
			wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonAgentFailed, wantRuns: 1, wantAgents: 1,
		},
		{
			name: "code a merge agent resolved is tested even when the target did not move", autoResolve: true,
			setup: func(h *mergeHarness) {
				h.git.conflicts = []string{"a.txt"}
				h.git.touched = []string{"a.txt"}
			},
			wantState: evidence.DeliveryStateMerged, wantRuns: 1, wantAgents: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newMergeHarness(t)
			if tt.setup != nil {
				tt.setup(h)
			}
			d := h.deliver(t, tt.autoResolve)
			if d.State != tt.wantState || d.Reason != tt.wantReason {
				t.Fatalf("delivery = %+v, want %s %s", d, tt.wantState, tt.wantReason)
			}
			if got := len(h.recorder.runs()); got != tt.wantRuns {
				t.Fatalf("runs = %d, want %d", got, tt.wantRuns)
			}
			if got := len(h.agents.starts()); got != tt.wantAgents {
				t.Fatalf("agents started = %d, want %d", got, tt.wantAgents)
			}
			if tt.check != nil {
				tt.check(t, h, d)
			}
		})
	}
}

// Work without a report was never shown to pass anything, so the merged code
// is tested even when the target did not move.
func TestWorkWithoutAReportIsTestedAndLands(t *testing.T) {
	tests := []struct {
		name       string
		results    [][]evidence.Test
		wantState  evidence.DeliveryState
		wantReason evidence.DeliveryReason
		wantMain   string
	}{
		{name: "the tests pass", wantState: evidence.DeliveryStateMerged, wantMain: "m1"},
		{name: "a test breaks", results: [][]evidence.Test{broke}, wantState: evidence.DeliveryStateFailed, wantReason: evidence.DeliveryReasonTestsFailed, wantMain: "m0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newMergeHarness(t)
			h.reports.reports[mergeID] = Report{}
			h.recorder.results = tt.results
			if _, err := h.Request(context.Background(), mergeID, Ask{Head: "h1", How: "merge", Into: "main", AutoResolve: true}); err != nil {
				t.Fatalf("Request: %v", err)
			}
			h.Close()
			d := h.delivery(mergeID)
			if d.State != tt.wantState || d.Reason != tt.wantReason || d.Head != "h1" || d.Version != 0 {
				t.Fatalf("delivery = %+v, want %s %s of h1 at version 0", d, tt.wantState, tt.wantReason)
			}
			if got := len(h.agents.starts()); got != 0 {
				t.Fatalf("agents started = %d; the work's own failures are not the merge agent's", got)
			}
			if got := len(h.recorder.runs()); got != 1 {
				t.Fatalf("runs = %d, want 1", got)
			}
			if got := h.git.branch("main"); got != tt.wantMain {
				t.Fatalf("main at %s, want %s", got, tt.wantMain)
			}
		})
	}
}

// A delivery that stopped on a broken test can be sent to the merge agent.
func TestFixBrokenTests(t *testing.T) {
	ctx := context.Background()
	h := newMergeHarness(t)
	h.git.held = map[string]bool{}
	h.recorder.results = [][]evidence.Test{broke}
	h.git.touched = []string{"calc.go"}
	if _, err := h.Request(ctx, mergeID, Ask{Version: 1, How: "merge", Into: "main"}); err != nil {
		t.Fatal(err)
	}
	h.wait()
	if d := h.delivery(mergeID); d.Reason != evidence.DeliveryReasonTestsFailed {
		t.Fatalf("delivery = %+v, want tests_failed", d)
	}
	if _, err := h.Fix(ctx, mergeID); err != nil {
		t.Fatalf("Fix: %v", err)
	}
	h.Close()
	// The second run is the first after the fix and passes before the agent
	// is needed; the third would follow the agent.
	if d := h.delivery(mergeID); d.State != evidence.DeliveryStateMerged || h.git.branch("main") != "m1" {
		t.Fatalf("delivery = %+v, main at %s; want it merged", d, h.git.branch("main"))
	}
	if asked := h.reports.requests(mergeID); len(asked) != 1 || asked[0].Open {
		t.Fatalf("change requests = %+v, want Redpact's closed by the merge", asked)
	}
}

// A waiting delivery's place counts within its repository: each
// repository's queue moves on its own.
func TestQueuePositions(t *testing.T) {
	waiting := func(id, repo string) job {
		return job{checkout: evidence.Checkout{ID: id, Repo: repo}, how: evidence.HowMerge, into: "main"}
	}
	s := &Merger{queues: map[string][]job{
		"/repo/a": {waiting("aaaaaaaaaaaa", "/repo/a"), waiting("bbbbbbbbbbbb", "/repo/a")},
		"/repo/b": {waiting("cccccccccccc", "/repo/b")},
		"/repo/c": {},
	}}
	want := map[string]int{"aaaaaaaaaaaa": 1, "bbbbbbbbbbbb": 2, "cccccccccccc": 1}
	if got := s.QueuePositions(); !reflect.DeepEqual(got, want) {
		t.Fatalf("QueuePositions() = %v, want %v", got, want)
	}
}

func TestRecoverAfterTargetMoved(t *testing.T) {
	h := newMergeHarness(t)
	r := h.reports.reports[mergeID]
	r.Delivery = &evidence.Delivery{State: evidence.DeliveryStateMerging, How: "merge", Into: "main", Head: mergeCodeA.Commit, Version: 1}
	h.reports.reports[mergeID] = r
	h.git.merged[mergeCodeA.Commit] = true
	h.git.source[feature] = mergeCodeB
	h.Recover(context.Background())
	h.Close()
	if d := h.delivery(mergeID); d.State != evidence.DeliveryStateMerged || len(h.git.did("merge")) != 0 {
		t.Fatalf("already landed delivery = %+v, merge calls %v", d, h.git.did("merge"))
	}
}

func TestStoppingRuntimeKeepsQueuedMerge(t *testing.T) {
	h := newMergeHarness(t)
	h.cancel()
	d := h.deliver(t, true)
	if d.State != evidence.DeliveryStateQueued || !d.AutoResolve {
		t.Fatalf("delivery on stopped runtime = %+v, want recoverable queued agent request", d)
	}
}
