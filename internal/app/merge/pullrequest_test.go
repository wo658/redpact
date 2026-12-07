package merge

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/domain/agent"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/report"
)

const origin = "git@github.com:acme/shop.git"

// pr asks for a pull request into main and waits until the queue is empty.
func (h *harness) pr(t *testing.T, autoResolve bool) evidence.Delivery {
	t.Helper()
	if _, err := h.Request(context.Background(), id, Ask{Version: 1, How: "pr", Into: "main", Remote: origin, AutoResolve: autoResolve}); err != nil {
		t.Fatalf("Request: %v", err)
	}
	h.Close()
	return h.delivery(id)
}

func TestPullRequestRefusals(t *testing.T) {
	tests := []struct {
		name  string
		ask   Ask
		setup func(h *harness)
		want  Code
	}{
		{name: "no origin", ask: Ask{How: "pr", Into: "main", Remote: origin}, setup: func(h *harness) { h.git.origin = "" }, want: PRUnavailable},
		{name: "origin not on GitHub", ask: Ask{How: "pr", Into: "main", Remote: "git@gitlab.com:acme/shop.git"}, setup: func(h *harness) { h.git.origin = "git@gitlab.com:acme/shop.git" }, want: PRUnavailable},
		{name: "gh not signed in", ask: Ask{How: "pr", Into: "main", Remote: origin}, setup: func(h *harness) { h.github.readyErr = errors.New("gh is not signed in") }, want: PRUnavailable},
		{name: "no gh in this runtime", ask: Ask{How: "pr", Into: "main", Remote: origin}, setup: func(h *harness) { h.deps.GitHub = nil }, want: PRUnavailable},
		{name: "remote not named", ask: Ask{How: "pr", Into: "main"}, want: RemoteChanged},
		{name: "origin changed since it was shown", ask: Ask{How: "pr", Into: "main", Remote: "git@github.com:someone/else.git"}, want: RemoteChanged},
		{name: "no target", ask: Ask{How: "pr", Remote: origin}, want: Invalid},
		{name: "its own branch", ask: Ask{How: "pr", Into: "feature", Remote: origin}, want: Invalid},
		{name: "origin has no such branch", ask: Ask{How: "pr", Into: "release", Remote: origin}, want: Invalid},
		{
			name: "a pull request already open", ask: Ask{Version: 1, How: "pr", Into: "main", Remote: origin}, want: NotReviewable,
			setup: func(h *harness) {
				r := reviewed(codeA)
				r.Delivery = &evidence.Delivery{State: evidence.DeliveryPROpen, How: "pr", Into: "main", URL: "https://github.com/acme/shop/pull/1", Version: 1}
				h.reports.reports[id] = r
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			if tt.setup != nil {
				tt.setup(h)
			}
			before := h.delivery(id)
			_, err := h.Request(context.Background(), id, tt.ask)
			var refused *Error
			if !errors.As(err, &refused) || refused.Code != tt.want {
				t.Fatalf("Request error = %v, want %s", err, tt.want)
			}
			h.Close()
			if after := h.delivery(id); !reflect.DeepEqual(after, before) {
				t.Fatalf("a refused request changed the delivery to %+v", after)
			}
			if pushed := h.git.did("push"); len(pushed) != 0 {
				t.Fatalf("a refused request pushed: %v", pushed)
			}
		})
	}
}

