package main

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/proc"
	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/store"
)

var (
	startersMu sync.Mutex
	starters   = map[string]*runner.Services{}
)

// serviceStarter starts the services tests name with uses. There is one per
// data folder in this process, so runs share its build locks.
func serviceStarter(home string) *runner.Services {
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
		s = &runner.Services{
			Lists:   store.New(home),
			Git:     git.CLI{},
			Files:   store.FS{},
			Compose: docker.Reader{},
			Containers: docker.Docker{
				PublishIP:   publish,
				SnapshotDir: filepath.Join(home, "state", "snapshots"),
				LockBuilder: func(id string) (func(), error) { return (store.FS{}).Lock(sessionLockPath(home, id)) },
			},
			Shell:    proc.Shell{},
			Network:  runner.PortChecker{},
			Locks:    store.FS{},
			AppsDir:  filepath.Join(home, "state", "apps"),
			Labels:   map[string]string{docker.LabelHome: evidence.RepoID(home)},
			PortHost: host,
			BaseDir:  filepath.Join(home, "state", "base"),
		}
		starters[home] = s
	}
	return s
}
