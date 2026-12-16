package runner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sync"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
)

// WorkspaceEngine talks to the container engine.
type WorkspaceEngine interface {
	// EnsureNetwork and EnsureVolume create what does not exist yet.
	EnsureNetwork(ctx context.Context, name string, labels map[string]string) error
	EnsureVolume(ctx context.Context, name string, labels map[string]string) error
	// RemoveVolume removes a volume; one that does not exist is no error.
	RemoveVolume(ctx context.Context, name string) error
	// StartIdle starts a container that waits for commands. On error the
	// returned ID, if any, still names a container to remove.
	StartIdle(ctx context.Context, spec docker.IdleSpec) (string, error)
	ExecShell(ctx context.Context, id, dir string, env []string, line string, out io.Writer) (int, error)
	// CopyOut copies the files under dir that match glob into the host
	// folder into, keeping their paths relative to dir and their times.
	CopyOut(ctx context.Context, id, dir, glob, into string) error
	// Find looks a container up by name.
	Find(ctx context.Context, name string) (docker.Found, bool, error)
	// ContainerIDs lists the containers carrying every given label.
	ContainerIDs(ctx context.Context, labels map[string]string) ([]string, error)
	// StartContainer starts a stopped container.
	StartContainer(ctx context.Context, id string) error
	Restart(ctx context.Context, id string) error
	Remove(ctx context.Context, id string) error
}

