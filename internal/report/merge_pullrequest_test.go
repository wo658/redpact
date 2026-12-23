package report

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/evidence"
)

const origin = "git@github.com:acme/shop.git"

// pr asks for a pull request into main and waits until the queue is empty.
func (h *mergeHarness) pr(t *testing.T, autoResolve bool) evidence.Delivery {
	t.Helper()
	if _, err := h.Request(context.Background(), mergeID, Ask{Version: 1, How: "pr", Into: "main", Remote: origin, AutoResolve: autoResolve}); err != nil {
		t.Fatalf("Request: %v", err)
	}
	h.Close()
	return h.delivery(mergeID)
}

func TestPullRequestRefusals(t *testing.T) {
	tests := []struct {
		name  string
		ask   Ask
		setup func(h *mergeHarness)
		want  MergeCode
	}{
		{name: "no origin", ask: Ask{How: "pr", Into: "main", Remote: origin}, setup: func(h *mergeHarness) { h.git.origin = "" }, want: PRUnavailable},
		{name: "origin not on GitHub", ask: Ask{How: "pr", Into: "main", Remote: "git@gitlab.com:acme/shop.git"}, setup: func(h *mergeHarness) { h.git.origin = "git@gitlab.com:acme/shop.git" }, want: PRUnavailable},
		{name: "gh not signed in", ask: Ask{How: "pr", Into: "main", Remote: origin}, setup: func(h *mergeHarness) { h.github.readyErr = errors.New("gh is not signed in") }, want: PRUnavailable},
		{name: "no gh in this runtime", ask: Ask{How: "pr", Into: "main", Remote: origin}, setup: func(h *mergeHarness) { h.deps.GitHub = nil }, want: PRUnavailable},
		{name: "remote not named", ask: Ask{How: "pr", Into: "main"}, want: RemoteChanged},
		{name: "origin changed since it was shown", ask: Ask{How: "pr", Into: "main", Remote: "git@github.com:someone/else.git"}, want: RemoteChanged},
		{name: "no target", ask: Ask{How: "pr", Remote: origin}, want: MergeInvalid},
		{name: "its own branch", ask: Ask{How: "pr", Into: "feature", Remote: origin}, want: MergeInvalid},
		{name: "origin has no such branch", ask: Ask{How: "pr", Into: "release", Remote: origin}, want: MergeInvalid},
		{
			name: "a pull request already open", ask: Ask{Version: 1, How: "pr", Into: "main", Remote: origin}, want: NotReviewable,
			setup: func(h *mergeHarness) {
				r := mergeReviewed(mergeCodeA)
				r.Delivery = &evidence.Delivery{State: evidence.DeliveryStatePROpen, How: "pr", Into: "main", URL: "https://github.com/acme/shop/pull/1", Version: 1}
				h.reports.reports[mergeID] = r
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newMergeHarness(t)
			if tt.setup != nil {
				tt.setup(h)
			}
			before := h.delivery(mergeID)
			_, err := h.Request(context.Background(), mergeID, tt.ask)
			var refused *MergeError
			if !errors.As(err, &refused) || refused.Code != tt.want {
				t.Fatalf("Request error = %v, want %s", err, tt.want)
			}
			h.Close()
			if after := h.delivery(mergeID); !reflect.DeepEqual(after, before) {
				t.Fatalf("a refused request changed the delivery to %+v", after)
			}
			if pushed := h.git.did("push"); len(pushed) != 0 {
				t.Fatalf("a refused request pushed: %v", pushed)
			}
		})
	}
}

func TestPullRequestOpens(t *testing.T) {
	h := newMergeHarness(t)
	h.git.held["om"] = true
	d := h.pr(t, true)

	if d.State != evidence.DeliveryStatePROpen || d.How != "pr" || d.Into != "main" || d.Head != "h1" || d.URL != "https://github.com/acme/shop/pull/1" {
		t.Fatalf("delivery = %+v, want pr_open for h1 with the pull request's URL", d)
	}
	if got := h.state(mergeID); got != evidence.ReportStatePROpen {
		t.Fatalf("report state = %q, want pr_open", got)
	}
	// The branch already holds origin's main, so it is pushed as it is:
	// Redpact merges nothing for a pull request.
	for _, step := range []string{"merge", "worktree", "commit", "clean"} {
		if got := h.git.did(step); len(got) != 0 {
			t.Fatalf("%s = %v, want none", step, got)
		}
	}
	if got := h.git.did("push"); !reflect.DeepEqual(got, []string{"push h1 to feature"}) {
		t.Fatalf("pushes = %v, want h1 to feature", got)
	}
	if got := h.git.branch("main"); got != "m0" {
		t.Fatalf("local main = %s, want it untouched", got)
	}
	if len(h.github.created) != 1 || !strings.HasPrefix(h.github.created[0], `main<-feature "Make checkout survive a slow gateway"`) || !strings.Contains(h.github.created[0], "done") {
		t.Fatalf("pull requests = %v, want one into main titled by the first commit, with the summary", h.github.created)
	}
	if got := h.events.states(mergeID); !reflect.DeepEqual(got, []string{"queued/merging", "pushing/merging", "pr_open/pr_open"}) {
		t.Fatalf("events = %v", got)
	}
}

