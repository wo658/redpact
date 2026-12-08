package main

import (
	"context"
	"os"
	"runtime"
	"time"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/proc"
	"github.com/wo658/redpact/internal/setup"
	"github.com/wo658/redpact/internal/store"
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
	local, err := store.New(home).Local()
	if err != nil {
		return f, err
	}
	f.Override = local.DockerHost
	return f, nil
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
func environmentWatch(home string, checkouts setup.Checkouts, started time.Time) *setup.DoctorWatch {
	return &setup.DoctorWatch{
		Machine:   checkup(home),
		Checkouts: checkouts,
		Files:     store.FS{},
		Runtime:   setup.Runtime{Version: currentVersion(), OS: runtime.GOOS, Arch: runtime.GOARCH, PID: os.Getpid(), StartedAt: started},
		Now:       func() time.Time { return time.Now().UTC() },
		TTL:       environmentTTL,
	}
}

// checkup is what `redpact doctor` runs. Without a data folder there is no
// config.json, so Docker is looked for the way the Docker CLI does.
func checkup(home string) setup.DoctorService {
	d := dockerAddr{finder: &docker.Finder{Env: docker.FromOS(), Ping: docker.Ping}}
	if home != "" {
		d.finder, d.err = dockerFinder(home)
	}
	return setup.DoctorService{System: proc.System{}, Settings: testRunner(""), Docker: d, OS: runtime.GOOS}
}
