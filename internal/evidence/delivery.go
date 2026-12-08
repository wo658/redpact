package evidence

import "time"

// DeliveryState is where the merge manager stands with a checkout's work.
type DeliveryState string

const (
	// NotDelivered: nothing was asked.
	NotDelivered DeliveryState = "none"
	// DeliveryQueued and DeliveryMerging: waiting for, or in, the steps.
	DeliveryQueued  DeliveryState = "queued"
	DeliveryMerging DeliveryState = "merging"
	// DeliveryResolving: a merge agent is working on a conflict.
	DeliveryResolving DeliveryState = "resolving"
	// DeliveryPushing: the branch is on its way to a pull request.
	DeliveryPushing DeliveryState = "pushing"
	// DeliveryPROpen: the pull request is open and waits for people on
	// GitHub.
	DeliveryPROpen DeliveryState = "pr_open"
	// DeliveryMerged: the target branch holds the work.
	DeliveryMerged DeliveryState = "merged"
	// DeliveryConflict and DeliveryFailed: nothing was landed.
	DeliveryConflict DeliveryState = "conflict"
	DeliveryFailed   DeliveryState = "failed"
)

// DeliveryReason says why nothing was landed.
type DeliveryReason string

const (
	// ReasonStale: while the delivery waited, the worktree's commit or the
	// report's version changed, or the person asked for changes.
	ReasonStale DeliveryReason = "stale"
	// ReasonUncommitted: the worktree has changes that are not committed.
	ReasonUncommitted DeliveryReason = "uncommitted"
	// ReasonConflict: the merge conflicts.
	ReasonConflict DeliveryReason = "conflict"
	// ReasonTestsFailed: the tests on the merged code refused the merge.
	ReasonTestsFailed DeliveryReason = "tests_failed"
	// ReasonTargetMoved: the target branch kept moving under the merge.
	ReasonTargetMoved DeliveryReason = "target_moved"
	// ReasonTargetDirty: the target is checked out with uncommitted changes.
	ReasonTargetDirty DeliveryReason = "target_dirty"
	// ReasonAgentFailed: the merge agent did not finish, or left conflicts.
	ReasonAgentFailed DeliveryReason = "agent_failed"
	// ReasonAgentOverreach: the merge agent changed files that did not
	// conflict.
	ReasonAgentOverreach DeliveryReason = "agent_overreach"
	// ReasonCanceled: the runtime stopped during the delivery.
	ReasonCanceled DeliveryReason = "canceled"
	// ReasonRemoteDiverged: the remote branch holds commits the delivered
	// head does not.
	ReasonRemoteDiverged DeliveryReason = "remote_diverged"
	// ReasonBaseNotMerged: the head a pull request would push does not
	// hold origin's target, which the branch's own agent merges in first.
	ReasonBaseNotMerged DeliveryReason = "base_not_merged"
	// ReasonPushFailed and ReasonGHFailed: git push or the gh CLI failed.
	ReasonPushFailed DeliveryReason = "push_failed"
	ReasonGHFailed   DeliveryReason = "gh_failed"
	// ReasonPRClosed: the pull request was closed without merging.
	ReasonPRClosed DeliveryReason = "pr_closed"
	// ReasonInternal: Git or the runtime failed; the detail says how.
	ReasonInternal DeliveryReason = "internal"
)

// Ways of delivering: merge locally, or push and open a pull request.
const (
	HowMerge = "merge"
	HowPR    = "pr"
)

// Delivery is what the merge manager did with the work a person asked it
// to merge.
// A field that does not apply holds its empty value.
type Delivery struct {
	AutoResolve bool          `json:"autoResolve,omitempty"`
	State       DeliveryState `json:"state"`
	How         string        `json:"how"`
	// Into is the local branch the work is landed on; for a pull request,
	// the branch on origin it targets.
	Into string `json:"into"`
	// Head is the branch head that was delivered; Commit the merge commit,
	// empty when Into already had the work.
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
	return Delivery{State: NotDelivered, Conflicts: []string{}}
}

// Whole fills what a stored delivery may leave out, so the state is never
// empty and the conflicts are an array in JSON.
func (d Delivery) Whole() Delivery {
	if d.State == "" {
		d.State = NotDelivered
	}
	if d.Conflicts == nil {
		d.Conflicts = []string{}
	}
	return d
}

// InProgress reports whether the merge manager still works on the delivery.
func (d Delivery) InProgress() bool {
	return d.State == DeliveryQueued || d.State == DeliveryMerging || d.State == DeliveryResolving || d.State == DeliveryPushing
}
