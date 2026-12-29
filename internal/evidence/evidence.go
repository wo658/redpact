// Package evidence is the run model as it appears in CLI
// output, the runtime API, events and stored records, with the rules that judge it: the run and
// checkout IDs, each test's state next to the base branch and the
// rule-based merge verdict. It also holds what Redpact records about the
// agents it starts (AgentRecord, AgentItem), which events carry; which
// environment variables reach test commands and which values are masked
// (FilterEnv, Masker); and how a workspace volume catches up with a
// worktree (SyncDiff, SyncAll).
package evidence

import (
	"encoding/json"
	"time"

	"github.com/wo658/redpact/internal/config"
)

// Status is where a run or test is in its life.
type Status string

const (
	StatusQueued   Status = "queued"
	StatusRunning  Status = "running"
	StatusFinished Status = "finished"
	StatusCanceled Status = "canceled"
)

// Result is a finished run's outcome.
type Result string

const (
	ResultPassed Result = "passed"
	ResultFailed Result = "failed"
)

// PurposeMerge marks a run the merge manager made in its merge worktree. It
// carries the delivering checkout's ID but says nothing about that
// checkout's own code.
const PurposeMerge = "merge"

// Info is a run without its tests.
type Info struct {
	ID         string `json:"id,omitempty"`
	CheckoutID string `json:"checkoutId,omitempty"`
	Worktree   string `json:"worktree"`
	Status     Status `json:"status"`
	// Purpose is PurposeMerge for the merge manager's run on merged code;
	// empty for a run of the worktree itself.
	Purpose    string    `json:"purpose,omitempty"`
	Result     Result    `json:"result,omitempty"`
	Verdict    Verdict   `json:"verdict"`
	StartedAt  time.Time `json:"startedAt,omitzero"`
	FinishedAt time.Time `json:"finishedAt,omitzero"`
	Source     *Source   `json:"source,omitempty"`
	// Base is the base branch as it was when the run started; nil when the
	// repository has none.
	Base *BaseRef `json:"base,omitempty"`
	// Conflicts lists the paths that conflict when the worktree's HEAD is
	// merged into Base.
	Conflicts []string `json:"conflicts,omitempty"`
	// Scope is what the run covered; empty in records made
	// before scopes, which ran whole default lists or named tests.
	Scope config.Scope `json:"scope,omitempty"`
	// Escalated says why a change run became a full run.
	Escalated config.Escalation `json:"escalated,omitempty"`
	// MergeBase is the commit the changes were counted from.
	MergeBase string `json:"mergeBase,omitempty"`
	// Settings is config.TestsDigest of the settings the run used; empty when
	// they changed while it was queued and in records made before it was kept.
	Settings string        `json:"settings,omitempty"`
	Skipped  []config.Skip `json:"skipped,omitempty"`
	// Warnings point out settings that work but should change.
	Warnings []string `json:"warnings,omitempty"`
}

// Run is one run with its tests, as stored, listed and printed.
type Run struct {
	Info  `tstype:",extends"`
	Tests []Test `json:"tests"`
}

// Test is one test command's run. Its exit code decides the result; the log
// kept beside the run says why.
type Test struct {
	Name    string      `json:"name"`
	Mode    config.Mode `json:"mode"`
	Command string      `json:"command"`
	// Narrowed is true when Command is the test's change command.
	Narrowed   bool   `json:"narrowed,omitempty"`
	Status     Status `json:"status"`
	Result     string `json:"result,omitempty"`
	ExitCode   *int   `json:"exitCode,omitempty"`
	Detail     string `json:"detail,omitempty"`
	DurationMs *int64 `json:"durationMs,omitempty"`
	// State says what the result means next to the base branch; empty until
	// the command ran to its end.
	State TestState `json:"state,omitempty"`
	// Runs counts this command's finished results on this same code, this
	// one included: the more, the more the state can be trusted.
	Runs int `json:"runs,omitempty"`
	// Conditions is a digest of what decides the result besides the code and
	// the command: the test's environment, its services, the workspace and
	// the local values. Only results under the same conditions are repeats of
	// each other. Empty in records made before it was kept.
	Conditions string `json:"conditions,omitempty"`
	// Base is the same command's result on the base branch, set when a
	// failure was compared.
	Base *BaseTest `json:"base,omitempty"`
	// CaseCounts counts the cases the test's results name; nil when it has
	// no results setting or none of them could be read. Results read in
	// part, such as some of several files, are counted as far as they were
	// read.
	CaseCounts *CaseCounts `json:"caseCounts,omitempty"`
	// Cases are the failed cases, at most MaxCases. A client names one by
	// its index here.
	Cases []Case `json:"cases,omitempty"`
	// NewFailures and BaseFailures count the failed cases the base branch
	// passes or does not have, and those it fails too, over all failed
	// cases, not only those kept. Both stay zero, and are left out of the
	// JSON, unless CasesCompared.
	NewFailures  int `json:"-"`
	BaseFailures int `json:"-"`
	// CasesCompared is true when the failed cases were compared with the
	// base branch; then both counts are written, zero included.
	CasesCompared bool `json:"-"`
}

