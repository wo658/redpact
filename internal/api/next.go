package api

import (
	"fmt"
	"slices"
	"strings"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/report"
)

// SummaryHint shows how to submit a summary. A next that names it ends
// with how to write the report (WithStyle).
const SummaryHint = "`redpact result --summary-file <file>`"

// GitMissingNext is the next step wherever git cannot run.
const GitMissingNext = "Git is missing or cannot run. Ask the user to run `redpact doctor` and install what it lists."

// WithStyle ends a next that asks for a summary with how to write the
// report: the agent reads it at the moment it writes one.
func WithStyle(next string, style config.Report) string {
	if !strings.Contains(next, SummaryHint) {
		return next
	}
	return next + " " + style.Instruction()
}

// reportNext tells the agent what the report's state asks of it. A delivery
// comes first, then open change requests: nothing else matters until they
// are met.
func reportNext(v report.View, link string) string {
	people, redpact := openRequests(v.ChangeRequests)
	if merge := mergeNext(v.State, v.Delivery, people, redpact); merge != "" {
		return merge
	}
	if asked := changeRequestsNext(people, redpact); asked != "" {
		if len(people) == 0 {
			// The merge manager's request says all of it.
			return asked
		}
		return asked + " Make them, run `redpact test --full`, then submit a new summary with " + SummaryHint + "."
	}
	problem, fix := verdictProblem(v.Facts.Verdict)
	if v.State == evidence.ReportStateDraft {
		if problem == "" && v.Facts.Uncommitted {
			return "Commit the tested changes as they are, then submit your summary with " + SummaryHint + ". A report covers committed work only."
		}
		if problem == "" {
			return "Submit your summary with " + SummaryHint + "."
		}
		return fmt.Sprintf("%s. %s, then submit your summary with %s.", upperFirst(problem), fix, SummaryHint)
	}
	// In review.
	switch {
	case v.Summary != nil && v.Summary.Stale && problem == "":
		return "The code changed after the summary was written. Submit a new summary with " + SummaryHint + "."
	case v.Summary != nil && v.Summary.Stale:
		return fmt.Sprintf("The code changed after the summary was written, and %s. Run `redpact test --full`, then submit a new summary with %s.", problem, SummaryHint)
	case problem != "":
		return fmt.Sprintf("%s. %s, then submit a new summary with %s. The report is waiting for a person, who sees this verdict.", upperFirst(problem), fix, SummaryHint)
	}
	return fmt.Sprintf("The report is waiting for a person to review it at %s. Wait for their decision; never merge your own work.", link)
}

