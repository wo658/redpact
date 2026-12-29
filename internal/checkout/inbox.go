package checkout

import (
	"slices"

	"github.com/wo658/redpact/internal/evidence"
)

// Group is where a piece of work stands for the person reviewing.
type Group string

const (
	// GroupNeedsYou: a report waits for review.
	GroupNeedsYou Group = "needs_you"
	// GroupBlocked: the work cannot go on as it is: new failures, a conflict,
	// a result Redpact cannot trust, or a failed merge.
	GroupBlocked Group = "blocked"
	// GroupInProgress: a run or a merge is under way, or the agent is still
	// working towards a report.
	GroupInProgress Group = "in_progress"
	// GroupIdle: nothing tested yet.
	GroupIdle Group = "idle"
	// GroupUnsubmitted: a branch with work of its own that Redpact has neither
	// tested nor received a report on, such as one an agent or a person
	// made by hand.
	GroupUnsubmitted Group = "unsubmitted"
	// GroupDone: merged or delivered as an open pull request.
	GroupDone Group = "done"
)

// rank orders the groups as the inbox shows them.
var rank = map[Group]int{GroupNeedsYou: 0, GroupBlocked: 1, GroupInProgress: 2, GroupUnsubmitted: 3, GroupIdle: 4, GroupDone: 5}

// Kind names a reason. The verdict's reasons keep their own names; they
// are spelled out rather than converted so the web's generated types list
// every kind.
type Kind string

const (
	KindNewFailures     Kind = "new_failures"
	KindConflict        Kind = "conflict"
	KindBaseMoved       Kind = "base_moved"
	KindSourceChanged   Kind = "source_changed"
	KindSettingsChanged Kind = "settings_changed"
	KindNotRun          Kind = "not_run"
	KindNotCompared     Kind = "not_compared"
	KindFlaky           Kind = "flaky"
	KindPartial         Kind = "partial"
	// KindBaseFailures: tests that fail here also fail on the base branch.
	KindBaseFailures Kind = "base_failures"
	// KindUncommitted: the worktree holds changes no commit has.
	KindUncommitted Kind = "uncommitted"
	KindRunning     Kind = "running"
	// KindQueued: a run waits; Count is its place in the queue.
	KindQueued Kind = "queued"
	// KindDelivering: the merge manager works on it; Detail is its state and,
	// while it waits, Count its place in the merge queue.
	KindDelivering Kind = "delivering"
	// KindDeliveryFailed: the merge stopped; Paths are the conflicts.
	KindDeliveryFailed Kind = "delivery_failed"
	KindMerged         Kind = "merged"
	// KindPROpen: Redpact opened a pull request; Detail is its URL.
	KindPROpen Kind = "pr_open"
	KindReview Kind = "review"
	// KindNoReport: the tests pass but the agent has not submitted a report.
	KindNoReport  Kind = "no_report"
	KindNotTested Kind = "not_tested"
	// KindChangesRequested: a merge did not land and Redpact asked for
	// changes the agent has not answered with a new summary; Count is how
	// many.
	KindChangesRequested Kind = "changes_requested"
	// KindAgentActive: an agent is at work in the checkout; Detail is the
	// agent state, editing or working.
	KindAgentActive Kind = "agent_active"
	// KindUnsubmittedWork: commits or changes of the branch's own that no
	// run tested and no report covers; Count is the commits ahead.
	KindUnsubmittedWork Kind = "unsubmitted"
)

// Reason says why work is in its group, with what the inbox row shows.
type Reason struct {
	Kind  Kind `json:"kind"`
	Count int  `json:"count,omitempty"`
	// Cases counts the failed test cases behind new_failures and
	// base_failures, when the tests' results were read.
	Cases  int      `json:"cases,omitempty"`
	Tests  []string `json:"tests,omitempty"`
	Paths  []string `json:"paths,omitempty"`
	Detail string   `json:"detail,omitempty"`
}

// Progress is one test of a run under way.
type Progress struct {
	Test   string `json:"test"`
	Status string `json:"status"`
	Result string `json:"result,omitempty"`
}

// RunProgress is a run under way.
type RunProgress struct {
	ID     string     `json:"id"`
	Status string     `json:"status"`
	Tests  []Progress `json:"tests"`
}

