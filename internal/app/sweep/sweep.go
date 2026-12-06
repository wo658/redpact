// Package sweep removes what container runs leave on the engine, and
// releases a worktree's workspace volume when its agent is done (decision
// 0028, Cleanup). It finds resources only by their labels, always within
// one data folder.
package sweep

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sync"
	"time"

	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/ident"
	"github.com/wo658/redpact/internal/domain/resource"
)

// MaxIdle is how long a workspace volume no run used is kept.
const MaxIdle = 7 * 24 * time.Hour

// missingSweeps is how many sweeps in a row a worktree must be missing
// before its volume goes, so a worktree being moved or recreated is not
// caught in between.
const missingSweeps = 2

// Container is a container on the engine.
type Container struct {
	ID     string
	Labels map[string]string
	// State is the engine's: created, running, paused, restarting,
	// removing, exited or dead.
	State     string
	CreatedAt time.Time
}

// Stopped reports whether the container has ended and will not start again
// on its own. A container just created is still starting.
func (c Container) Stopped() bool { return c.State == "exited" || c.State == "dead" }

// Volume is a volume on the engine.
type Volume struct {
	Name      string
	Labels    map[string]string
	CreatedAt time.Time
}

// Engine lists resources carrying every given label and removes them.
type Engine interface {
	Containers(ctx context.Context, labels map[string]string) ([]Container, error)
	Volumes(ctx context.Context, labels map[string]string) ([]Volume, error)
	// RemoveContainer stops and removes a container.
	RemoveContainer(ctx context.Context, id string) error
	StopContainer(ctx context.Context, id string) error
	RemoveVolume(ctx context.Context, name string) error
}

// Run is a run that is queued or running.
type Run struct {
	ID       string
	Checkout string
	Worktree string
}

// Runs says which runs are queued or running, in this runtime or in any
// other process that records runs in the data folder.
type Runs interface {
	// Live reports whether run is queued or running.
	Live(run string) bool
	// Active lists the runs queued or running now.
	Active() ([]Run, error)
}

// Uses reads when each checkout's workspace volume was last used.
type Uses interface {
	LastUsed(checkout string) (time.Time, bool, error)
	Forget(checkout string) error
}

// Paths says whether a folder exists. An error means it cannot tell.
type Paths interface {
	Exists(path string) (bool, error)
}

// Worktree finds the root of the worktree holding a folder.
type Worktree interface {
	Root(ctx context.Context, dir string) (string, error)
}

// Service sweeps one data folder's resources. Sweep needs Engine, Runs,
// Uses, Paths and Now; Release needs Engine, Runs, Uses and Worktree.
type Service struct {
	// Home is the data folder's ID, the value of resource.LabelHome.
	Home     string
	Engine   Engine
	Runs     Runs
	Uses     Uses
	Paths    Paths
	Worktree Worktree
	Now      func() time.Time
	// Log receives what could not be removed; nil discards it.
	Log io.Writer
	// TryLock excludes a runner opening or using this checkout until release.
	TryLock func(checkout string) (unlock func(), locked bool, err error)
	// Merged reports whether this worktree's current work reached its base.
	Merged func(context.Context, string) (bool, error)

	mu sync.Mutex
	// missing counts, per checkout, the sweeps in a row that found
	// its worktree gone.
	missing map[string]int
}

// Swept counts what one sweep removed, per resource.LabelKind.
type Swept struct {
	Containers map[string]int `json:"containers"`
	Volumes    map[string]int `json:"volumes"`
}

// busy holds the checkouts and worktrees whose workspace volume a run may
// be using.
type busy struct{ checkouts, worktrees map[string]bool }

func (b busy) holds(checkout, worktree string) bool {
	return (checkout != "" && b.checkouts[checkout]) || (worktree != "" && b.worktrees[worktree])
}

// activeRuns marks the checkouts and worktrees of queued and running runs:
// a run may use its volume before any container exists, while it pulls
// the image.
func (s *Service) activeRuns() (busy, error) {
	b := busy{checkouts: map[string]bool{}, worktrees: map[string]bool{}}
	if s.Runs == nil {
		return b, nil
	}
	runs, err := s.Runs.Active()
	if err != nil {
		return b, err
	}
	for _, r := range runs {
		b.checkouts[r.Checkout] = true
		b.worktrees[r.Worktree] = true
	}
	return b, nil
}

