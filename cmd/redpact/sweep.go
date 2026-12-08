package main

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/store"
)

// sweepEvery is how often the runtime sweeps.
const sweepEvery = 10 * time.Minute

// sweeper cleans up the data folder's resources on the engine; runs says
// which runs the runtime is running, and may be nil for a release.
func sweeper(home string, runs runner.Runs, log io.Writer) *runner.Sweeper {
	return &runner.Sweeper{
		Home:     evidence.RepoID(home),
		Engine:   docker.Docker{},
		Runs:     runs,
		Uses:     store.New(home).Uses(),
		Paths:    store.FS{},
		Worktree: git.CLI{},
		Now:      systemClock{}.Now,
		TryLock:  store.New(home).TryLockSession,
		Merged: func(ctx context.Context, root string) (bool, error) {
			r, _, err := report.Files{Dir: home}.LoadReport(evidence.CheckoutID(root))
			if err != nil {
				return false, err
			}
			// GitHub may have squashed the branch. Its merged delivery
			// proves the exact head landed even without local ancestry.
			var head, into string
			if d := r.Delivery; d != nil && d.State == evidence.DeliveryMerged && d.Version == r.Version {
				head, into = d.Head, d.Into
			}
			return (git.CLI{}).WorkMerged(ctx, root, head, into)
		},
		Log: log,
	}
}

// sweepLoop sweeps once now and then on every tick until ctx ends. A
// failure that repeats, such as Docker not running, is logged once.
func sweepLoop(ctx context.Context, pass func(context.Context) (runner.Swept, error), every <-chan time.Time, log io.Writer) {
	last := ""
	for {
		swept, err := pass(ctx)
		switch {
		case err != nil && err.Error() != last:
			last = err.Error()
			fmt.Fprintf(log, "redpact: sweep: %v\n", err)
		case err == nil:
			last = ""
			if s := sweptText(swept); s != "" {
				fmt.Fprintf(log, "redpact: sweep: removed %s\n", s)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-every:
		}
	}
}

func sweptText(s runner.Swept) string {
	var parts []string
	for _, group := range []struct {
		what   string
		counts map[string]int
	}{{"containers", s.Containers}, {"volumes", s.Volumes}} {
		kinds := make([]string, 0, len(group.counts))
		for k := range group.counts {
			kinds = append(kinds, k)
		}
		slices.Sort(kinds)
		for _, k := range kinds {
			if group.counts[k] > 0 {
				parts = append(parts, fmt.Sprintf("%d %s %s", group.counts[k], k, group.what))
			}
		}
	}
	return strings.Join(parts, ", ")
}

// recordedRuns says which runs are queued or running: the scheduler's, and
// any run whose record says so, such as a merge's or one run outside the
// runtime.
type recordedRuns struct {
	// scheduler is nil outside the runtime.
	scheduler interface{ Live(id string) bool }
	// runs lists the runs to look through for unfinished ones.
	runs func() ([]evidence.Run, error)
	// load reads one run's record from the data folder.
	load func(id string) (evidence.Run, error)
}

func (r recordedRuns) Live(id string) bool {
	if r.scheduler != nil && r.scheduler.Live(id) {
		return true
	}
	run, err := r.load(id)
	return err == nil && run.Unfinished()
}

func (r recordedRuns) Active() ([]runner.Run, error) {
	runs, err := r.runs()
	if err != nil {
		return nil, err
	}
	var active []runner.Run
	for _, run := range runs {
		if run.Unfinished() {
			active = append(active, runner.Run{ID: run.ID, Checkout: run.CheckoutID, Worktree: run.Worktree})
		}
	}
	return active, nil
}