func TestPullRequestOpens(t *testing.T) {
	h := newHarness(t)
	d := h.pr(t, true)

	if d.State != evidence.DeliveryPROpen || d.How != "pr" || d.Into != "main" || d.Head != "h1" || d.URL != "https://github.com/acme/shop/pull/1" {
		t.Fatalf("delivery = %+v, want pr_open for h1 with the pull request's URL", d)
	}
	if got := h.state(id); got != report.StatePROpen {
		t.Fatalf("report state = %q, want pr_open", got)
	}
	// The branch is tried against origin's main, then pushed as it is: no
	// merge commit when nothing conflicts.
	if got := h.git.did("merge"); !reflect.DeepEqual(got, []string{"merge om in " + mergePath}) {
		t.Fatalf("merges = %v, want origin's main tried in the merge worktree", got)
	}
	if got := h.git.did("worktree"); !reflect.DeepEqual(got, []string{"worktree /repo " + mergePath + " at h1"}) {
		t.Fatalf("worktree = %v, want it at the branch head", got)
	}
	if got := h.git.did("commit"); len(got) != 0 {
		t.Fatalf("commits = %v, want none", got)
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
	if got := h.events.states(id); !reflect.DeepEqual(got, []string{"queued/merging", "pushing/merging", "pr_open/pr_open"}) {
		t.Fatalf("events = %v", got)
	}
	if got := h.git.did("clean"); len(got) != 1 {
		t.Fatalf("cleans = %v, want the trial merge dropped", got)
	}
}

func TestPullRequestCommentsOnAnOpenOne(t *testing.T) {
	h := newHarness(t)
	h.github.open["feature"] = "https://github.com/acme/shop/pull/9"
	h.git.remote["feature"] = "h0"
	h.git.merged["h0"] = true
	d := h.pr(t, true)
	if d.State != evidence.DeliveryPROpen || d.URL != "https://github.com/acme/shop/pull/9" {
		t.Fatalf("delivery = %+v, want the open pull request", d)
	}
	if len(h.github.created) != 0 || len(h.github.comments) != 1 || !strings.HasPrefix(h.github.comments[0], "https://github.com/acme/shop/pull/9 ") {
		t.Fatalf("created %v, comments %v; want one comment on #9 and nothing opened", h.github.created, h.github.comments)
	}
}

func TestPullRequestConflicts(t *testing.T) {
	t.Run("stops without the merge agent", func(t *testing.T) {
		h := newHarness(t)
		h.git.conflicts = []string{"pay.go"}
		d := h.pr(t, false)
		if d.State != evidence.DeliveryConflict || !reflect.DeepEqual(d.Conflicts, []string{"pay.go"}) {
			t.Fatalf("delivery = %+v, want a conflict in pay.go", d)
		}
		requests := h.reports.requests(id)
		if len(requests) != 1 || !strings.Contains(requests[0].Body, "origin/main") {
			t.Fatalf("change requests = %+v, want one to merge origin/main in", requests)
		}
		if got := h.git.did("push"); len(got) != 0 {
			t.Fatalf("pushes = %v, want none", got)
		}
	})

	t.Run("the merge agent resolves it on the branch", func(t *testing.T) {
		h := newHarness(t)
		h.git.conflicts = []string{"pay.go"}
		h.git.touched = []string{"pay.go"}
		h.git.checkedOut["feature"] = feature
		d := h.pr(t, true)
		if d.State != evidence.DeliveryPROpen || d.Head != "m1" {
			t.Fatalf("delivery = %+v, want pr_open for the resolution m1", d)
		}
		if got := h.git.did("commit"); !reflect.DeepEqual(got, []string{"commit Merge remote-tracking branch 'origin/main' into feature"}) {
			t.Fatalf("commits = %v", got)
		}
		if got := h.git.did("ff"); !reflect.DeepEqual(got, []string{"ff " + feature + " to m1"}) {
			t.Fatalf("fast-forwards = %v, want the checkout's worktree moved to m1", got)
		}
		if got := h.git.did("push"); !reflect.DeepEqual(got, []string{"push m1 to feature"}) {
			t.Fatalf("pushes = %v, want m1", got)
		}
		// The resolution needs no second request.
		r, now, _ := h.reports.Stored(context.Background(), id)
		if r.Delivery == nil || !report.Holds(r, *r.Delivery, now) {
			t.Fatalf("delivery %+v does not hold on %+v", r.Delivery, now)
		}
		starts := h.agents.starts()
		if len(starts) != 1 || starts[0].Spec.Role != agent.Merge || !strings.Contains(starts[0].Prompt, `"origin/main" is being merged into "feature"`) {
			t.Fatalf("agents = %+v, want one merge agent told origin/main goes into feature", starts)
		}
	})

	t.Run("a checkout with uncommitted changes cannot take the resolution", func(t *testing.T) {
		h := newHarness(t)
		h.git.conflicts = []string{"pay.go"}
		h.git.touched = []string{"pay.go"}
		h.git.dirty[feature] = true
		d := h.pr(t, true)
		if d.State != evidence.DeliveryFailed || d.Reason != evidence.ReasonTargetDirty {
			t.Fatalf("delivery = %+v, want failed: target_dirty", d)
		}
		if got := h.git.did("push"); len(got) != 0 {
			t.Fatalf("pushes = %v, want none", got)
		}
	})
}

func TestPullRequestFailures(t *testing.T) {
	tests := []struct {
		name  string
		setup func(h *harness)
		want  evidence.DeliveryReason
	}{
		{name: "the remote branch has commits the head lacks", setup: func(h *harness) { h.git.remote["feature"] = "r9" }, want: evidence.ReasonRemoteDiverged},
		{name: "the push is refused", setup: func(h *harness) { h.git.pushErr = errors.New("permission denied") }, want: evidence.ReasonPushFailed},
		{name: "gh fails", setup: func(h *harness) { h.github.ghErr = errors.New("HTTP 502") }, want: evidence.ReasonGHFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			tt.setup(h)
			d := h.pr(t, true)
			if d.State != evidence.DeliveryFailed || d.Reason != tt.want || d.Detail == "" {
				t.Fatalf("delivery = %+v, want failed: %s with a detail", d, tt.want)
			}
			if got := h.state(id); got != report.StateMergeFailed {
				t.Fatalf("report state = %q, want merge_failed", got)
			}
		})
	}
}