// Row is one checkout in the inbox.
type Row struct {
	Item    `tstype:",extends"`
	RepoID  string       `json:"repoId"`
	Repo    string       `json:"repo"`
	Group   Group        `json:"group"`
	Reasons []Reason     `json:"reasons"`
	Run     *RunProgress `json:"run" tstype:"RunProgress | null,required"`
}

// Inbox is a project's work, the rows that need a person first.
// Counts holds every group, zero or not.
type Inbox struct {
	ProjectID string        `json:"projectId"`
	Counts    map[Group]int `json:"counts" tstype:"{ [group in Group]: number }"`
	Rows      []Row         `json:"rows"`
	// Warnings name repositories, or single checkouts, whose work could not
	// be read.
	Warnings []string `json:"warnings"`
}

// NewInbox builds an inbox from rows already classified.
func NewInbox(project string, rows []Row) Inbox {
	in := Inbox{ProjectID: project, Counts: map[Group]int{GroupNeedsYou: 0, GroupBlocked: 0, GroupInProgress: 0, GroupUnsubmitted: 0, GroupIdle: 0, GroupDone: 0}, Rows: rows, Warnings: []string{}}
	if in.Rows == nil {
		in.Rows = []Row{}
	}
	Sort(in.Rows)
	for _, r := range in.Rows {
		in.Counts[r.Group]++
	}
	return in
}

// Classify places a checkout. last is its latest run, full the run its
// verdict comes from; either may be nil.
func Classify(it Item, last, full *evidence.Run) Row {
	row := Row{Item: it, Reasons: []Reason{}}
	row.Group, row.Reasons = place(it, last, full)
	if last != nil && active(last.Status) {
		row.Run = progress(last)
	}
	if row.Group == GroupDone {
		return row
	}
	// A test that fails anew can still hold cases that fail on the base too.
	n := testsIn(full, evidence.TestStateBrokenOnBase)
	cases := casesIn(full, func(t evidence.Test) int { return t.BaseFailures })
	if len(n) > 0 || cases > 0 {
		row.Reasons = append(row.Reasons, Reason{Kind: KindBaseFailures, Count: len(n), Tests: n, Cases: cases})
	}
	if it.Uncommitted != nil {
		row.Reasons = append(row.Reasons, Reason{Kind: KindUncommitted, Count: it.Uncommitted.Files})
	}
	if it.AgentState == AgentStateEditing || it.AgentState == AgentStateWorking {
		row.Reasons = append(row.Reasons, Reason{Kind: KindAgentActive, Detail: string(it.AgentState)})
		// Work nobody tested yet is under way while an agent writes it.
		if row.Group == GroupIdle || row.Group == GroupUnsubmitted {
			row.Group = GroupInProgress
		}
	}
	return row
}

func place(it Item, last, full *evidence.Run) (Group, []Reason) {
	var busy []Reason
	if last != nil && active(last.Status) {
		busy = append(busy, Reason{Kind: KindRunning, Detail: last.ID})
	}
	if it.QueuePosition != nil {
		busy = append(busy, Reason{Kind: KindQueued, Count: *it.QueuePosition})
	}
	switch it.Delivery.State {
	case evidence.DeliveryStateQueued, evidence.DeliveryStateMerging, evidence.DeliveryStateResolving, evidence.DeliveryStatePushing:
		busy = append(busy, Reason{Kind: KindDelivering, Detail: string(it.Delivery.State), Count: it.Delivery.Position})
	}
	if len(busy) > 0 {
		return GroupInProgress, busy
	}
	var state evidence.ReportState
	if it.Report != nil {
		state = it.Report.State
	}
	switch {
	// Git says it is merged whoever merged it, so a report or a delivery
	// that has not heard of it yet does not hold it back.
	case it.Delivery.State == evidence.DeliveryStateMerged || state == "merged" || it.Landed:
		// A previous merge does not cover new commits or working changes.
		if ownWork(it) {
			return GroupUnsubmitted, []Reason{{Kind: KindUnsubmittedWork, Count: deref(it.Ahead)}}
		}
		return GroupDone, []Reason{{Kind: KindMerged}}
	// An open pull request is as far as Redpact takes the work; the rest
	// is for people on GitHub.
	case it.Delivery.State == evidence.DeliveryStatePROpen:
		return GroupDone, []Reason{{Kind: KindPROpen, Detail: it.Delivery.URL}}
	case it.Delivery.State == evidence.DeliveryStateConflict || it.Delivery.State == evidence.DeliveryStateFailed:
		return GroupBlocked, []Reason{{Kind: KindDeliveryFailed, Paths: it.Delivery.Conflicts, Detail: deliveryDetail(it.Delivery)}}
	case state == "merge_failed":
		return GroupBlocked, []Reason{{Kind: KindDeliveryFailed}}
	}
	if it.Verdict == nil {
		if it.Report == nil && ownWork(it) {
			return GroupUnsubmitted, []Reason{{Kind: KindUnsubmittedWork, Count: deref(it.Ahead)}}
		}
		return GroupIdle, []Reason{{Kind: KindNotTested}}
	}
	why := verdictReasons(it, full)
	switch it.Verdict.State {
	case evidence.StateBlocked, evidence.StateUnverified:
		return GroupBlocked, why
	}
	if it.Report != nil && it.Report.OpenRequests > 0 {
		return GroupInProgress, append([]Reason{{Kind: KindChangesRequested, Count: it.Report.OpenRequests}}, why...)
	}
	switch state {
	case "review":
		return GroupNeedsYou, append([]Reason{{Kind: KindReview}}, why...)
	}
	if it.Verdict.State == evidence.StateReady {
		return GroupInProgress, []Reason{{Kind: KindNoReport}}
	}
	return GroupInProgress, why
}