func TestPullRequestOpensWithoutAReport(t *testing.T) {
	h := newMergeHarness(t)
	h.reports.reports[mergeID] = Report{}
	h.git.held["om"] = true
	if _, err := h.Request(context.Background(), mergeID, Ask{Head: "h1", How: "pr", Into: "main", Remote: origin}); err != nil {
		t.Fatalf("Request: %v", err)
	}
	h.Close()
	if d := h.delivery(mergeID); d.State != evidence.DeliveryStatePROpen || d.Head != "h1" {
		t.Fatalf("delivery = %+v, want pr_open for h1", d)
	}
	if len(h.github.created) != 1 || strings.Contains(h.github.created[0], "version") {
		t.Fatalf("pull requests = %v, want one that names no report version", h.github.created)
	}
}

func TestPullRequestCommentsOnAnOpenOne(t *testing.T) {
	h := newMergeHarness(t)
	h.github.open["feature"] = "https://github.com/acme/shop/pull/9"
	h.git.remote["feature"] = "h0"
	h.git.merged["h0"] = true
	h.git.held["om"] = true
	d := h.pr(t, true)
	if d.State != evidence.DeliveryStatePROpen || d.URL != "https://github.com/acme/shop/pull/9" {
		t.Fatalf("delivery = %+v, want the open pull request", d)
	}
	if len(h.github.created) != 0 || len(h.github.comments) != 1 || !strings.HasPrefix(h.github.comments[0], "https://github.com/acme/shop/pull/9 ") {
		t.Fatalf("created %v, comments %v; want one comment on #9 and nothing opened", h.github.created, h.github.comments)
	}
}

// A pull request is opened only from a branch that already holds origin's
// target: the agent merges it in and resolves conflicts where it worked,
// so what people review on GitHub is what the tests ran on.
func TestPullRequestNeedsOriginsBaseMergedIn(t *testing.T) {
	for _, autoResolve := range []bool{false, true} {
		t.Run(fmt.Sprintf("autoResolve %v", autoResolve), func(t *testing.T) {
			h := newMergeHarness(t)
			d := h.pr(t, autoResolve)
			if d.State != evidence.DeliveryStateFailed || d.Reason != evidence.DeliveryReasonBaseNotMerged || !strings.Contains(d.Detail, "origin/main") {
				t.Fatalf("delivery = %+v, want failed: base_not_merged naming origin/main", d)
			}
			for _, step := range []string{"push", "merge", "worktree", "commit"} {
				if got := h.git.did(step); len(got) != 0 {
					t.Fatalf("%s = %v, want none", step, got)
				}
			}
			if starts := h.agents.starts(); len(starts) != 0 {
				t.Fatalf("agents = %+v, want none: the checkout's own agent merges", starts)
			}
			requests := h.reports.requests(mergeID)
			if len(requests) != 1 || requests[0].By != ByRedpact || !strings.Contains(requests[0].Body, "merge origin/main into this branch") || !strings.Contains(requests[0].Body, "redpact test --full") {
				t.Fatalf("change requests = %+v, want one from Redpact to merge origin/main in and test again", requests)
			}
			// The merge agent does not take it over either.
			_, err := h.Fix(context.Background(), mergeID)
			var refused *MergeError
			if !errors.As(err, &refused) || refused.Code != NoConflict {
				t.Fatalf("Fix error = %v, want no_conflict", err)
			}
		})
	}
}

func TestPullRequestFailures(t *testing.T) {
	tests := []struct {
		name  string
		setup func(h *mergeHarness)
		want  evidence.DeliveryReason
	}{
		{name: "the remote branch has commits the head lacks", setup: func(h *mergeHarness) { h.git.remote["feature"] = "r9" }, want: evidence.DeliveryReasonRemoteDiverged},
		{name: "the push is refused", setup: func(h *mergeHarness) { h.git.pushErr = errors.New("permission denied") }, want: evidence.DeliveryReasonPushFailed},
		{name: "gh fails", setup: func(h *mergeHarness) { h.github.ghErr = errors.New("HTTP 502") }, want: evidence.DeliveryReasonGHFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newMergeHarness(t)
			h.git.held["om"] = true
			tt.setup(h)
			d := h.pr(t, true)
			if d.State != evidence.DeliveryStateFailed || d.Reason != tt.want || d.Detail == "" {
				t.Fatalf("delivery = %+v, want failed: %s with a detail", d, tt.want)
			}
			if got := h.state(mergeID); got != evidence.ReportStateMergeFailed {
				t.Fatalf("report state = %q, want merge_failed", got)
			}
		})
	}
}

