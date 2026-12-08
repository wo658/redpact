package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/app/services"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/resource"
	"github.com/wo658/redpact/internal/infra/compose"
	"github.com/wo658/redpact/internal/infra/container"
	"github.com/wo658/redpact/internal/infra/disk"
	"github.com/wo658/redpact/internal/infra/docker"
	"github.com/wo658/redpact/internal/infra/git"
	"github.com/wo658/redpact/internal/infra/port"
	"github.com/wo658/redpact/internal/infra/proc"
	"github.com/wo658/redpact/internal/infra/store"
)

var (
	startersMu sync.Mutex
	starters   = map[string]*services.Service{}
)

// serviceStarter starts the services tests name with uses. There is one per
// data folder in this process, so runs share its build locks.
func serviceStarter(home string) serviceRunner {
	startersMu.Lock()
	defer startersMu.Unlock()
	s, ok := starters[home]
	if !ok {
		// A local engine publishes ports on 127.0.0.1 only; a remote one on
		// every address, reached at its host.
		host, publish := docker.Host{Addr: os.Getenv("DOCKER_HOST")}.PortHost(), ""
		if host == "localhost" {
			host, publish = "127.0.0.1", "127.0.0.1"
		}
		s = &services.Service{
			Lists:   store.New(home),
			Git:     git.CLI{},
			Files:   files{},
			Compose: compose.Reader{},
			Containers: containers{container.Docker{
				PublishIP:   publish,
				SnapshotDir: filepath.Join(home, "state", "snapshots"),
				LockBuilder: func(id string) (func(), error) { return (disk.FS{}).Lock(sessionLockPath(home, id)) },
			}},
			Shell:    shell{},
			Network:  port.Checker{},
			Locks:    disk.FS{},
			AppsDir:  filepath.Join(home, "state", "apps"),
			Labels:   map[string]string{resource.LabelHome: evidence.RepoID(home)},
			PortHost: host,
			BaseDir:  filepath.Join(home, "state", "base"),
		}
		starters[home] = s
	}
	return serviceRunner{s: s}
}

// serviceRunner adapts services.Service to runner.Services.
type serviceRunner struct{ s *services.Service }

func (r serviceRunner) Start(ctx context.Context, req runner.ServiceRequest) (map[string]string, func(), error) {
	got, stop, err := r.s.Start(ctx, services.Request{Root: req.Root, Uses: req.Uses, Env: req.Env, Locals: req.Locals, Out: req.Out, Network: req.Network, Run: req.Run, Keep: req.Keep})
	return got.Env, stop, err
}

type files struct{}

func (files) ReadFile(path string) ([]byte, error) { return disk.FS{}.ReadFile(path) }

func (files) ReadScript(root, path string) ([]byte, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	return dir.ReadFile(path)
}

func (files) WriteFile(path string, data []byte) error {
	return store.WriteFileAtomic(path, data, 0o644)
}

type containers struct{ container.Docker }

func (c containers) Start(ctx context.Context, s services.ContainerSpec) (services.Container, error) {
	mounts := make([]container.Mount, 0, len(s.Mounts))
	for _, m := range s.Mounts {
		mounts = append(mounts, container.Mount{Source: m.Source, Target: m.Target, ReadOnly: m.ReadOnly})
	}
	var snapshot *container.Snapshot
	if seed := s.Snapshot; seed != nil {
		snapshot = &container.Snapshot{Run: seed.Run, Volume: seed.Volume, Script: seed.Script, Ready: seed.Ready, Cache: seed.Cache, Private: seed.Private}
	}
	got, err := c.Docker.Start(ctx, container.Spec{Snapshot: snapshot, Image: s.Image, Command: s.Command, Env: s.Env, Ports: s.Ports, Mounts: mounts, Labels: s.Labels, Network: s.Network})
	if err != nil {
		return services.Container{}, err
	}
	return services.Container{ID: got.ID, Name: got.Name, Ports: got.Ports, Reused: got.Reused}, nil
}

type shell struct{ proc.Shell }

func (s shell) Start(dir, line string, env []string, out io.Writer) (services.Process, error) {
	return s.Shell.Start(dir, line, env, out)
}