// testFields is Test without its JSON methods.
type testFields Test

// testJSON is Test as written: the case comparison counts are present
// exactly when the cases were compared.
type testJSON struct {
	testFields
	NewFailures  *int `json:"newFailures,omitempty"`
	BaseFailures *int `json:"baseFailures,omitempty"`
}

// MarshalJSON writes newFailures and baseFailures only when the cases
// were compared.
func (t Test) MarshalJSON() ([]byte, error) {
	out := testJSON{testFields: testFields(t)}
	if t.CasesCompared {
		out.NewFailures, out.BaseFailures = &t.NewFailures, &t.BaseFailures
	}
	return json.Marshal(out)
}

// UnmarshalJSON reads a test, compared when either count is present.
func (t *Test) UnmarshalJSON(data []byte) error {
	var in testJSON
	if err := json.Unmarshal(data, &in); err != nil {
		return err
	}
	*t = Test(in.testFields)
	if in.NewFailures != nil || in.BaseFailures != nil {
		t.CasesCompared = true
	}
	if in.NewFailures != nil {
		t.NewFailures = *in.NewFailures
	}
	if in.BaseFailures != nil {
		t.BaseFailures = *in.BaseFailures
	}
	return nil
}

// BaseRef is a base branch and the commit it pointed at.
type BaseRef struct {
	Branch string `json:"branch"`
	Commit string `json:"commit"`
}

// BaseTest is a command's result on the base branch. Its log is kept as the
// test BaseLog names.
type BaseTest struct {
	Result     string `json:"result"`
	ExitCode   *int   `json:"exitCode,omitempty"`
	Detail     string `json:"detail,omitempty"`
	DurationMs *int64 `json:"durationMs,omitempty"`
}

// BaseLog is the name a test's base branch log is kept and streamed under.
func BaseLog(test string) string { return test + "@base" }

// Verdict is the merge verdict with its reasons; Reasons is never null.
type Verdict struct {
	State   State    `json:"state"`
	Reasons []Reason `json:"reasons"`
}

// Source is the code a run used at its start and end.
type Source struct {
	Start *SourceState `json:"start,omitempty"`
	End   *SourceState `json:"end,omitempty"`
}

// SourceState is a commit and a hash of uncommitted changes, empty when
// the worktree is clean. Tree is the Git tree of everything in the worktree
// that is not ignored, so it stays the same when the changes are committed
// as they are; records made before it existed have none.
type SourceState struct {
	Commit  string `json:"commit"`
	Changes string `json:"changes"`
	Tree    string `json:"tree,omitempty"`
}

// Same reports whether two states hold the same code. Trees decide when
// both are known; otherwise the commit and the changes must match.
func (s SourceState) Same(o SourceState) bool {
	if s.Tree != "" && o.Tree != "" {
		return s.Tree == o.Tree
	}
	return s.Commit == o.Commit && s.Changes == o.Changes
}

// Tally counts how often a command passed and failed on one tree under the
// same conditions among runs: a failure before a missing value was set says
// nothing about how steady the test is. Commands that did not run to their end are left out.
func Tally(runs []Run, tree, name, command, conditions string) (passes, fails int) {
	if tree == "" {
		return 0, 0
	}
	for _, run := range runs {
		if run.Source == nil || run.Source.Start == nil || run.Source.End == nil {
			continue
		}
		if run.Source.Start.Tree != tree || run.Source.End.Tree != tree {
			continue
		}
		for _, t := range run.Tests {
			if t.Name != name || t.Command != command || t.Conditions != conditions {
				continue
			}
			switch t.Result {
			case "passed":
				passes++
			case "failed":
				fails++
			}
		}
	}
	return passes, fails
}