// Sweep removes containers whose run is not queued or running, and
// workspace volumes whose worktree has been missing for two sweeps in a
// row or that no run used for MaxIdle. A failed removal is logged and
// tried again next sweep; the error reports only what could not be listed.
func (s *Service) Sweep(ctx context.Context) (Swept, error) {
	return s.sweep(ctx, "")
}

// AfterMerge handles just the checkout whose report landed. A later sweep
// retries if a run is active or the engine is unavailable.
func (s *Service) AfterMerge(ctx context.Context, checkout string) {
	if _, used, err := s.Uses.LastUsed(checkout); err == nil && used {
		if _, err := s.sweep(ctx, checkout); err != nil {
			s.logf("cannot sweep merged checkout %s: %v", checkout, err)
		}
	}
}

func (s *Service) sweep(ctx context.Context, only string) (Swept, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	swept := Swept{Containers: map[string]int{}, Volumes: map[string]int{}}

	held, err := s.activeRuns()
	if err != nil {
		// Without the runs we cannot tell which volumes are about to be
		// used, nor which containers are a live run's.
		return swept, fmt.Errorf("list runs: %w", err)
	}
	labels := map[string]string{resource.LabelHome: s.Home}
	if only != "" {
		labels[resource.LabelCheckout] = only
	}
	containers, err := s.Engine.Containers(ctx, labels)
	if err != nil {
		// Without containers we cannot tell which volumes are in use.
		return swept, fmt.Errorf("list containers: %w", err)
	}
	sessions := map[string][]Container{}
	for _, c := range containers {
		if c.Labels[resource.LabelKind] == resource.KindSnapshotBuilder {
			s.sweepBuilder(ctx, c, &swept)
			continue
		}
		if c.Labels[resource.LabelKeep] == string(config.KeepSession) && c.Labels[resource.LabelCheckout] != "" {
			checkout := c.Labels[resource.LabelCheckout]
			sessions[checkout] = append(sessions[checkout], c)
			continue
		}
		run := c.Labels[resource.LabelRun]
		if run != "" && !s.Runs.Live(run) {
			if err := s.Engine.RemoveContainer(ctx, c.ID); err != nil {
				s.logf("cannot remove container %s of run %s: %v", c.ID, run, err)
			} else {
				swept.Containers[c.Labels[resource.LabelKind]]++
				continue
			}
		}
		if !c.Stopped() && c.Labels[resource.LabelCheckout] != "" {
			held.checkouts[c.Labels[resource.LabelCheckout]] = true
		}
	}

	labels[resource.LabelKind] = resource.KindWorkspace
	volumes, err := s.Engine.Volumes(ctx, labels)
	if err != nil {
		return swept, fmt.Errorf("list volumes: %w", err)
	}
	var missing map[string]int
	if only == "" {
		missing = map[string]int{}
	}
	now := s.Now()
	for _, v := range volumes {
		checkout := v.Labels[resource.LabelCheckout]
		s.sweepWorkspace(ctx, v, sessions[checkout], held, missing, now, &swept)
		delete(sessions, checkout)
	}
	// A partially removed session can still have a service and its data.
	for _, session := range sessions {
		c := session[0]
		s.sweepWorkspace(ctx, Volume{Labels: c.Labels, CreatedAt: c.CreatedAt}, session, held, missing, now, &swept)
	}
	// Volumes no longer listed drop out, and a worktree that came back
	// starts its count over.
	if only == "" {
		s.missing = missing
	}
	return swept, nil
}

// A builder is never reused. Its lock also covers setup checks without a run ID.
func (s *Service) sweepBuilder(ctx context.Context, c Container, swept *Swept) {
	unlock, locked, err := s.lock(resource.SnapshotBuilderLock(c.Labels))
	if err != nil {
		s.logf("cannot check snapshot builder %s: %v", c.ID, err)
		return
	}
	if !locked {
		return
	}
	defer unlock()
	if err := s.Engine.RemoveContainer(ctx, c.ID); err != nil {
		s.logf("cannot remove snapshot builder %s: %v", c.ID, err)
		return
	}
	swept.Containers[resource.KindSnapshotBuilder]++
}