func TestFollow(t *testing.T) {
	const url = "https://github.com/acme/shop/pull/1"
	open := func() Report {
		r := mergeReviewed(mergeCodeA)
		r.Delivery = &evidence.Delivery{State: evidence.DeliveryStatePROpen, How: "pr", Into: "main", Head: "h1", URL: url, Version: 1}
		return r
	}
	tests := []struct {
		name   string
		status PRStatus
		want   evidence.Delivery
	}{
		{name: "still open", status: PRStatus{State: PROpen}, want: evidence.Delivery{State: evidence.DeliveryStatePROpen, How: "pr", Into: "main", Head: "h1", URL: url, Version: 1}},
		{name: "merged on GitHub", status: PRStatus{State: PRMerged, MergeCommit: "gm1"}, want: evidence.Delivery{State: evidence.DeliveryStateMerged, How: "pr", Into: "main", Head: "h1", Commit: "gm1", URL: url, Version: 1, At: mergeT0}},
		{name: "closed without merging", status: PRStatus{State: PRClosed}, want: evidence.Delivery{State: evidence.DeliveryStateFailed, How: "pr", Into: "main", Head: "h1", URL: url, Reason: evidence.DeliveryReasonPRClosed, Detail: "the pull request was closed without merging", Version: 1, At: mergeT0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newMergeHarness(t)
			h.reports.reports[mergeID] = open()
			h.github.status[url] = tt.status
			h.Follow(context.Background())
			if got := h.delivery(mergeID); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("delivery = %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestSettleLeavesAnOpenPullRequest(t *testing.T) {
	h := newMergeHarness(t)
	r := mergeReviewed(mergeCodeA)
	r.Delivery = &evidence.Delivery{State: evidence.DeliveryStatePROpen, How: "pr", Into: "main", URL: "https://github.com/acme/shop/pull/1", Version: 1}
	h.reports.reports[mergeID] = r
	h.git.merged["h1"] = true
	h.Settle(context.Background())
	if got := h.delivery(mergeID); got.State != evidence.DeliveryStatePROpen {
		t.Fatalf("delivery = %+v, want the pull request left to Follow", got)
	}
}

func TestOptions(t *testing.T) {
	h := newMergeHarness(t)
	got, err := h.Options(context.Background(), mergeID)
	want := Options{How: "pr", PR: PROption{Available: true, Remote: origin}}
	if err != nil || got != want {
		t.Fatalf("Options = %+v, %v; want %+v", got, err, want)
	}
	h.github.readyErr = errors.New("gh is not installed")
	got, _ = h.Options(context.Background(), mergeID)
	if got.PR.Available || got.PR.Reason != "gh is not installed" {
		t.Fatalf("PR = %+v, want unavailable with gh's reason", got.PR)
	}
	if _, err := h.Options(context.Background(), "nobody"); err == nil {
		t.Fatal("Options of an unknown checkout succeeded")
	}
}

// Follow runs every minute whether anyone looks or not. Whether a delivery
// is an open pull request is in the stored report alone, so it must not
// read the code of worktrees that have none.
func TestFollowReadsNoWorktreeWithoutAnOpenPullRequest(t *testing.T) {
	const url = "https://github.com/acme/shop/pull/2"
	tests := []struct {
		name string
		open bool
	}{
		{name: "no pull request is open", open: false},
		{name: "a pull request is open and stays open", open: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newMergeHarness(t)
			if tt.open {
				r := mergeReviewed(mergeCodeB)
				r.Delivery = &evidence.Delivery{State: evidence.DeliveryStatePROpen, How: "pr", Into: "main", Head: "h2", URL: url, Version: 1}
				h.reports.reports[secondID] = r
				h.github.status[url] = PRStatus{State: PROpen}
			}
			h.Follow(context.Background())
			if h.reports.stored != 0 {
				t.Fatalf("read the code of %d worktrees, want none", h.reports.stored)
			}
		})
	}
}

func TestFollowEach(t *testing.T) {
	const url = "https://github.com/acme/shop/pull/3"
	h := newMergeHarness(t)
	r := mergeReviewed(mergeCodeA)
	r.Delivery = &evidence.Delivery{State: evidence.DeliveryStatePROpen, How: "pr", Into: "main", Head: "h1", URL: url, Version: 1}
	h.reports.reports[mergeID] = r
	h.github.status[url] = PRStatus{State: PRMerged, MergeCommit: "gm1"}

	// Nothing is asked before the first tick.
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	h.FollowEach(stopped, nil)
	if got := h.delivery(mergeID); got.State != evidence.DeliveryStatePROpen {
		t.Fatalf("delivery before a tick = %+v, want it still open", got)
	}

	ctx, cancel := context.WithCancel(context.Background())
	tick := make(chan time.Time)
	done := make(chan struct{})
	go func() {
		h.FollowEach(ctx, tick)
		close(done)
	}()
	tick <- time.Time{}
	// The loop takes the second tick only once the first was followed.
	tick <- time.Time{}
	cancel()
	<-done
	if got := h.delivery(mergeID); got.State != evidence.DeliveryStateMerged {
		t.Fatalf("delivery after a tick = %+v, want merged", got)
	}
}
