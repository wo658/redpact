package evidence

import "time"

// DeliveryState is where the merge manager stands with a checkout's work.
type DeliveryState string

const (
	// DeliveryStateNone: nothing was asked.
	DeliveryStateNone DeliveryState = "none"
	// DeliveryStateQueued and DeliveryMerging: waiting for, or in, the steps.
	DeliveryStateQueued  DeliveryState = "queued"
	DeliveryStateMerging DeliveryState = "merging"
	// DeliveryStateResolving: a merge agent is working on a conflict.
	DeliveryStateResolving DeliveryState = "resolving"
	// DeliveryStatePushing: the branch is on its way to a pull request.
	DeliveryStatePushing DeliveryState = "pushing"
	// DeliveryStatePROpen: the pull request is open and waits for people on
	// GitHub.
	DeliveryStatePROpen DeliveryState = "pr_open"
	// DeliveryStateMerged: the target branch holds the work.
	DeliveryStateMerged DeliveryState = "merged"
	// DeliveryStateResolved: a merge agent wrote code to merge the work, which
	// is now on the work's own branch for a person to read. Nothing was
	// landed.
	DeliveryStateResolved DeliveryState = "resolved"
	// DeliveryStateConflict and DeliveryFailed: nothing was landed.
	DeliveryStateConflict DeliveryState = "conflict"
	DeliveryStateFailed   DeliveryState = "failed"
)

// DeliveryReason says why nothing was landed.
type DeliveryReason string

const (
	// DeliveryReasonNone: something was landed, or nothing failed yet.
	DeliveryReasonNone DeliveryReason = ""
	// DeliveryReasonStale: while the delivery waited, the worktree's commit or the
	// report's version changed, or the person asked for changes.
	DeliveryReasonStale DeliveryReason = "stale"
	// DeliveryReasonUncommitted: the worktree has changes that are not committed.
	DeliveryReasonUncommitted DeliveryReason = "uncommitted"
	// DeliveryReasonConflict: the merge conflicts.
	DeliveryReasonConflict DeliveryReason = "conflict"
	// DeliveryReasonTestsFailed: the tests on the merged code refused the merge.
	DeliveryReasonTestsFailed DeliveryReason = "tests_failed"
	// DeliveryReasonTargetMoved: the target branch kept moving under the merge.
	DeliveryReasonTargetMoved DeliveryReason = "target_moved"
	// DeliveryReasonTargetDirty: the target is checked out with uncommitted changes.
	DeliveryReasonTargetDirty DeliveryReason = "target_dirty"
	// DeliveryReasonAgentFailed: the merge agent did not finish, or left conflicts.
	DeliveryReasonAgentFailed DeliveryReason = "agent_failed"
	// DeliveryReasonAgentOverreach: the merge agent changed files that did not
	// conflict.
	DeliveryReasonAgentOverreach DeliveryReason = "agent_overreach"
	// DeliveryReasonCanceled: the runtime stopped during the delivery.
	DeliveryReasonCanceled DeliveryReason = "canceled"
	// DeliveryReasonRemoteDiverged: the remote branch holds commits the delivered
	// head does not.
	DeliveryReasonRemoteDiverged DeliveryReason = "remote_diverged"
	// DeliveryReasonBaseNotMerged: the head a pull request would push does not
	// hold origin's target, which the branch's own agent merges in first.
	DeliveryReasonBaseNotMerged DeliveryReason = "base_not_merged"
	// DeliveryReasonPushFailed and ReasonGHFailed: git push or the gh CLI failed.
	DeliveryReasonPushFailed DeliveryReason = "push_failed"
	DeliveryReasonGHFailed   DeliveryReason = "gh_failed"
	// DeliveryReasonPRClosed: the pull request was closed without merging.
	DeliveryReasonPRClosed DeliveryReason = "pr_closed"
	// DeliveryReasonInternal: Git or the runtime failed; the detail says how.
	DeliveryReasonInternal DeliveryReason = "internal"
)

// How is a way of delivering: merge locally, or push and open a pull
// request.
type How string

const (
	// HowNone: nothing was asked.
	HowNone  How = ""
	HowMerge How = "merge"
	HowPR    How = "pr"
)

// Delivery is what the merge manager did with the work a person asked it
// to merge.
// A field that does not apply holds its empty value.
type Delivery struct {
	AutoResolve bool          `json:"autoResolve,omitempty"`
	State       DeliveryState `json:"state"`
	How         How           `json:"how"`
	// Into is the local branch the work is landed on; for a pull request,
	// the branch on origin it targets.
	Into string `json:"into"`
	// Head is the branch head that was delivered; Commit the merge commit,
	// empty when Into already had the work. Once Into was merged into the
	// branch, Head is that merge.
	Head   string `json:"head"`
	Commit string `json:"commit"`
	// RunID is the run that tested the merged code.
	RunID  string         `json:"runId"`
	Reason DeliveryReason `json:"reason"`
	Detail string         `json:"detail"`
	// Conflicts are the paths that conflicted; after a merge agent, the
	// paths it resolved.
	Conflicts []string `json:"conflicts"`
	AgentID   string   `json:"agentId"`
	// URL is the pull request's address once it is open; empty otherwise.
	URL string `json:"url"`
	// Version is the report version that was delivered.
	Version int       `json:"version,omitempty"`
	At      time.Time `json:"at,omitzero"`
	// Position is a queued delivery's place in its repository's merge
	// queue (1 is next). It is worked out when the checkout is read and
	// never stored.
	Position int `json:"position,omitempty"`
}

// NoDelivery is the delivery of a checkout nothing was asked for.
func NoDelivery() Delivery {
	return Delivery{State: DeliveryStateNone, Conflicts: []string{}}
}

// Whole fills what a stored delivery may leave out, so the state is never
// empty and the conflicts are an array in JSON.
func (d Delivery) Whole() Delivery {
	if d.State == "" {
		d.State = DeliveryStateNone
	}
	if d.Conflicts == nil {
		d.Conflicts = []string{}
	}
	return d
}

// InProgress reports whether the merge manager still works on the delivery.
func (d Delivery) InProgress() bool {
	return d.State == DeliveryStateQueued || d.State == DeliveryStateMerging || d.State == DeliveryStateResolving || d.State == DeliveryStatePushing
}
