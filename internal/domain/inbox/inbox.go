// Package inbox sorts agent work by what it needs from a person: the review
// inbox of the web's home screen.
package inbox

import (
	"slices"

	"github.com/wo658/redpact/internal/domain/board"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/verdict"
)

// Group is where a piece of work stands for the person reviewing.
type Group string

const (
	// NeedsYou: a report waits for review.
	NeedsYou Group = "needs_you"
	// Blocked: the work cannot go on as it is: new failures, a conflict,
	// a result Redpact cannot trust, or a failed merge.
	Blocked Group = "blocked"
	// InProgress: a run or a merge is under way, or the agent is still
	// working towards a report.
	InProgress Group = "in_progress"
	// Idle: nothing tested yet.
	Idle Group = "idle"
	// Unsubmitted: a branch with work of its own that Redpact has neither
	// tested nor received a report on, such as one an agent or a person
	// made by hand.
	Unsubmitted Group = "unsubmitted"
	// Done: merged.
	Done Group = "done"
)

// rank orders the groups as the inbox shows them.
var rank = map[Group]int{NeedsYou: 0, Blocked: 1, InProgress: 2, Unsubmitted: 3, Idle: 4, Done: 5}

// Kind names a reason. The verdict's reasons keep their own
// names: new_failures, conflict, base_moved, source_changed, not_run,
// not_compared, flaky and partial.
type Kind string

const (
	NewFailures Kind = Kind(verdict.NewFailures)
	Conflict    Kind = Kind(verdict.Conflict)
	BaseMoved   Kind = Kind(verdict.BaseMoved)
	// BaseFailures: tests that fail here also fail on the base branch.
	BaseFailures Kind = "base_failures"
	// Uncommitted: the worktree holds changes no commit has.
	Uncommitted Kind = "uncommitted"
	Running     Kind = "running"
	// Queued: a run waits; Count is its place in the queue.
	Queued Kind = "queued"
	// Delivering: the merge manager works on it; Detail is its state and,
	// while it waits, Count its place in the merge queue.
	Delivering Kind = "delivering"
	// DeliveryFailed: the merge stopped; Paths are the conflicts.
	DeliveryFailed Kind = "delivery_failed"
	Merged         Kind = "merged"
	// PROpen: Redpact opened a pull request; Detail is its URL.
	PROpen Kind = "pr_open"
	Review Kind = "review"
	// NoReport: the tests pass but the agent has not submitted a report.
	NoReport  Kind = "no_report"
	NotTested Kind = "not_tested"
	// ChangesRequested: a person asked for changes the agent has not
	// answered with a new summary; Count is how many.
	ChangesRequested Kind = "changes_requested"
	// AgentActive: an agent is at work in the checkout; Detail is the
	// agent state, editing or working.
	AgentActive Kind = "agent_active"
	// UnsubmittedWork: commits or changes of the branch's own that no
	// run tested and no report covers; Count is the commits ahead.
	UnsubmittedWork Kind = "unsubmitted"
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
	board.Item
	RepoID  string       `json:"repoId"`
	Repo    string       `json:"repo"`
	Group   Group        `json:"group"`
	Reasons []Reason     `json:"reasons"`
	Run     *RunProgress `json:"run"`
}

// Inbox is a project's work, the rows that need a person first.
type Inbox struct {
	ProjectID string        `json:"projectId"`
	Counts    map[Group]int `json:"counts"`
	Rows      []Row         `json:"rows"`
	// Warnings name repositories, or single checkouts, whose work could not
	// be read.
	Warnings []string `json:"warnings"`
}