// specHash is what a session container is made from, so a change to any
// of it makes the container anew.
func specHash(spec docker.IdleSpec) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00%t\x00", spec.Image, spec.Network, spec.Docker)
	fmt.Fprintf(h, "%s\x00", spec.Labels[docker.LabelIdle])
	for _, k := range slices.Sorted(maps.Keys(spec.Volumes)) {
		fmt.Fprintf(h, "%s=%s\x00", k, spec.Volumes[k])
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// Scratch makes and removes host folders.
type Scratch interface {
	MkdirTemp() (string, error)
	Mkdir(path string) error
	RemoveAll(path string) error
}

// HostScratch makes and removes folders on this machine.
type HostScratch struct{}

func (HostScratch) MkdirTemp() (string, error)  { return os.MkdirTemp("", "redpact-results-") }
func (HostScratch) Mkdir(path string) error     { return os.MkdirAll(path, 0o755) }
func (HostScratch) RemoveAll(path string) error { return os.RemoveAll(path) }

// WorkspaceRepo finds the main worktree of the repository root belongs
// to; git.CLI is one.
type WorkspaceRepo interface {
	Repo(ctx context.Context, root string) (string, error)
}

// WorkspaceUses records when a checkout's workspace volume was last used;
// store.Uses is one.
type WorkspaceUses interface {
	Touch(checkout string) error
}

// Opener opens workspace containers.
type Opener struct {
	Engine  WorkspaceEngine
	Git     WorkspaceGit
	Scratch Scratch
	Repo    WorkspaceRepo
	// Home is the data folder's ID, on every name and label.
	Home string
	// Uses, when set, records each checkout a run is about to use.
	Uses WorkspaceUses
	// Lock, when set, holds a checkout's session for one run at a time,
	// across processes, and returns its release.
	Lock func(checkout string) (func(), error)
	// Volume is the workspace volume as the container id mounts it; nil
	// reaches it through docker.
	Volume func(id string) WorkspaceVolume
}

// WorkspaceSession is an open workspace container.
type WorkspaceSession struct {
	o       *Opener
	id      string
	network string
	scratch string
	n       int
	// keep leaves the container for the next run.
	keep     bool
	checkout string
	unlock   func()
	closed   sync.Once
}

// Open holds the checkout's session lock, then opens its container; Close
// releases the lock.
func (o *Opener) Open(ctx context.Context, root string, ws config.Workspace, opt OpenOptions, out io.Writer) (Session, error) {
	unlock := func() {}
	if o.Lock != nil {
		var err error
		if unlock, err = o.Lock(evidence.CheckoutID(root)); err != nil {
			return nil, err
		}
	}
	s, err := o.open(ctx, root, ws, opt.Fresh, opt.Run, out)
	if err != nil {
		unlock()
		return nil, err
	}
	s.unlock = unlock
	return s, nil
}

// open prepares the container for one run of the worktree at root: the
// network, the workspace and cache volumes, an idle container and the
// sync. fresh starts from a new workspace volume. run labels the
// container, so a sweep can tell whose it is.
func (o *Opener) open(ctx context.Context, root string, ws config.Workspace, fresh bool, run string, out io.Writer) (*WorkspaceSession, error) {
	s, err := o.prepare(ctx, root, ws, fresh, fresh, run, out)
	if !fresh && errors.Is(err, errInterruptedSync) {
		// Keep session services and cache volumes. Only the workspace is incomplete.
		return o.prepare(ctx, root, ws, true, false, run, out)
	}
	return s, err
}

func (o *Opener) prepare(ctx context.Context, root string, ws config.Workspace, replaceWorkspace, resetServices bool, run string, out io.Writer) (*WorkspaceSession, error) {
	checkout := evidence.CheckoutID(root)
	// Use is recorded before anything is touched, so a sweep that reads
	// it never takes a volume a run is about to use.
	o.touch(checkout)
	labels := func(kind string) map[string]string {
		return map[string]string{docker.LabelHome: o.Home, docker.LabelKind: kind,
			docker.LabelCheckout: checkout, docker.LabelWorktree: root}
	}
	network := docker.Network(o.Home)
	if err := o.Engine.EnsureNetwork(ctx, network, map[string]string{docker.LabelHome: o.Home, docker.LabelKind: docker.KindNetwork}); err != nil {
		return nil, err
	}
	vol := docker.WorkspaceVolume(o.Home, checkout)
	spec := docker.IdleSpec{Image: ws.Image, Network: network, Docker: ws.Docker,
		Volumes: map[string]string{vol: config.WorkspaceDir}, Labels: labels(docker.KindWorkspace)}
	caches := map[string]map[string]string{}
	if len(ws.Cache) > 0 {
		main, err := o.Repo.Repo(ctx, root)
		if err != nil {
			return nil, err
		}
		repo := evidence.RepoID(main)
		for _, p := range ws.Cache {
			name := docker.CacheVolume(o.Home, repo, p)
			caches[name] = map[string]string{docker.LabelHome: o.Home, docker.LabelKind: docker.KindCache, docker.LabelRepo: repo}
			spec.Volumes[name] = p
		}
	}
	keep := ws.Keep != config.KeepRun
	var found docker.Found
	have := false
	owner := labels(docker.KindWorkspace)
	owner[docker.LabelKeep] = string(config.KeepSession)
	name := docker.WorkspaceContainer(o.Home, checkout)
	var err error
	found, have, err = o.Engine.Find(ctx, name)
	if err != nil {
		return nil, err
	}
	for key, value := range owner {
		if have && found.Labels[key] != value {
			return nil, fmt.Errorf("workspace container name %s belongs to another owner", name)
		}
	}
	if keep {
		spec.Name = name
		spec.Labels[docker.LabelKeep] = string(config.KeepSession)
		spec.Labels[docker.LabelIdle] = ws.Idle.String()
		spec.Labels[docker.LabelSpec] = specHash(spec)
	} else if run != "" {
		spec.Labels[docker.LabelRun] = run
	}
	if have && (!keep || replaceWorkspace || found.Spec != spec.Labels[docker.LabelSpec]) {
		if err := o.Engine.Remove(ctx, found.ID); err != nil {
			return nil, fmt.Errorf("remove the old workspace container: %w", err)
		}
		have = false
	}
	if resetServices || !keep {
		owner[docker.LabelKind] = docker.KindService
		ids, err := o.Engine.ContainerIDs(ctx, owner)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if err := o.Engine.Remove(ctx, id); err != nil {
				return nil, fmt.Errorf("remove the old service container: %w", err)
			}
		}
	}
	if replaceWorkspace {
		if err := o.Engine.RemoveVolume(ctx, vol); err != nil {
			return nil, fmt.Errorf("start from a new workspace volume: %w", err)
		}
	}
	volumeLabels := labels(docker.KindWorkspace)
	if keep {
		volumeLabels[docker.LabelKeep] = string(config.KeepSession)
	}
	if err := o.Engine.EnsureVolume(ctx, vol, volumeLabels); err != nil {
		return nil, err
	}
	for _, name := range slices.Sorted(maps.Keys(caches)) {
		if err := o.Engine.EnsureVolume(ctx, name, caches[name]); err != nil {
			return nil, err
		}
	}
	scratch, err := o.Scratch.MkdirTemp()
	if err != nil {
		return nil, err
	}
	s := &WorkspaceSession{o: o, network: network, scratch: scratch, keep: keep, checkout: checkout}
	switch {
	case have && found.Running:
		s.id = found.ID
	case have:
		fmt.Fprintf(out, "redpact: starting the stopped workspace container (%s)\n", ws.Image)
		if err := o.Engine.StartContainer(ctx, found.ID); err != nil {
			s.Close()
			return nil, fmt.Errorf("start the workspace container: %w", err)
		}
		s.id = found.ID
	default:
		fmt.Fprintf(out, "redpact: starting the workspace container (%s)\n", ws.Image)
		id, err := o.Engine.StartIdle(ctx, spec)
		if err != nil {
			// A container docker made but could not start is no session.
			if id != "" {
				_ = o.Engine.Remove(context.WithoutCancel(ctx), id)
			}
			s.Close()
			return nil, err
		}
		s.id = id
	}
	plan, err := Sync(ctx, o.Git, o.volume(s.id), root, checkout, ws.Include)
	if err != nil {
		s.Close()
		return nil, err
	}
	how := "changes"
	if plan.Full {
		how = "every file"
	}
	fmt.Fprintf(out, "redpact: workspace synced (%s): copied %d file(s), deleted %d\n", how, len(plan.Copy), len(plan.Delete))
	return s, nil
}