// ownWork reports whether the branch holds work of its own: commits its
// base lacks or changes not committed yet.
func ownWork(it Item) bool {
	return deref(it.Ahead) > 0 || (it.Uncommitted != nil && it.Uncommitted.Files > 0)
}

func deref(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}

func verdictReasons(it Item, full *evidence.Run) []Reason {
	out := []Reason{}
	for _, r := range it.Verdict.Reasons {
		reason := Reason{Kind: Kind(r)}
		switch r {
		case evidence.ReasonNewFailures:
			reason.Tests = testsIn(full, evidence.TestStateNewFailure)
			reason.Count = len(reason.Tests)
			reason.Cases = casesIn(full, func(t evidence.Test) int { return t.NewFailures })
		case evidence.ReasonConflict:
			if full != nil {
				reason.Paths = full.Conflicts
				reason.Count = len(full.Conflicts)
			}
		case evidence.ReasonBaseMoved:
			if it.Behind != nil {
				reason.Count = *it.Behind
			}
		case evidence.ReasonFlaky:
			reason.Tests = testsIn(full, evidence.TestStateFlaky)
			reason.Count = len(reason.Tests)
		}
		out = append(out, reason)
	}
	// The verdict judges commands; a command that also fails on the base
	// can still hold cases that fail only here.
	if !slices.ContainsFunc(out, func(r Reason) bool { return r.Kind == KindNewFailures }) {
		if cases := casesIn(full, func(t evidence.Test) int { return t.NewFailures }); cases > 0 {
			var tests []string
			for _, t := range full.Tests {
				if t.NewFailures > 0 {
					tests = append(tests, t.Name)
				}
			}
			out = append(out, Reason{Kind: KindNewFailures, Count: len(tests), Tests: tests, Cases: cases})
		}
	}
	return out
}

func deliveryDetail(d evidence.Delivery) string {
	if d.Detail != "" {
		return d.Detail
	}
	return string(d.Reason)
}

func testsIn(run *evidence.Run, state evidence.TestState) []string {
	if run == nil {
		return nil
	}
	var out []string
	for _, t := range run.Tests {
		if t.State == state {
			out = append(out, t.Name)
		}
	}
	return out
}

func casesIn(run *evidence.Run, count func(evidence.Test) int) int {
	if run == nil {
		return 0
	}
	n := 0
	for _, t := range run.Tests {
		n += count(t)
	}
	return n
}

func active(s evidence.Status) bool {
	return s == evidence.StatusQueued || s == evidence.StatusRunning
}

func progress(run *evidence.Run) *RunProgress {
	p := &RunProgress{ID: run.ID, Status: string(run.Status), Tests: []Progress{}}
	for _, t := range run.Tests {
		p.Tests = append(p.Tests, Progress{Test: t.Name, Status: string(t.Status), Result: t.Result})
	}
	return p
}

// Sort orders rows by group, keeping each group's order.
func Sort(rows []Row) {
	slices.SortStableFunc(rows, func(a, b Row) int { return rank[a.Group] - rank[b.Group] })
}
