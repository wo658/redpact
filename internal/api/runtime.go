package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// lockWait covers an old runtime that is still exiting after it was asked
// to stop.
const lockWait = 5 * time.Second

// Runtime is the long-running process that serves one data folder.
type Runtime struct {
	// Home is the data folder.
	Home string
	// Settings names the port; it is read only once the lock is held.
	Settings Settings
	// Log is runtime.log.
	Log io.Writer
	// Build assembles what the runtime serves once it holds the data
	// folder and its port.
	Build func(ctx context.Context, s Started) (Built, error)
	// Spawn starts the replacement runtime after an update.
	Spawn func() error
}

// Started is what Build gets from Run.
type Started struct {
	// Runs ends with a signal or a serve error, not with a shutdown
	// request, which waits for runs.
	Runs context.Context
	// At is when this runtime started.
	At time.Time
	// Restart stops the runtime after its current runs and then starts
	// the updated binary.
	Restart func()
}

// Closer stops taking work and waits for what it has under way.
type Closer interface{ Close() }

// Built is the runtime Build assembled.
type Built struct {
	// Config is served as it is, except that Run sets Shutdown and Done.
	Config Config
	// Questions, Deliveries and Runs are closed in this order when the
	// runtime stops.
	Questions, Deliveries, Runs Closer
	// Release, when set, stops the background work Build started.
	Release func()
}

// Run serves until it is asked to stop (finishing its runs) or ctx ends
// (stopping them). When an update asked for a restart, it spawns the
// replacement only after letting go of the data folder, so the new one can
// take it.
func Run(ctx context.Context, rt Runtime) error {
	restart, err := rt.serve(ctx)
	if err != nil || !restart {
		return err
	}
	fmt.Fprintln(rt.Log, "redpact: restarting on the updated binary")
	return rt.Spawn()
}

func (rt Runtime) serve(ctx context.Context) (restart bool, err error) {
	release, err := LockWait(ctx, rt.Home, lockWait)
	if err != nil {
		return false, err
	}
	defer release()

	local, err := rt.Settings.Local()
	if err != nil {
		return false, err
	}
	port, fixed := local.ListenPort()
	ln, err := Listen(port, fixed, rt.Log)
	if err != nil {
		return false, err
	}
	port = ln.Addr().(*net.TCPAddr).Port

	runCtx, stopRuns := context.WithCancel(context.WithoutCancel(ctx))
	defer stopRuns()
	shutdown := make(chan struct{})
	var once sync.Once
	stop := func() { once.Do(func() { close(shutdown) }) }
	var restarting atomic.Bool
	started := time.Now().UTC()
	built, err := rt.Build(ctx, Started{
		Runs: runCtx,
		At:   started,
		Restart: func() {
			restarting.Store(true)
			stop()
		},
	})
	if err != nil {
		ln.Close()
		return false, err
	}
	if built.Release != nil {
		defer built.Release()
	}

	cfg := built.Config
	cfg.Shutdown = stop
	streamsDone := make(chan struct{})
	cfg.Done = streamsDone
	srv := &http.Server{Handler: New(cfg, port), ReadHeaderTimeout: 10 * time.Second}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()

	pid := os.Getpid()
	addr := ln.Addr().String()
	if err := WriteInfo(rt.Home, Info{Version: cfg.Version, PID: pid, Addr: addr, Token: cfg.Token, StartedAt: started}); err != nil {
		srv.Close()
		return false, err
	}
	// runtime.json stays while runs finish so new clients of the same
	// version see the runtime is busy rather than start a second one.
	defer RemoveInfo(rt.Home, pid)
	fmt.Fprintf(rt.Log, "redpact: runtime %s listening on http://%s\n", cfg.Version, addr)
	if cfg.Docker != nil {
		go logDocker(runCtx, cfg.Docker, rt.Log)
	}

	var serveErr error
	select {
	case <-shutdown:
		fmt.Fprintln(rt.Log, "redpact: stopping after the current runs")
	case <-ctx.Done():
		fmt.Fprintln(rt.Log, "redpact: stopping the current runs")
		stopRuns()
	case serveErr = <-served:
		stopRuns()
	}
	// Questions are not worth waiting for; a delivery that lands queues
	// tests, so deliveries end before runs.
	built.Questions.Close()
	built.Deliveries.Close()
	built.Runs.Close()
	close(streamsDone)
	stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(stopCtx)
	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}
	return restarting.Load(), serveErr
}

// logDocker looks once in the background so runtime.log says early which
// engine stacks will use, without holding up the start.
func logDocker(ctx context.Context, finder DockerFinder, log io.Writer) {
	h, err := finder.Host(ctx)
	if err != nil {
		fmt.Fprintf(log, "redpact: %v\n", err)
		return
	}
	fmt.Fprintf(log, "redpact: Docker at %s (%s)\n", h.Addr, h.Source)
}

// LockWait takes runtime.lock, waiting up to wait for a runtime that is
// still exiting to let go of it.
func LockWait(ctx context.Context, home string, wait time.Duration) (func(), error) {
	deadline := time.Now().Add(wait)
	for {
		release, err := Lock(home)
		if !errors.Is(err, ErrLocked) {
			return release, err
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("%w; see %s", ErrLocked, infoPath(home))
		}
		select {
		case <-time.After(50 * time.Millisecond):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// Listen takes the runtime's port. When the default port is taken, by
// another data folder's runtime or another program, the runtime takes any
// free port and says so; a port the user chose in config.json is not
// replaced.
func Listen(port int, fixed bool, warn io.Writer) (net.Listener, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil && !fixed {
		fmt.Fprintf(warn, "redpact: port %d is in use (%v); using a free port instead\n", port, err)
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		return nil, fmt.Errorf("cannot listen on runtime.port %d from config.json: %w", port, err)
	}
	return ln, nil
}