// Run runs a command line in dir, relative to the worktree root. A
// command stopped by ctx may still run inside the container, so the
// container restarts before the next one.
func (s *WorkspaceSession) Run(ctx context.Context, dir, line string, env []string, out io.Writer) (int, error) {
	code, err := s.o.Engine.ExecShell(ctx, s.id, path.Join(config.WorkspaceDir, dir), env, line, out)
	if ctx.Err() != nil {
		_ = s.o.Engine.Restart(context.WithoutCancel(ctx), s.id)
	}
	return code, err
}

// Collect copies result files out of the container.
func (s *WorkspaceSession) Collect(ctx context.Context, dir, glob, into string) error {
	return s.o.Engine.CopyOut(ctx, s.id, path.Join(config.WorkspaceDir, dir), glob, into)
}

// Scratch returns a new empty host folder, removed by Close.
func (s *WorkspaceSession) Scratch(name string) string {
	s.n++
	p := filepath.Join(s.scratch, fmt.Sprintf("%d-%s", s.n, filepath.Base(name)))
	_ = s.o.Scratch.Mkdir(p)
	return p
}

// Network is the network the container is on.
func (s *WorkspaceSession) Network() string { return s.network }

// Close removes the scratch folders, and the container unless the
// session keeps it. The volumes stay.
func (s *WorkspaceSession) Close() {
	s.closed.Do(func() {
		if s.unlock != nil {
			defer s.unlock()
		}
		if s.id != "" && !s.keep {
			_ = s.o.Engine.Remove(context.Background(), s.id)
		}
		if s.scratch != "" {
			_ = s.o.Scratch.RemoveAll(s.scratch)
		}
		// A kept session's idle time counts from here.
		if s.keep {
			s.o.touch(s.checkout)
		}
	})
}

// touch records a use of checkout. The sweep keeps a volume a run used in
// the last MaxIdle; best effort, since a use not recorded only lets the
// volume go sooner.
func (o *Opener) touch(checkout string) {
	if o.Uses != nil {
		_ = o.Uses.Touch(checkout)
	}
}

func (o *Opener) volume(id string) WorkspaceVolume {
	if o.Volume != nil {
		return o.Volume(id)
	}
	return docker.Docker{}.Volume(id, config.WorkspaceDir)
}
