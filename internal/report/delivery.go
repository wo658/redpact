package report

import (
	"errors"
	"slices"
	"time"

	"github.com/wo658/redpact/internal/evidence"
)

// Errors that refuse a delivery request.
var (
	// ErrDelivering: a delivery of the checkout is queued or running.
	ErrDelivering = errors.New("a delivery of this checkout is already queued or running")
	// ErrNoConflict: there is no conflict or broken test for the merge agent.
	ErrNoConflict = errors.New("the delivery is not stopped on a conflict or on tests the merge broke")
)

// ByRedpact marks a change request the merge manager added.
const ByRedpact = "redpact"

// Holds reports whether d is still what the person asked for: the report's
// current version, on the commit the worktree holds now, with no change
// request of theirs open. A change request the merge manager added does not
// end it, so it holds beside one.
func Holds(r Report, d evidence.Delivery, now evidence.SourceState) bool {
	if d.Version != r.Version || d.Head == "" || d.Head != Committed(now).Commit {
		return false
	}
	return !personAsked(r)
}

// personAsked reports whether a change request of a person's is open.
func personAsked(r Report) bool {
	return slices.ContainsFunc(r.ChangeRequests, func(c ChangeRequest) bool { return c.Open && c.By != ByRedpact })
}

// landedStill reports whether a merged delivery, or an open pull request,
// still covers the work. A new summary starts a new round; work without a
// report has none, so there a new commit does. A worktree that cannot be
// read proves no new commit.
func landedStill(r Report, d evidence.Delivery, now evidence.SourceState) bool {
	if d.Version != r.Version {
		return false
	}
	return r.Summary != nil || r.Version > 0 || now.Commit == "" || d.Head == now.Commit
}

// unreported reports whether r is work nobody submitted a summary for, such
// as a branch made without Redpact, that a person may still deliver: its
// commit can be read and no change they asked for is open.
func unreported(r Report, now evidence.SourceState) bool {
	return r.Summary == nil && now.Commit != "" && !personAsked(r)
}

// Standing returns the delivery that still decides the report's state, or
// none. A delivery in progress always stands. A merged one, or an open
// pull request, stands until a new round starts (landedStill). A conflict, a
// failure or a merge waiting to be read stands only while it holds: a person
// can then ask again.
func Standing(r Report, now evidence.SourceState) evidence.Delivery {
	if r.Delivery == nil {
		return evidence.NoDelivery()
	}
	d := r.Delivery.Whole()
	switch {
	case d.InProgress():
		return d
	case (d.State == evidence.DeliveryStateMerged || d.State == evidence.DeliveryStatePROpen) && landedStill(r, d, now):
		return d
	case (d.State == evidence.DeliveryStateConflict || d.State == evidence.DeliveryStateFailed || d.State == evidence.DeliveryStateResolved) && Holds(r, d, now):
		return d
	}
	return evidence.NoDelivery()
}

// RequestDelivery queues d for version of r on the commit the worktree
// holds now, which must be head when the person named one. Asking is the person's decision on the work: it is accepted
// while the report waits for review at that version, for work without a
// report at version 0, and after a delivery that landed nothing and still
// holds, so they can try again.
func RequestDelivery(r Report, version int, head string, now evidence.SourceState, d evidence.Delivery, at time.Time) (Report, error) {
	standing := Standing(r, now)
	switch {
	case standing.InProgress():
		return r, ErrDelivering
	case standing.State == evidence.DeliveryStateConflict, standing.State == evidence.DeliveryStateFailed:
	case standing.State == evidence.DeliveryStateMerged, standing.State == evidence.DeliveryStatePROpen:
		return r, ErrNotReviewable
	case StateOf(r, now) != evidence.ReportStateReview && !unreported(r, now):
		return r, ErrNotReviewable
	}
	if version != r.Version {
		return r, ErrVersionMismatch
	}
	// Only commits are merged: changes not committed stay in the worktree.
	commit := Committed(now).Commit
	// Every round of work without a report is version 0, so the commit the
	// person saw is all that says which one they decided on.
	if head != commit && (head != "" || version == 0) {
		return r, ErrVersionMismatch
	}
	d.Version, d.Head = r.Version, commit
	return SetDelivery(r, d, at), nil
}

