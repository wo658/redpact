package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/app/workspace"
	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/ident"
	"github.com/wo658/redpact/internal/infra/container"
	"github.com/wo658/redpact/internal/infra/disk"
	"github.com/wo658/redpact/internal/infra/git"
)

// workspaceRunner opens the containers that tests of a worktree with a
// workspace run in (decision 0028).
func workspaceRunner(home string) containerRunner {
	return containerRunner{home: home, o: &workspace.Opener{
		Engine:  workspaceEngine{},
		Git:     git.CLI{},
		Scratch: scratch{},
		Repo: func(ctx context.Context, root string) (string, error) {
			repo, _, err := git.CLI{}.Checkout(ctx, root)
			return repo, err
		},
		Home: ident.Repo(home),
		// The sweep keeps a volume a run used in the last 7 days (0028).
		// Best effort: a use not recorded only lets the volume go sooner.
		OnUse: func(checkout string) { _ = workspaceUses(home).Touch(checkout) },
	}}
}

// containerRunner adapts workspace.Opener to runner.Containers.
type containerRunner struct {
	home string
	o    *workspace.Opener
}

func (c containerRunner) Open(ctx context.Context, root string, ws config.Workspace, o runner.OpenOptions, out io.Writer) (runner.Session, error) {
	unlock, err := (disk.FS{}).Lock(sessionLockPath(c.home, ident.Checkout(root)))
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

// workspaceEngine adapts container.Engine to workspace.Engine.
type workspaceEngine struct{ container.Engine }

func (e workspaceEngine) StartIdle(ctx context.Context, s workspace.Spec) (string, error) {
	return e.Engine.StartIdle(ctx, container.IdleSpec{Name: s.Name, Image: s.Image, Network: s.Network, Volumes: s.Volumes, Labels: s.Labels, Docker: s.Docker})
}

func (e workspaceEngine) Find(ctx context.Context, name string, owner map[string]string) (workspace.Found, bool, error) {
	f, ok, err := e.Engine.Find(ctx, name)
	if err == nil && ok {
		for key, value := range owner {
			if f.Labels[key] != value {
				return workspace.Found{}, false, fmt.Errorf("workspace container name %s belongs to another owner", name)
			}
		}
	}
	return workspace.Found{ID: f.ID, Running: f.Running, Spec: f.Spec}, ok, err
}

func (workspaceEngine) KeptServices(ctx context.Context, owner map[string]string) ([]string, error) {
	cs, err := (container.Docker{}).Containers(ctx, owner)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(cs))
	for _, c := range cs {
		ids = append(ids, c.ID)
	}
	return ids, nil
}

func (e workspaceEngine) Volume(id string) workspace.Volume {
	return e.Engine.Volume(id, config.WorkspaceDir)
}

type scratch struct{}

func (scratch) MkdirTemp() (string, error)  { return os.MkdirTemp("", "redpact-results-") }
func (scratch) Mkdir(path string) error     { return os.MkdirAll(path, 0o755) }
func (scratch) RemoveAll(path string) error { return os.RemoveAll(path) }
