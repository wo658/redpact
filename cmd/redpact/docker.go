package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/wo658/redpact/internal/app/doctor"
	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/prereq"
	"github.com/wo658/redpact/internal/infra/docker"
	"github.com/wo658/redpact/internal/infra/proc"
	"github.com/wo658/redpact/internal/infra/store"
	"github.com/wo658/redpact/internal/transport/api"
)

// dockerLookup is what GET /api/docker calls. A config.json that cannot be
// read does not stop the runtime: tests run without Docker, so the problem is
// reported where Docker is asked for.
func dockerLookup(home string) func(context.Context) (api.DockerHost, error) {
	finder, cfgErr := dockerFinder(home)
	return func(ctx context.Context) (api.DockerHost, error) {
		if cfgErr != nil {
			return api.DockerHost{}, cfgErr
		}
		h, err := finder.Host(ctx)
		if err != nil {
			return api.DockerHost{}, err
		}
		return api.DockerHost{Source: h.Source, Addr: h.Addr, PortHost: h.PortHost()}, nil
	}
}

// dockerFinder looks for Docker the way the Docker CLI does, unless
// config.json in the data folder names a docker.host.
func dockerFinder(home string) (*docker.Finder, error) {
	f := &docker.Finder{Env: docker.FromOS(), Ping: docker.Ping}
	local, err := loadLocal(home)
	if err != nil {
		return f, err
	}
	f.Override = local.DockerHost
	return f, nil
}

// loadLocal reads config.json in the data folder; without one every
// setting has its default.
func loadLocal(home string) (config.Local, error) {
	path := filepath.Join(home, "config.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return config.Local{}, nil
	}
	if err != nil {
		return config.Local{}, err
	}
	local, err := config.ParseLocal(data)
	if err != nil {
		return config.Local{}, fmt.Errorf("%s: %w", path, err)
	}
	return local, nil
}

// dockerAddr gives `redpact doctor` the engine the runtime would use.
type dockerAddr struct {
	finder *docker.Finder
	err    error
}

func (d dockerAddr) Addr(ctx context.Context) (string, error) {
	if d.err != nil {
		return "", d.err
	}
	h, err := d.finder.Host(ctx)
	if err != nil {
		return "", err
	}
	return h.Addr, nil
}

// environmentTTL is how long GET /api/environment answers the same state:
// a page polls it, and a Docker engine that is down takes seconds to give
// up on.
const environmentTTL = 10 * time.Second

// environmentWatch is what GET /api/environment answers: the doctor's
// machine-wide checks, the runtime and the repositories not set up.
func environmentWatch(home string, checkouts doctor.Checkouts, started time.Time) *doctor.Watch {
	return &doctor.Watch{
		Machine:   checkup(home),
		Checkouts: checkouts,
		Files:     store.FS{},
		Runtime:   prereq.Runtime{Version: currentVersion(), OS: runtime.GOOS, Arch: runtime.GOARCH, PID: os.Getpid(), StartedAt: started},
		Now:       func() time.Time { return time.Now().UTC() },
		TTL:       environmentTTL,
	}
}

// checkup is what `redpact doctor` runs. Without a data folder there is no
// config.json, so Docker is looked for the way the Docker CLI does.
func checkup(home string) doctor.Service {
	d := dockerAddr{finder: &docker.Finder{Env: docker.FromOS(), Ping: docker.Ping}}
	if home != "" {
		d.finder, d.err = dockerFinder(home)
	}
	return doctor.Service{System: proc.System{}, Settings: testRunner(""), Docker: d, OS: runtime.GOOS}
}
