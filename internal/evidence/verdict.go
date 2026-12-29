package evidence

// State is the overall verdict.
type State string

const (
	StateReady      State = "ready"
	StateBlocked    State = "blocked"
	StateStale      State = "stale"
	StateUnverified State = "unverified"
)

// Reason explains a verdict that is not ready.
type Reason string

const (
	// ReasonNewFailures: a command or case fails only here.
	ReasonNewFailures Reason = "new_failures"
	// ReasonConflict: the branch does not merge into the base branch cleanly.
	ReasonConflict Reason = "conflict"
	// ReasonBaseMoved: the base branch has new commits since the run.
	ReasonBaseMoved Reason = "base_moved"
	// ReasonSourceChanged: the code differs from the code the run tested.
	ReasonSourceChanged Reason = "source_changed"
	// ReasonSettingsChanged: the settings that decide the tests differ from
	// those the run used.
	ReasonSettingsChanged Reason = "settings_changed"
	// ReasonNotRun: a command did not run to its end.
	ReasonNotRun Reason = "not_run"
	// ReasonNotCompared: a failure could not be compared with the base branch.
	ReasonNotCompared Reason = "not_compared"
	// ReasonFlaky: a command failed that has also passed on the same code.
	ReasonFlaky Reason = "flaky"
	// ReasonPartial: the run left default tests out or narrowed them, so it is
	// not evidence for a merge.
	ReasonPartial Reason = "partial"
)

// TestState says what one command's result means next to the base branch.
type TestState string

const (
	TestStateHealthy      TestState = "healthy"
	TestStateNewFailure   TestState = "new_failure"
	TestStateBrokenOnBase TestState = "broken_on_base"
	TestStateFlaky        TestState = "flaky"
	TestStateNotCompared  TestState = "not_compared"
)

// Classify compares a finished command with the base branch. passes and
// fails include this run and all earlier results on this same code.
func (t Test) Classify(sameTree bool, passes, fails int) TestState {
	switch {
	case passes > 0 && fails > 0:
		return TestStateFlaky
	case Result(t.Result) == ResultPassed:
		return TestStateHealthy
	case t.Base == nil:
		return TestStateNotCompared
	case Result(t.Base.Result) == ResultPassed:
		return TestStateNewFailure
	case Result(t.Base.Result) != ResultFailed:
		return TestStateNotCompared
	}

	// Two failing exits can hide different failures. On the base tree
	// itself the comparison reuses this very run.
	switch {
	case sameTree:
		return TestStateBrokenOnBase
	case !t.CasesCompared:
		return TestStateNotCompared
	case t.NewFailures > 0:
		return TestStateNewFailure
	case t.BaseFailures > 0:
		return TestStateBrokenOnBase
	default:
		return TestStateNotCompared
	}
}

// Facts are what a run established.
type Facts struct {
	// SourceChanged is true when the worktree's code differed between the
	// start and the end of the run, so the results may not match the code.
	SourceChanged bool
	// SettingsChanged is true when the settings changed between picking the
	// tests and running them, so the run covers neither version.
	SettingsChanged bool
	// NotRun is true when a command did not run to its end.
	NotRun bool
	// NewFailures counts commands with a new failure.
	NewFailures int
	// Uncompared counts failures that could not be compared.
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
// unverified. Confirmed base failures do not count against the worktree.
func Decide(f Facts) Verdict {
	if f.SourceChanged {
		reasons := []Reason{ReasonSourceChanged}
		if f.SettingsChanged {
			reasons = append(reasons, ReasonSettingsChanged)
		}
		if f.NotRun {
			reasons = append(reasons, ReasonNotRun)
		}
		if f.NewFailures+f.Uncompared > 0 {
			reasons = append(reasons, ReasonNotCompared)
		}
		if f.Partial {
			reasons = append(reasons, ReasonPartial)
		}
		return Verdict{State: StateUnverified, Reasons: reasons}
	}
	var blocked []Reason
	if f.NewFailures > 0 {
		blocked = append(blocked, ReasonNewFailures)
	}
	if f.Conflict {
		blocked = append(blocked, ReasonConflict)
	}
	if len(blocked) > 0 {
		if f.SettingsChanged {
			blocked = append(blocked, ReasonSettingsChanged)
		}
		return Verdict{State: StateBlocked, Reasons: blocked}
	}
	var unknown []Reason
	if f.SettingsChanged {
		unknown = append(unknown, ReasonSettingsChanged)
	}
	if f.NotRun {
		unknown = append(unknown, ReasonNotRun)
	}
	if f.Uncompared > 0 {
		unknown = append(unknown, ReasonNotCompared)
	}
	if f.FlakyFailures > 0 {
		unknown = append(unknown, ReasonFlaky)
	}
	if f.Partial {
		unknown = append(unknown, ReasonPartial)
	}
	if len(unknown) > 0 {
		return Verdict{State: StateUnverified, Reasons: unknown}
	}
	return Verdict{State: StateReady, Reasons: []Reason{}}
}

// Moved says what changed since the run a verdict comes from.
type Moved struct {
	// Source: the worktree holds other code than the run tested.
	Source bool
	// Settings: the settings that decide the tests are not the run's.
	Settings bool
	// Base: the base branch is at another commit than during the run.
	Base bool
}

// Current is a run's verdict as of now: stale once the code, the settings or
// the base branch moved, whatever the run had found.
func Current(v Verdict, m Moved) Verdict {
	var reasons []Reason
	if m.Source {
		reasons = append(reasons, ReasonSourceChanged)
	}
	if m.Settings {
		reasons = append(reasons, ReasonSettingsChanged)
	}
	if m.Base {
		reasons = append(reasons, ReasonBaseMoved)
	}
	if len(reasons) == 0 {
		// A stored verdict may have been read back without its reasons.
		return Verdict{State: v.State, Reasons: append([]Reason{}, v.Reasons...)}
	}
	return Verdict{State: StateStale, Reasons: reasons}
}