// RequestFix queues a delivery that stopped on a conflict, or on tests the
// merge broke, again, for the merge agent to fix.
func RequestFix(r Report, now evidence.SourceState, at time.Time) (Report, error) {
	d := Standing(r, now)
	if d.State != evidence.DeliveryStateConflict && d.Reason != evidence.DeliveryReasonTestsFailed {
		return r, ErrNoConflict
	}
	d.State, d.Reason, d.Detail = evidence.DeliveryStateQueued, "", ""
	return SetDelivery(r, d, at), nil
}

// SetDelivery stores where a delivery stands.
func SetDelivery(r Report, d evidence.Delivery, at time.Time) Report {
	d.At = at
	r.Delivery = &d
	r.UpdatedAt = at
	return r
}

// Conflicted stores a delivery that stopped on a conflict and asks, in a
// change request, for the base to be merged in. Unlike a person's request
// it does not end the delivery: the conflict stands for its code only.
func Conflicted(r Report, d evidence.Delivery, body string, at time.Time) Report {
	r = SetDelivery(r, d, at)
	next := 1
	for _, c := range r.ChangeRequests {
		if c.Open && c.By == ByRedpact {
			return r
		}
		next = max(next, c.ID+1)
	}
	r.ChangeRequests = append(slices.Clone(r.ChangeRequests), ChangeRequest{ID: next, Body: body, At: at, Open: true, By: ByRedpact, Version: r.Version})
	return r
}

// Landed stores a delivery that merged the work and closes the change
// requests the merge manager added: the merge answered them.
func Landed(r Report, d evidence.Delivery, at time.Time) Report {
	r = SetDelivery(r, d, at)
	r.ChangeRequests = slices.Clone(r.ChangeRequests)
	for i, c := range r.ChangeRequests {
		if c.By == ByRedpact {
			r.ChangeRequests[i].Open = false
		}
	}
	return r
}

// Interrupted closes a delivery a stopped runtime left in progress as
// failed: canceled, and reports whether there was one.
func Interrupted(r Report, at time.Time) (Report, bool) {
	if r.Delivery == nil || !r.Delivery.InProgress() {
		return r, false
	}
	d := *r.Delivery
	d.State, d.Reason = evidence.DeliveryStateFailed, evidence.DeliveryReasonCanceled
	d.Detail = "the runtime stopped during the delivery"
	return SetDelivery(r, d, at), true
}

// Overreach returns, sorted, the paths a merge agent changed that were not
// in conflict; none means it stayed within its job.
func Overreach(changed, conflicted []string) []string {
	var extra []string
	for _, p := range changed {
		if !slices.Contains(conflicted, p) && !slices.Contains(extra, p) {
			extra = append(extra, p)
		}
	}
	slices.Sort(extra)
	return extra
}

// Broken splits the tests of a run on merged code: broken
// are those the merge broke, unverified those that did not run to their end
// or fail on the target too without saying whether the merge added to it.
// A failure the target branch has too, or a flaky one, was not caused by
// the merge; a test that could not start says nothing about the code.
func Broken(tests []evidence.Test) (broken, unverified []string) {
	for _, t := range tests {
		switch {
		case t.Result == string(evidence.ResultPassed):
		case t.Result != string(evidence.ResultFailed):
			unverified = append(unverified, t.Name)
		case t.State == evidence.TestStateBrokenOnBase || t.State == evidence.TestStateFlaky:
		case t.State == evidence.TestStateNotCompared && t.Base != nil && t.Base.Result == string(evidence.ResultFailed):
			unverified = append(unverified, t.Name)
		default:
			broken = append(broken, t.Name)
		}
	}
	return broken, unverified
}