// sweepWorkspace acts on one checkout under the same lock as its runner.
func (s *Service) sweepWorkspace(ctx context.Context, v Volume, session []Container, held busy, missing map[string]int, now time.Time, swept *Swept) {
	checkout, root := v.Labels[resource.LabelCheckout], v.Labels[resource.LabelWorktree]
	gone := missing != nil && s.worktreeGone(v, missing)
	if held.holds(checkout, root) {
		return
	}
	unlock, locked, err := s.lock(checkout)
	if err != nil {
		s.logf("cannot lock checkout %s: %v", checkout, err)
		return
	}
	if !locked {
		return
	}
	defer unlock()
	age, known := s.age(v, checkout, now)
	end := gone || (known && age > MaxIdle)
	isSession := len(session) > 0 || v.Labels[resource.LabelKeep] == string(config.KeepSession)
	if !end && isSession && s.Merged != nil && root != "" && !s.deleted(root) {
		end, err = s.Merged(ctx, root)
		if err != nil {
			s.logf("cannot check whether %s was merged: %v", root, err)
		}
	}
	if !end {
		if known && age >= idleTimeout(session) {
			for _, c := range session {
				if c.State == "running" {
					if err := s.Engine.StopContainer(ctx, c.ID); err != nil {
						s.logf("cannot stop session container %s: %v", c.ID, err)
					}
				}
			}
		}
		return
	}

	removed := true
	for _, c := range session {
		if err := s.Engine.RemoveContainer(ctx, c.ID); err != nil {
			s.logf("cannot remove session container %s: %v", c.ID, err)
			removed = false
			continue
		}
		swept.Containers[c.Labels[resource.LabelKind]]++
	}
	if !removed {
		return
	}
	if v.Name != "" {
		if err := s.Engine.RemoveVolume(ctx, v.Name); err != nil {
			s.logf("cannot remove volume %s: %v", v.Name, err)
			return
		}
		swept.Volumes[resource.KindWorkspace]++
	}
	delete(missing, checkout)
	if checkout != "" {
		if err := s.Uses.Forget(checkout); err != nil {
			s.logf("cannot forget the last use of %s: %v", checkout, err)
		}
	}
}

func idleTimeout(session []Container) time.Duration {
	for _, c := range session {
		if c.Labels[resource.LabelKind] == resource.KindWorkspace {
			if d, err := time.ParseDuration(c.Labels[resource.LabelIdle]); err == nil && d > 0 {
				return d
			}
		}
	}
	return config.DefaultIdle
}

func (s *Service) lock(checkout string) (func(), bool, error) {
	if s.TryLock == nil {
		return func() {}, true, nil
	}
	return s.TryLock(checkout)
}

// worktreeGone counts one more sweep that found the volume's worktree
// deleted, into next, and reports whether that makes two in a row.
func (s *Service) worktreeGone(v Volume, next map[string]int) bool {
	path := v.Labels[resource.LabelWorktree]
	if path == "" || !s.deleted(path) {
		return false
	}
	checkout := v.Labels[resource.LabelCheckout]
	next[checkout] = s.missing[checkout] + 1
	return next[checkout] >= missingSweeps
}

// deleted reports whether path is known to be gone: missing while its
// parent is there. A folder on an unmounted disk has no parent either, and
// a folder that cannot be read may still be there.
func (s *Service) deleted(path string) bool {
	there, err := s.Paths.Exists(path)
	if err != nil || there {
		if err != nil {
			s.logf("cannot check worktree %s: %v", path, err)
		}
		return false
	}
	parent, err := s.Paths.Exists(filepath.Dir(path))
	return err == nil && parent
}

// age reports how long the checkout has been idle, by its recorded
// last use, or by its age when none was recorded.
func (s *Service) age(v Volume, checkout string, now time.Time) (time.Duration, bool) {
	last := v.CreatedAt
	if checkout != "" {
		at, ok, err := s.Uses.LastUsed(checkout)
		if err != nil {
			s.logf("cannot read the last use of %s: %v", checkout, err)
			return 0, false
		}
		if ok {
			last = at
		}
	}
	return now.Sub(last), !last.IsZero()
}

