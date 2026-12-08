package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/store"
)

// workspaceRunner opens the containers that tests of a worktree with a
// workspace run in.
func workspaceRunner(home string) containerRunner {
	return containerRunner{home: home, o: &runner.Opener{
		Engine:  workspaceEngine{},
		Git:     git.CLI{},
		Scratch: scratch{},
		Repo: func(ctx context.Context, root string) (string, error) {
			repo, _, err := git.CLI{}.Checkout(ctx, root)
			return repo, err
		},
		Home: evidence.RepoID(home),
		// The sweep keeps a volume a run used in the last 7 days.
		// Best effort: a use not recorded only lets the volume go sooner.
		OnUse: func(checkout string) { _ = workspaceUses(home).Touch(checkout) },
	}}
}

// containerRunner adapts runner.Opener to runner.Containers.
type containerRunner struct {
	home string
	o    *runner.Opener
}

func (c containerRunner) Open(ctx context.Context, root string, ws config.Workspace, o runner.OpenOptions, out io.Writer) (runner.Session, error) {
	unlock, err := (store.FS{}).Lock(sessionLockPath(c.home, evidence.CheckoutID(root)))
	if err != nil {
		return nil, err
	}
	s, err := c.o.Open(ctx, root, ws, o.Fresh, o.Run, out)
	if err != nil {
		unlock()
		return nil, err
	}
	return &lockedSession{Session: s, unlock: unlock}, nil
}

type lockedSession struct {
	runner.Session
	unlock func()
	once   sync.Once
}

func (s *lockedSession) Close() {
	s.once.Do(func() {
		defer s.unlock()
		s.Session.Close()
	})
}

// workspaceEngine adapts docker.Engine to runner.Engine.
type workspaceEngine struct{ docker.Engine }

func (e workspaceEngine) StartIdle(ctx context.Context, s runner.Spec) (string, error) {
	return e.Engine.StartIdle(ctx, docker.IdleSpec{Name: s.Name, Image: s.Image, Network: s.Network, Volumes: s.Volumes, Labels: s.Labels, Docker: s.Docker})
}

func (e workspaceEngine) Find(ctx context.Context, name string, owner map[string]string) (runner.Found, bool, error) {
	f, ok, err := e.Engine.Find(ctx, name)
	if err == nil && ok {
		for key, value := range owner {
			if f.Labels[key] != value {
				return runner.Found{}, false, fmt.Errorf("workspace container name %s belongs to another owner", name)
			}
		}
	}
	return runner.Found{ID: f.ID, Running: f.Running, Spec: f.Spec}, ok, err
}

func (workspaceEngine) KeptServices(ctx context.Context, owner map[string]string) ([]string, error) {
	cs, err := (docker.Docker{}).Containers(ctx, owner)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(cs))
	for _, c := range cs {
		ids = append(ids, c.ID)
	}
	return ids, nil
}

func (e workspaceEngine) Volume(id string) runner.WorkspaceVolume {
	return e.Engine.Volume(id, config.WorkspaceDir)
}

type scratch struct{}

func (scratch) MkdirTemp() (string, error)  { return os.MkdirTemp("", "redpact-results-") }
func (scratch) Mkdir(path string) error     { return os.MkdirAll(path, 0o755) }
func (scratch) RemoveAll(path string) error { return os.RemoveAll(path) }