// verdictProblem says, as a clause, why a verdict is not ready, and how to
// start on it; both are empty for a ready verdict.
func verdictProblem(v *evidence.Verdict) (problem, fix string) {
	switch {
	case v == nil:
		return "no full run has finished here yet", "Run `redpact test --full`"
	case v.State == evidence.StateReady:
		return "", ""
	}
	reasons := make([]string, len(v.Reasons))
	for i, r := range v.Reasons {
		reasons[i] = string(r)
	}
	return fmt.Sprintf("the verdict is %s (%s), not ready", v.State, strings.Join(reasons, ", ")), "Fix what `redpact test --full` reports and run it again"
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// changeRequestsNext quotes the open change requests people wrote and
// repeats the ones the merge manager added, which are instructions already;
// it returns "" when there are none.
func changeRequestsNext(people, redpact []string) string {
	var asked string
	if len(people) > 0 {
		quoted := make([]string, len(people))
		for i, body := range people {
			quoted[i] = fmt.Sprintf("%q", body)
		}
		asked = "A person asked for changes: " + strings.Join(quoted, "; ") + "."
	}
	return join(asked, strings.Join(redpact, " "))
}

// askedBy splits a stored report's open requests into what people asked
// and what the merge manager did; redpact holds the bodies of the latter.
func askedBy(r *StatusReport, redpact []string) (people, byRedpact []string) {
	left := slices.Clone(redpact)
	for _, body := range r.ChangeRequests {
		if i := slices.Index(left, body); i >= 0 {
			left = slices.Delete(left, i, i+1)
			byRedpact = append(byRedpact, body)
			continue
		}
		people = append(people, body)
	}
	return people, byRedpact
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
func mergeNext(state evidence.ReportState, d evidence.Delivery, people, redpact []string) string {
	switch state {
	case evidence.ReportStateMerging:
		if d.How == evidence.HowPR {
			return fmt.Sprintf("This work is being pushed to a pull request on origin/%s. Leave the worktree as it is until that ends; `redpact result` shows how it went.", d.Into)
		}
		return fmt.Sprintf("This work is being merged into %s. Leave the worktree as it is until that ends; `redpact result` shows how it went.", d.Into)
	case evidence.ReportStateMerged:
		return fmt.Sprintf("This work is on %s. Nothing more to do here.", d.Into)
	case evidence.ReportStatePROpen:
		return fmt.Sprintf("A pull request for this work is open at %s. People review and merge it on GitHub; nothing more to do here unless they ask for changes.", d.URL)
	case evidence.ReportStateMergeFailed:
	default:
		return ""
	}
	if d.How == evidence.HowPR {
		if failed := pullRequestFailed(d, redpact); failed != "" {
			return join(failed, changeRequestsNext(people, nil))
		}
	}

	const again = "The user can ask Redpact to merge this code again; tell them and leave the code as it is."
	resubmit := "commit, run `redpact test --full`, then submit a new summary with " + SummaryHint + "; a person then decides on it again."
	detail := d.Detail
	if detail == "" {
		detail = "the merge failed"
	}
	var failed string
	switch d.Reason {
	case evidence.DeliveryReasonConflict:
		// The change request the merge manager opened says what to do.
		failed = join(fmt.Sprintf("The merge into %s stopped on a conflict; nothing was merged.", d.Into), strings.Join(redpact, " "), fmt.Sprintf("Never merge into %s yourself.", d.Into))
	case evidence.DeliveryReasonTestsFailed:
		failed = fmt.Sprintf("Nothing was merged into %[1]s: the code merged with it did not pass (%[2]s). Merge %[1]s into this branch, fix what fails, %[3]s", d.Into, detail, resubmit)
	case evidence.DeliveryReasonAgentFailed, evidence.DeliveryReasonAgentOverreach:
		failed = fmt.Sprintf("Nothing was merged into %[1]s: Redpact's merge agent did not resolve the conflicts (%[2]s). Merge %[1]s into this branch, resolve the conflicts, %[3]s", d.Into, detail, resubmit)
	case evidence.DeliveryReasonUncommitted:
		failed = "Nothing was merged: this worktree has changes that are not committed. Commit them, run `redpact test --full`, then submit a new summary with " + SummaryHint + "; a person then decides on the committed work."
	case evidence.DeliveryReasonTargetMoved:
		failed = fmt.Sprintf("Nothing was merged: %s. %s", detail, again)
	case evidence.DeliveryReasonTargetDirty:
		failed = fmt.Sprintf("Nothing was merged: %s. Tell the user; once those changes are committed or put away they can ask Redpact to merge this code again. Leave the code as it is.", detail)
	case evidence.DeliveryReasonCanceled:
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
	case evidence.DeliveryReasonConflict:
		return join(fmt.Sprintf("Merging origin/%s into this branch stopped on a conflict; nothing was pushed.", d.Into), strings.Join(redpact, " "), "Never push this branch yourself.")
	case evidence.DeliveryReasonBaseNotMerged:
		// The change request Redpact opened says what to do.
		return join(fmt.Sprintf("No pull request was opened: %s.", d.Detail), strings.Join(redpact, " "), "Never push this branch yourself.")
	case evidence.DeliveryReasonRemoteDiverged:
		return fmt.Sprintf("Nothing was pushed: %s. Tell the user; never push or force-push the branch yourself.", d.Detail)
	case evidence.DeliveryReasonPushFailed, evidence.DeliveryReasonGHFailed:
		return fmt.Sprintf("The pull request was not opened: %s. %s", d.Detail, tell)
	case evidence.DeliveryReasonPRClosed:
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
