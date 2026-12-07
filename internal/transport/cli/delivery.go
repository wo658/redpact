package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/report"
)

// NewStatusReport is what `redpact status` tells about a stored report, as
// of the code the worktree holds now.
func NewStatusReport(stored report.Report, now evidence.SourceState) *StatusReport {
	out := &StatusReport{State: report.StateOf(stored, now), Version: stored.Version, ChangeRequests: stored.OpenRequests()}
	if d := report.Standing(stored, now); d.State != evidence.NotDelivered {
		out.Delivery = &d
	}
	for _, c := range stored.ChangeRequests {
		if c.Open && c.By == report.ByRedpact {
			out.redpact = append(out.redpact, c.Body)
		}
	}
	return out
}

// asked splits the open requests into what people asked and what the merge
// manager did.
func (s *StatusReport) asked() (people, redpact []string) {
	left := slices.Clone(s.redpact)
	for _, body := range s.ChangeRequests {
		if i := slices.Index(left, body); i >= 0 {
			left = slices.Delete(left, i, i+1)
			redpact = append(redpact, body)
			continue
		}
		people = append(people, body)
	}
	return people, redpact
}

// openRequests splits a report's open change requests by who asked.
func openRequests(requests []report.ChangeRequest) (people, redpact []string) {
	for _, c := range requests {
		switch {
		case !c.Open:
		case c.By == report.ByRedpact:
			redpact = append(redpact, c.Body)
		default:
			people = append(people, c.Body)
		}
	}
	return people, redpact
}

// mergeNext tells the agent what a delivery asks of it, or returns "" when the
// report is in no merge state. Merging or
// opening a pull request is a person's decision, and agents never merge or
// push the work themselves, so no text asks for that.
func mergeNext(state report.State, d evidence.Delivery, people, redpact []string) string {
	switch state {
	case report.StateMerging:
		if d.How == evidence.HowPR {
			return fmt.Sprintf("This work is being pushed to a pull request on origin/%s. Leave the worktree as it is until that ends; `redpact result` shows how it went.", d.Into)
		}
		return fmt.Sprintf("This work is being merged into %s. Leave the worktree as it is until that ends; `redpact result` shows how it went.", d.Into)
	case report.StateMerged:
		return fmt.Sprintf("This work is on %s. Nothing more to do here.", d.Into)
	case report.StatePROpen:
		return fmt.Sprintf("A pull request for this work is open at %s. People review and merge it on GitHub; nothing more to do here unless they ask for changes.", d.URL)
	case report.StateMergeFailed:
	default:
		return ""
	}
	if d.How == evidence.HowPR {
		if failed := pullRequestFailed(d, redpact); failed != "" {
			return join(failed, changeRequestsNext(people, nil))
		}
	}

	const again = "The user can ask Redpact to merge this code again; tell them and leave the code as it is."
	resubmit := "commit, run `redpact test --full`, then submit a new summary with " + summaryHint + "; a person then decides on it again."
	detail := d.Detail
	if detail == "" {
		detail = "the merge failed"
	}
	var failed string
	switch d.Reason {
	case evidence.ReasonConflict:
		// The change request the merge manager opened says what to do.
		failed = join(fmt.Sprintf("The merge into %s stopped on a conflict; nothing was merged.", d.Into), strings.Join(redpact, " "), fmt.Sprintf("Never merge into %s yourself.", d.Into))
	case evidence.ReasonTestsFailed:
		failed = fmt.Sprintf("Nothing was merged into %[1]s: the code merged with it did not pass (%[2]s). Merge %[1]s into this branch, fix what fails, %[3]s", d.Into, detail, resubmit)
	case evidence.ReasonAgentFailed, evidence.ReasonAgentOverreach:
		failed = fmt.Sprintf("Nothing was merged into %[1]s: Redpact's merge agent did not resolve the conflicts (%[2]s). Merge %[1]s into this branch, resolve the conflicts, %[3]s", d.Into, detail, resubmit)
	case evidence.ReasonUncommitted:
		failed = "Nothing was merged: this worktree has changes that are not committed. Commit them, run `redpact test --full`, then submit a new summary with " + summaryHint + "; a person then decides on the committed work."
	case evidence.ReasonTargetMoved:
		failed = fmt.Sprintf("Nothing was merged: %s. %s", detail, again)
	case evidence.ReasonTargetDirty:
		failed = fmt.Sprintf("Nothing was merged: %s. Tell the user; once those changes are committed or put away they can ask Redpact to merge this code again. Leave the code as it is.", detail)
	case evidence.ReasonCanceled:
		failed = "Nothing was merged: the Redpact runtime stopped during the merge. " + again
	default:
		failed = fmt.Sprintf("Nothing was merged: %s. Tell the user and wait for what they decide.", detail)
	}
	return join(failed, changeRequestsNext(people, nil))
}

// pullRequestFailed is what a pull request that was not opened, or was
// closed, asks of the agent; "" for the reasons a local merge shares.
func pullRequestFailed(d evidence.Delivery, redpact []string) string {
	const tell = "Tell the user and wait for what they decide."
	switch d.Reason {
	case evidence.ReasonConflict:
		return join(fmt.Sprintf("Merging origin/%s into this branch stopped on a conflict; nothing was pushed.", d.Into), strings.Join(redpact, " "), "Never push this branch yourself.")
	case evidence.ReasonBaseNotMerged:
		// The change request Redpact opened says what to do.
		return join(fmt.Sprintf("No pull request was opened: %s.", d.Detail), strings.Join(redpact, " "), "Never push this branch yourself.")
	case evidence.ReasonRemoteDiverged:
		return fmt.Sprintf("Nothing was pushed: %s. Tell the user; never push or force-push the branch yourself.", d.Detail)
	case evidence.ReasonPushFailed, evidence.ReasonGHFailed:
		return fmt.Sprintf("The pull request was not opened: %s. %s", d.Detail, tell)
	case evidence.ReasonPRClosed:
		return fmt.Sprintf("The pull request %s was closed without merging. %s", d.URL, tell)
	}
	return ""
}

// join puts sentences together, leaving out the empty ones.
func join(parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, " ")
}
