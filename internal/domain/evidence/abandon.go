package evidence

import (
	"slices"
	"time"

	"github.com/wo658/redpact/internal/domain/verdict"
)

// AbandonedWarning is added to a run that a runtime left unfinished.
const AbandonedWarning = "The runtime stopped before this run finished, so it has no results. Run `redpact test` again."

// AbandonedDetail explains each test of an abandoned run.
const AbandonedDetail = "the runtime stopped before this test finished"

// Unfinished reports whether the run is still queued or running.
func (i Info) Unfinished() bool {
	return i.Status == Queued || i.Status == Running
}

// Abandon closes a run that a runtime left queued or running, for example
// after a crash. A finished or canceled run is returned unchanged.
func Abandon(run Run, at time.Time) Run {
	if !run.Unfinished() {
		return run
	}
	run.Status = Canceled
	run.Result = ""
	run.FinishedAt = at
	run.Verdict = Verdict{State: verdict.Unverified, Reasons: []verdict.Reason{verdict.NotRun}}
	// Copy the slices so the caller's run is left as it was.
	run.Warnings = append(slices.Clone(run.Warnings), AbandonedWarning)
	run.Tests = slices.Clone(run.Tests)
	for i, t := range run.Tests {
		if t.Status == Queued || t.Status == Running {
			t.Status = Canceled
			t.Detail = AbandonedDetail
			run.Tests[i] = t
		}
	}
	return run
}