// New builds an inbox from rows already classified.
func New(project string, rows []Row) Inbox {
	in := Inbox{ProjectID: project, Counts: map[Group]int{NeedsYou: 0, Blocked: 0, InProgress: 0, Unsubmitted: 0, Idle: 0, Done: 0}, Rows: rows, Warnings: []string{}}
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
func Classify(it board.Item, last, full *evidence.Run) Row {
	row := Row{Item: it, Reasons: []Reason{}}
	row.Group, row.Reasons = place(it, last, full)
	if last != nil && active(last.Status) {
		row.Run = progress(last)
	}
	if row.Group == Done {
		return row
	}
	// A test that fails anew can still hold cases that fail on the base too.
	n := testsIn(full, verdict.BrokenOnBase)
	cases := casesIn(full, func(t evidence.Test) int { return t.BaseFailures })
	if len(n) > 0 || cases > 0 {
		row.Reasons = append(row.Reasons, Reason{Kind: BaseFailures, Count: len(n), Tests: n, Cases: cases})
	}
	if it.Uncommitted != nil {
		row.Reasons = append(row.Reasons, Reason{Kind: Uncommitted, Count: it.Uncommitted.Files})
	}
	if it.AgentState == board.Editing || it.AgentState == board.Working {
		row.Reasons = append(row.Reasons, Reason{Kind: AgentActive, Detail: string(it.AgentState)})
		// Work nobody tested yet is under way while an agent writes it.
		if row.Group == Idle || row.Group == Unsubmitted {
			row.Group = InProgress
		}
	}
	return row
}

func place(it board.Item, last, full *evidence.Run) (Group, []Reason) {
	var busy []Reason
	if last != nil && active(last.Status) {
		busy = append(busy, Reason{Kind: Running, Detail: last.ID})
	}
	if it.QueuePosition != nil {
		busy = append(busy, Reason{Kind: Queued, Count: *it.QueuePosition})
	}
	switch it.Delivery.State {
	case evidence.DeliveryQueued, evidence.DeliveryMerging, evidence.DeliveryResolving, evidence.DeliveryPushing:
		busy = append(busy, Reason{Kind: Delivering, Detail: string(it.Delivery.State), Count: it.Delivery.Position})
	}
	if len(busy) > 0 {
		return InProgress, busy
	}
	state := ""
	if it.Report != nil {
		state = it.Report.State
	}
	switch {
	// Git says it is merged whoever merged it, so a report or a delivery
	// that has not heard of it yet does not hold it back.
	case it.Delivery.State == evidence.DeliveryMerged || state == "merged" || it.Landed:
		return Done, []Reason{{Kind: Merged}}
	// An open pull request is as far as Redpact takes the work; the rest
	// is for people on GitHub.
	case it.Delivery.State == evidence.DeliveryPROpen:
		return Done, []Reason{{Kind: PROpen, Detail: it.Delivery.URL}}
	case it.Delivery.State == evidence.DeliveryConflict || it.Delivery.State == evidence.DeliveryFailed:
		return Blocked, []Reason{{Kind: DeliveryFailed, Paths: it.Delivery.Conflicts, Detail: deliveryDetail(it.Delivery)}}
	case state == "merge_failed":
		return Blocked, []Reason{{Kind: DeliveryFailed}}
	}
	if it.Verdict == nil {
		if it.Report == nil && ownWork(it) {
			return Unsubmitted, []Reason{{Kind: UnsubmittedWork, Count: deref(it.Ahead)}}
		}
		return Idle, []Reason{{Kind: NotTested}}
	}
	why := verdictReasons(it, full)
	switch it.Verdict.State {
	case verdict.Blocked, verdict.Unverified:
		return Blocked, why
	}
	if it.Report != nil && it.Report.OpenRequests > 0 {
		return InProgress, append([]Reason{{Kind: ChangesRequested, Count: it.Report.OpenRequests}}, why...)
	}
	switch state {
	case "review":
		return NeedsYou, append([]Reason{{Kind: Review}}, why...)
	}
	if it.Verdict.State == verdict.Ready {
		return InProgress, []Reason{{Kind: NoReport}}
	}
	return InProgress, why
}

// ownWork reports whether the branch holds work of its own: commits its
// base lacks or changes not committed yet.
func ownWork(it board.Item) bool {
	return deref(it.Ahead) > 0 || (it.Uncommitted != nil && it.Uncommitted.Files > 0)
}

func deref(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}

func verdictReasons(it board.Item, full *evidence.Run) []Reason {
	out := []Reason{}
	for _, r := range it.Verdict.Reasons {
		reason := Reason{Kind: Kind(r)}
		switch r {
		case verdict.NewFailures:
			reason.Tests = testsIn(full, verdict.NewFailure)
			reason.Count = len(reason.Tests)
			reason.Cases = casesIn(full, func(t evidence.Test) int { return t.NewFailures })
		case verdict.Conflict:
			if full != nil {
				reason.Paths = full.Conflicts
				reason.Count = len(full.Conflicts)
			}
		case verdict.BaseMoved:
			if it.Behind != nil {
				reason.Count = *it.Behind
			}
		case verdict.Flaky:
			reason.Tests = testsIn(full, verdict.FlakyTest)
			reason.Count = len(reason.Tests)
		}
		out = append(out, reason)
	}
	// The verdict judges commands; a command that also fails on the base
	// can still hold cases that fail only here.
	if !slices.ContainsFunc(out, func(r Reason) bool { return r.Kind == NewFailures }) {
		if cases := casesIn(full, func(t evidence.Test) int { return t.NewFailures }); cases > 0 {
			var tests []string
			for _, t := range full.Tests {
				if t.NewFailures > 0 {
					tests = append(tests, t.Name)
				}
			}
			out = append(out, Reason{Kind: NewFailures, Count: len(tests), Tests: tests, Cases: cases})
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

func testsIn(run *evidence.Run, state verdict.TestState) []string {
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
	return s == evidence.Queued || s == evidence.Running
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
