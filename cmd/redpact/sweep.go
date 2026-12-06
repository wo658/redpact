package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/app/sweep"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/ident"
	"github.com/wo658/redpact/internal/infra/clock"
	"github.com/wo658/redpact/internal/infra/container"
	"github.com/wo658/redpact/internal/infra/disk"
	"github.com/wo658/redpact/internal/infra/git"
	"github.com/wo658/redpact/internal/infra/store"
)

// sweepEvery is how often the runtime sweeps (decision 0028).
const sweepEvery = 10 * time.Minute

// workspaceUses records when each checkout's workspace volume was last
// used. The runner touches it at the start of a container run and the
// sweep reads it, so both must use this one.
func workspaceUses(home string) disk.Uses {
	return disk.Uses{Dir: filepath.Join(home, "state", "workspaces")}
}

func sessionLockPath(home, checkout string) string {
	return filepath.Join(home, "state", "session-locks", checkout+".lock")
}

// sweeper cleans up the data folder's resources on the engine; runs says
// which runs the runtime is running, and may be nil for a release.
func sweeper(home string, runs sweep.Runs, log io.Writer) *sweep.Service {
	return &sweep.Service{
		Home:     ident.Repo(home),
		Engine:   engine{container.Docker{}},
		Runs:     runs,
		Uses:     workspaceUses(home),
		Paths:    disk.FS{},
		Worktree: git.CLI{},
		Now:      clock.System{}.Now,
		TryLock: func(checkout string) (func(), bool, error) {
			if !ident.ValidCheckout(checkout) {
				return nil, false, errors.New("invalid checkout ID")
			}
			return (disk.FS{}).TryLock(sessionLockPath(home, checkout))
		},
		Merged: func(ctx context.Context, root string) (bool, error) {
			r, _, err := store.New(home).LoadReport(ident.Checkout(root))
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
func sweepLoop(ctx context.Context, pass func(context.Context) (sweep.Swept, error), every <-chan time.Time, log io.Writer) {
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

func sweptText(s sweep.Swept) string {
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

func (r recordedRuns) Active() ([]sweep.Run, error) {
	runs, err := r.runs()
	if err != nil {
		return nil, err
	}
	var active []sweep.Run
	for _, run := range runs {
		if run.Unfinished() {
			active = append(active, sweep.Run{ID: run.ID, Checkout: run.CheckoutID, Worktree: run.Worktree})
		}
	}
	return active, nil
}

// engine adapts container.Docker to sweep.Engine.
type engine struct{ container.Docker }

func (e engine) Containers(ctx context.Context, labels map[string]string) ([]sweep.Container, error) {
	found, err := e.Docker.Containers(ctx, labels)
	if err != nil {
		return nil, err
	}
	out := make([]sweep.Container, 0, len(found))
	for _, c := range found {
		out = append(out, sweep.Container{ID: c.ID, Labels: c.Labels, State: c.State, CreatedAt: c.CreatedAt})
	}
	return out, nil
}

func (e engine) Volumes(ctx context.Context, labels map[string]string) ([]sweep.Volume, error) {
	found, err := e.Docker.Volumes(ctx, labels)
	if err != nil {
		return nil, err
	}
	out := make([]sweep.Volume, 0, len(found))
	for _, v := range found {
		out = append(out, sweep.Volume{Name: v.Name, Labels: v.Labels, CreatedAt: v.CreatedAt})
	}
	return out, nil
}

func (e engine) RemoveContainer(ctx context.Context, id string) error {
	return e.Remove(ctx, id)
}