func (s *Service) logf(format string, args ...any) {
	if s.Log != nil {
		fmt.Fprintf(s.Log, "redpact: sweep: "+format+"\n", args...)
	}
}

// Code names why a release could not be done, or not all of it.
type Code string

// Codes of release-output.schema.json.
const (
	NoWorktree Code = "no_worktree"
	Busy       Code = "busy"
	// Partial means some removals failed; Released says which.
	Partial Code = "partial"
	// EngineFailed means the engine could not be reached.
	EngineFailed Code = "docker_unavailable"
)

// Error is a release that could not be done, or not all of it.
type Error struct {
	Code Code
	Err  error
}

func (e *Error) Error() string { return e.Err.Error() }

func (e *Error) Unwrap() error { return e.Err }

// Released is what a release removed and what it could not.
type Released struct {
	Worktree string
	Checkout string
	// Containers are the kept or stopped containers removed with the volume.
	Containers []string
	// Volumes are the workspace volumes removed; empty when there were none.
	Volumes []string
	// Failed are the containers and volumes that could not be removed.
	Failed []Failure
}

// Failure is a resource that could not be removed.
type Failure struct {
	Name string
	Err  error
}

// Release removes the workspace volume of the worktree holding dir, now:
// the agent working there is done. It refuses while a run of the worktree
// is queued or running, or a run-scoped container of it has not stopped, since the
// volume may be in use. A removal that fails does not stop the others;
// the error is then Partial and Released.Failed names them.
func (s *Service) Release(ctx context.Context, dir string) (Released, error) {
	root, err := s.Worktree.Root(ctx, dir)
	if err != nil {
		return Released{}, &Error{Code: NoWorktree, Err: err}
	}
	out := Released{Worktree: root, Checkout: ident.Checkout(root), Containers: []string{}, Volumes: []string{}}
	held, err := s.activeRuns()
	if err != nil {
		return out, err
	}
	if held.holds(out.Checkout, root) {
		return out, &Error{Code: Busy, Err: errors.New("a test run of this worktree is queued or running")}
	}
	unlock, locked, err := s.lock(out.Checkout)
	if err != nil {
		return out, err
	}
	if !locked {
		return out, &Error{Code: Busy, Err: errors.New("the workspace is in use")}
	}
	defer unlock()
	labels := map[string]string{resource.LabelHome: s.Home, resource.LabelCheckout: out.Checkout}
	containers, err := s.Engine.Containers(ctx, labels)
	if err != nil {
		return out, &Error{Code: EngineFailed, Err: err}
	}
	for _, c := range containers {
		if !c.Stopped() && c.Labels[resource.LabelKeep] != string(config.KeepSession) {
			return out, &Error{Code: Busy, Err: fmt.Errorf("container %s of this worktree is %s", c.ID, c.State)}
		}
	}
	// Remove containers first to detach their workspace and data volumes.
	for _, c := range containers {
		if err := s.Engine.RemoveContainer(ctx, c.ID); err != nil {
			out.Failed = append(out.Failed, Failure{Name: c.ID, Err: err})
			continue
		}
		out.Containers = append(out.Containers, c.ID)
	}
	labels[resource.LabelKind] = resource.KindWorkspace
	volumes, err := s.Engine.Volumes(ctx, labels)
	if err != nil {
		return out, &Error{Code: EngineFailed, Err: err}
	}
	for _, v := range volumes {
		if err := s.Engine.RemoveVolume(ctx, v.Name); err != nil {
			out.Failed = append(out.Failed, Failure{Name: v.Name, Err: err})
			continue
		}
		out.Volumes = append(out.Volumes, v.Name)
	}
	if len(out.Failed) > 0 {
		return out, &Error{Code: Partial, Err: fmt.Errorf("could not remove %d of this worktree's containers and volumes", len(out.Failed))}
	}
	if err := s.Uses.Forget(out.Checkout); err != nil {
		return out, err
	}
	return out, nil
}