func TestFollow(t *testing.T) {
	const url = "https://github.com/acme/shop/pull/1"
	open := func() report.Report {
		r := reviewed(codeA)
		r.Delivery = &evidence.Delivery{State: evidence.DeliveryPROpen, How: "pr", Into: "main", Head: "h1", URL: url, Version: 1}
		return r
	}
	tests := []struct {
		name   string
		status PRStatus
		want   evidence.Delivery
	}{
		{name: "still open", status: PRStatus{State: PROpen}, want: evidence.Delivery{State: evidence.DeliveryPROpen, How: "pr", Into: "main", Head: "h1", URL: url, Version: 1}},
		{name: "merged on GitHub", status: PRStatus{State: PRMerged, MergeCommit: "gm1"}, want: evidence.Delivery{State: evidence.DeliveryMerged, How: "pr", Into: "main", Head: "h1", Commit: "gm1", URL: url, Version: 1, At: t0}},
		{name: "closed without merging", status: PRStatus{State: PRClosed}, want: evidence.Delivery{State: evidence.DeliveryFailed, How: "pr", Into: "main", Head: "h1", URL: url, Reason: evidence.ReasonPRClosed, Detail: "the pull request was closed without merging", Version: 1, At: t0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.reports.reports[id] = open()
			h.github.status[url] = tt.status
			h.Follow(context.Background())
			if got := h.delivery(id); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("delivery = %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestSettleLeavesAnOpenPullRequest(t *testing.T) {
	h := newHarness(t)
	r := reviewed(codeA)
	r.Delivery = &evidence.Delivery{State: evidence.DeliveryPROpen, How: "pr", Into: "main", URL: "https://github.com/acme/shop/pull/1", Version: 1}
	h.reports.reports[id] = r
	h.git.merged["h1"] = true
	h.Settle(context.Background())
	if got := h.delivery(id); got.State != evidence.DeliveryPROpen {
		t.Fatalf("delivery = %+v, want the pull request left to Follow", got)
	}
}

func TestOptions(t *testing.T) {
	h := newHarness(t)
	got, err := h.Options(context.Background(), id)
	want := Options{How: "pr", PR: PROption{Available: true, Remote: origin}}
	if err != nil || got != want {
		t.Fatalf("Options = %+v, %v; want %+v", got, err, want)
	}
	h.github.readyErr = errors.New("gh is not installed")
	got, _ = h.Options(context.Background(), id)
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
			h := newHarness(t)
			if tt.open {
				r := reviewed(codeB)
				r.Delivery = &evidence.Delivery{State: evidence.DeliveryPROpen, How: "pr", Into: "main", Head: "h2", URL: url, Version: 1}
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
