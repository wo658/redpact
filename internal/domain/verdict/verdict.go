// Package verdict turns test facts into a rule-based merge verdict
// (decision 0013).
package verdict

// State is the overall verdict.
type State string

const (
	Ready      State = "ready"
	Blocked    State = "blocked"
	Stale      State = "stale"
	Unverified State = "unverified"
)

// Reason explains a verdict that is not ready.
type Reason string

const (
	// NewFailures: a command fails here and passes on the base branch.
	NewFailures Reason = "new_failures"
	// Conflict: the branch does not merge into the base branch cleanly.
	Conflict Reason = "conflict"
	// BaseMoved: the base branch has new commits since the run.
	BaseMoved Reason = "base_moved"
	// SourceChanged: the code differs from the code the run tested.
	SourceChanged Reason = "source_changed"
	// NotRun: a command did not run to its end.
	NotRun Reason = "not_run"
	// NotCompared: a failure could not be compared with the base branch.
	NotCompared Reason = "not_compared"
	// Flaky: a command failed that has also passed on the same code.
	Flaky Reason = "flaky"
	// Partial: the run left default tests out or narrowed them, so it is
	// not evidence for a merge (decision 0016).
	Partial Reason = "partial"
)

// Verdict is the state with the reasons that led to it.
type Verdict struct {
	State   State
	Reasons []Reason
}

// TestState says what one command's result means next to the base branch.
type TestState string

const (
	Healthy      TestState = "healthy"
	NewFailure   TestState = "new_failure"
	BrokenOnBase TestState = "broken_on_base"
	FlakyTest    TestState = "flaky"
	Uncompared   TestState = "not_compared"
)

// Outcome is how a command ended, or Unknown when it did not run to its end
// or was not run at all.
type Outcome int

const (
	Unknown Outcome = iota
	Passed
	Failed
)

// Classify gives a command that ran to its end here its state. base is its
// outcome on the base branch. passes and fails count its results on this
// same code, this run included; both above zero mean it does not always
// give the same answer.
func Classify(here, base Outcome, passes, fails int) TestState {
	switch {
	case passes > 0 && fails > 0:
		return FlakyTest
	case here == Passed:
		return Healthy
	case base == Failed:
		return BrokenOnBase
	case base == Passed:
		return NewFailure
	default:
		return Uncompared
	}
}

// Facts are what a run established.
type Facts struct {
	// SourceChanged is true when the worktree's code differed between the
	// start and the end of the run, so the results may not match the code.
	SourceChanged bool
	// NotRun is true when a command did not run to its end.
	NotRun bool
	// NewFailures counts commands that fail here and pass on the base.
	NewFailures int
	// Uncompared counts failures with no result on the base branch.
	Uncompared int
	// FlakyFailures counts failed commands that also passed on this code.
	FlakyFailures int
	// Conflict is true when the branch does not merge into the base cleanly.
	Conflict bool
	// Partial is true for any run that was not a full run.
	Partial bool
}

// Decide applies the verdict rules to the facts. Results of code that
// changed under the run prove nothing. Otherwise a certain problem blocks,
// and anything left unknown, a partial run included, makes the verdict
// unverified. A command that
// fails on the base branch too does not count against the worktree.
func Decide(f Facts) Verdict {
	if f.SourceChanged {
		reasons := []Reason{SourceChanged}
		if f.NotRun {
			reasons = append(reasons, NotRun)
		}
		if f.NewFailures+f.Uncompared > 0 {
			reasons = append(reasons, NotCompared)
		}
		if f.Partial {
			reasons = append(reasons, Partial)
		}
		return Verdict{State: Unverified, Reasons: reasons}
	}
	var blocked []Reason
	if f.NewFailures > 0 {
		blocked = append(blocked, NewFailures)
	}
	if f.Conflict {
		blocked = append(blocked, Conflict)
	}
	if len(blocked) > 0 {
		return Verdict{State: Blocked, Reasons: blocked}
	}
	var unknown []Reason
	if f.NotRun {
		unknown = append(unknown, NotRun)
	}
	if f.Uncompared > 0 {
		unknown = append(unknown, NotCompared)
	}
	if f.FlakyFailures > 0 {
		unknown = append(unknown, Flaky)
	}
	if f.Partial {
		unknown = append(unknown, Partial)
	}
	if len(unknown) > 0 {
		return Verdict{State: Unverified, Reasons: unknown}
	}
	return Verdict{State: Ready}
}

// Moved says what changed since the run a verdict comes from.
type Moved struct {
	// Source: the worktree holds other code than the run tested.
	Source bool
	// Base: the base branch is at another commit than during the run.
	Base bool
}

// Current is a run's verdict as of now: stale once the code or the base
// branch moved, whatever the run had found.
func Current(v Verdict, m Moved) Verdict {
	var reasons []Reason
	if m.Source {
		reasons = append(reasons, SourceChanged)
	}
	if m.Base {
		reasons = append(reasons, BaseMoved)
	}
	if len(reasons) == 0 {
		return v
	}
	return Verdict{State: Stale, Reasons: reasons}
}
