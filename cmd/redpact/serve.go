package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"github.com/wo658/redpact/internal/domain/config"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wo658/redpact/internal/app/architecture"
	"github.com/wo658/redpact/internal/app/ask"
	"github.com/wo658/redpact/internal/app/connector"
	"github.com/wo658/redpact/internal/app/events"
	"github.com/wo658/redpact/internal/app/merge"
	"github.com/wo658/redpact/internal/app/registry"
	"github.com/wo658/redpact/internal/app/report"
	"github.com/wo658/redpact/internal/app/repos"
	"github.com/wo658/redpact/internal/app/scheduler"
	"github.com/wo658/redpact/internal/app/update"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/infra/clock"
	"github.com/wo658/redpact/internal/infra/daemon"
	"github.com/wo658/redpact/internal/infra/disk"
	"github.com/wo658/redpact/internal/infra/git"
	"github.com/wo658/redpact/internal/infra/proc"
	"github.com/wo658/redpact/internal/infra/store"
	"github.com/wo658/redpact/internal/transport/api"
	"github.com/wo658/redpact/skills"
	"github.com/wo658/redpact/web"
)

// Events invalidate Git reads immediately. Between events, reuse reads across
// review screens to avoid refreshing every worktree on each navigation.
const listReadTTL = 15 * time.Second

// keptEvents is how many events the runtime keeps for clients that resume.
const keptEvents = 10000

// lockWait covers an old runtime that is still exiting after it was asked
// to stop.
const lockWait = 5 * time.Second

// updateCheckEvery is how often the runtime asks whether a new day began;
// the check itself runs once a local day.
const updateCheckEvery = time.Hour

// serve runs the runtime until it is asked to stop (finishing its runs) or
// gets a signal (stopping its runs). After an update from the web UI it
// starts a runtime on the new binary once it has let go of the data folder.
func serve(ctx context.Context, home string, stderr io.Writer) error {
	var restart atomic.Bool
	if err := runRuntime(ctx, home, stderr, &restart); err != nil || !restart.Load() {
		return err
	}
	fmt.Fprintln(stderr, "redpact: restarting on the updated binary")
	return daemon.Spawner(home)()
}

func runRuntime(ctx context.Context, home string, stderr io.Writer, restart *atomic.Bool) error {
	release, err := lock(ctx, home)
	if errors.Is(err, daemon.ErrLocked) {
		return fmt.Errorf("another runtime is running; see %s", filepath.Join(home, "runtime.json"))
	}
	if err != nil {
		return err
	}
	defer release()

	local, err := loadLocal(home)
	if err != nil {
		return err
	}
	port, fixed := local.ListenPort()
	ln, err := listen(port, fixed, stderr)
	if err != nil {
		return fmt.Errorf("cannot listen on runtime.port %d from config.json: %w", port, err)
	}
	port = ln.Addr().(*net.TCPAddr).Port
	st := store.New(home)
	token, err := st.Token(rand.Reader)
	if err != nil {
		return fmt.Errorf("cannot keep the runtime token: %w", err)
	}
	bus := events.NewBus(keptEvents)
	starter := serviceStarter(home).s
	starter.OnChange = func(project string) {
		bus.Publish(evidence.Event{Type: evidence.StackChanged, At: time.Now().UTC(), ProjectID: project})
	}
	// Listing checkouts reads every worktree of every known repository;
	// one tracker answers those reads from a snapshot per repository, so
	// git starts only when something in it moved.
	tracked := git.NewTracked()
	checkouts := registry.New(tracked, st, clock.System{})
	checkouts.UseAdded(st)
	// The web lists checkouts on every event and from every tab; they
	// share git's answers for a moment, and an event that says a checkout
	// changed drops them before any client hears it.
	checkouts.CacheReads(listReadTTL)
	// Boards read git for every checkout off the base branch; History and
	// the inbox ask for them together. Heard only touches this cache, so
	// the rest of the service is filled in below.
	repoService := repos.New(tracked, disk.FS{}, checkouts)
	repoService.CacheBoard(listReadTTL)
	bus.Before = func(e evidence.Event) {
		checkouts.Heard(e)
		repoService.Heard(e)
	}
	// Every save goes through the index, so it lists runs without reading
	// them; it is rebuilt from the records here, once.
	index := store.NewIndex(st)
	rec := recorder(home)
	rec.Store = index
	rec.Records = index
	if runs, err := index.Load(); err == nil {
		// We hold the lock, so any run still queued or running belongs to a
		// runtime that died; close it before anyone reads it.
		runs, err = rec.Recover(runs)
		if err != nil {
			fmt.Fprintf(stderr, "redpact: %v\n", err)
		}
		checkouts.Load(ctx, runs)
	}

	// Runs end with a signal, but not with a shutdown request.
	runCtx, stopRuns := context.WithCancel(context.WithoutCancel(ctx))
	defer stopRuns()
	rec.Events = bus
	rec.Finished = func(run evidence.Run) { checkouts.Note(context.WithoutCancel(runCtx), run) }
	runs := scheduler.New(runCtx, scheduler.Deps{
		Recorder:  rec,
		Records:   index,
		Checkouts: checkouts,
		Env:       os.Environ(),
		// A constant until config.json (M2) makes it a setting.
		Limit: scheduler.DefaultLimit(runtime.NumCPU()),
	})
	checkouts.UseQueue(runs)
	// Container runs leave containers when a runtime dies and volumes that
	// outlive their worktree. No run is live yet, so the first sweep
	// removes what a crashed runtime left.
	sweepCtx, stopSweep := context.WithCancel(context.WithoutCancel(ctx))
	defer stopSweep()
	sweepTicker := time.NewTicker(sweepEvery)
	defer sweepTicker.Stop()
	// Runs the scheduler did not start, such as a merge's or one outside
	// the runtime, are known only from their records.
	live := recordedRuns{
		scheduler: runs,
		runs:      func() ([]evidence.Run, error) { return index.Latest("", 0), nil },
		load:      st.LoadRun,
	}
	cleanup := sweeper(home, live, stderr)
	go sweepLoop(sweepCtx, cleanup.Sweep, sweepTicker.C, stderr)
	// Commits carry the verdict of the run that tested their tree.
	verdicts := repos.Verdicts{Git: git.CLI{}, Runs: index}
	reports := report.New(report.Deps{
		Git:       git.CLI{},
		Checkouts: checkouts,
		Runs:      index,
		Verdicts:  verdicts,
		Store:     st,
		Clock:     clock.System{},
		Events:    bus,
	})
	checkouts.UseReports(reports)
	// One launcher for every agent the runtime starts, so one runs per
	// checkout whatever its role.
	agents := launcher(home, bus)
	var merging merge.Agents = agents
	if mergeAgents != nil {
		merging = mergeAgents
	}
	// Deliveries end with a signal like runs do, and a shutdown request
	// waits for them.
	deliveries := mergeManager(runCtx, home, mergeParts{
		OnMerged:  cleanup.AfterMerge,
		Reports:   reports,
		Checkouts: checkouts,
		Recorder:  rec,
		Events:    bus,
		Agents:    merging,
	})
	checkouts.UseMergeQueue(deliveries)
	asks := questions(runCtx, home, agents, ask.Deps{Checkouts: checkouts, Reports: reports})
	// Close abandoned agent records before a recovered delivery starts an agent.
	asks.Recover()
	deliveries.Recover(ctx)
	// Work merged outside Redpact while it was stopped closes its report.
	deliveries.Settle(ctx)
	// Pull requests are merged or closed on GitHub, not here.
	go follow(runCtx, deliveries)
	// Commits, branch switches and new worktrees, as they happen.
	go watchGit(runCtx, checkouts, bus, stderr)
	findDocker := dockerLookup(home)
	repoService.Lists = st
	repoService.Runs = runs
	repoService.Instances = starter
	repoService.Agents = agents
	checkouts.UseProjects(func(repo string) string { return repoService.ProjectOf(runCtx, repo) })
	skillCatalog, err := connectorCatalog(repoService)
	if err != nil {
		return err
	}
	diagrams := architecture.New(architecture.Deps{
		Git:       git.CLI{},
		ProjectOf: repoService.ProjectOf,
		Store:     st,
		Clock:     clock.System{},
		Events:    bus,
	})
	started := time.Now().UTC()
	// One cached check serves the environment banner and the services'
	// health.
	environment := environmentWatch(home, checkouts, started)
	repoService.Engine = environment

	shutdown := make(chan struct{})
	var once sync.Once
	stop := func() { once.Do(func() { close(shutdown) }) }
	updates := updateWatch(home, func() {
		restart.Store(true)
		stop()
	})
	updateTicker := time.NewTicker(updateCheckEvery)
	defer updateTicker.Stop()
	go watchUpdates(runCtx, updates, updateTicker.C, stderr)
	streamsDone := make(chan struct{})
	srv := &http.Server{
		Handler: api.New(api.Config{
			Explorations: func(id string) ([]evidence.Exploration, error) { return explorations(home, id) },
			Version:      currentVersion(),
			Token:        token,
			Runs:         runs,
			Checkouts:    checkouts,
			Adder:        checkouts,
			Home:         userHome(),
			Events:       bus,
			Repos:        repos.Judged{Service: repoService, Verdicts: verdicts},
			Reports:      reports,
			Diagrams:     diagrams,
			Deliveries:   deliveries,
			Questions:    asks,
			Skills:       skillCatalog,
			SignIns:      signIns(home),
			Environment:  environment,
			Setup:        setupService(home, nil),
			Environ:      os.Environ(),
			Shutdown:     stop,
			Updates:      updates,
			Web:          web.FS(),
			Done:         streamsDone,
			Docker:       findDocker,
			Reveal:       proc.Reveal,
			Machine: func() (config.MachineListing, error) {
				local, err := st.Local()
				if err != nil {
					return config.MachineListing{}, err
				}
				return config.ListMachine(local), nil
			},
			LocalNames: func(repoID string) ([]string, error) {
				values, err := st.LoadEnv(repoID)
				if err != nil {
					return nil, err
				}
				return slices.Sorted(maps.Keys(values)), nil
			},
		}, port),
		ReadHeaderTimeout: 10 * time.Second,
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()

	pid := os.Getpid()
	addr := ln.Addr().String()
	if err := daemon.WriteInfo(home, daemon.Info{Version: currentVersion(), PID: pid, Addr: addr, Token: token, StartedAt: started}); err != nil {
		srv.Close()
		return err
	}
	// runtime.json stays while runs finish so new clients of the same
	// version see the runtime is busy rather than start a second one.
	defer daemon.RemoveInfo(home, pid)
	fmt.Fprintf(stderr, "redpact: runtime %s listening on http://%s\n", currentVersion(), addr)
	// Look once in the background so runtime.log says early which engine
	// stacks will use, without holding up the start.
	go func() {
		if h, err := findDocker(runCtx); err == nil {
			fmt.Fprintf(stderr, "redpact: Docker at %s (%s)\n", h.Addr, h.Source)
		} else {
			fmt.Fprintf(stderr, "redpact: %v\n", err)
		}
	}()

	var serveErr error
	select {
	case <-shutdown:
		fmt.Fprintln(stderr, "redpact: stopping after the current runs")
	case <-ctx.Done():
		fmt.Fprintln(stderr, "redpact: stopping the current runs")
		stopRuns()
	case serveErr = <-served:
		stopRuns()
	}
	// Questions are not worth waiting for; a delivery that lands queues
	// tests, so deliveries end before runs.
	asks.Close()
	deliveries.Close()
	runs.Close()
	close(streamsDone)
	stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(stopCtx)
	if errors.Is(serveErr, http.ErrServerClosed) {
		return nil
	}
	return serveErr
}

func lock(ctx context.Context, home string) (func(), error) {
	deadline := time.Now().Add(lockWait)
	for {
		release, err := daemon.Lock(home)
		if !errors.Is(err, daemon.ErrLocked) || time.Now().After(deadline) {
			return release, err
		}
		select {
		case <-time.After(50 * time.Millisecond):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// updateWatch checks the published builds once a local day; a build from
// source never asks.
func updateWatch(home string, restart func()) *update.Watch {
	svc, ok := updateService()
	if !ok {
		svc = update.Service{Current: currentVersion(), FromSource: true}
	}
	return &update.Watch{Service: svc, Memory: store.New(home).UpdateChecks(), Now: time.Now, Restart: restart}
}

func watchUpdates(ctx context.Context, w *update.Watch, every <-chan time.Time, log io.Writer) {
	for {
		if err := w.Tick(ctx); err != nil && ctx.Err() == nil {
			fmt.Fprintf(log, "redpact: update check: %v\n", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-every:
		}
	}
}

// listen takes the runtime's port. When the default port is taken, by
// another data folder's runtime or another program, the runtime takes any
// free port and says so; a port the user chose in config.json is not
// replaced.
func listen(port int, fixed bool, warn io.Writer) (net.Listener, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err == nil || fixed {
		return ln, err
	}
	fmt.Fprintf(warn, "redpact: port %d is in use (%v); using a free port instead\n", port, err)
	return net.Listen("tcp", "127.0.0.1:0")
}

// connectorCatalog lets the web UI install the connector skill the way
// `redpact skills install` does.
func connectorCatalog(projects connector.Projects) (connector.Catalog, error) {
	content, err := fs.ReadFile(skills.FS(), skills.ConnectorPath)
	if err != nil {
		return connector.Catalog{}, err
	}
	// A missing home only matters to user-scope installs, which report it.
	userHome, _ := os.UserHomeDir()
	return connector.Catalog{
		Service:  connector.Service{Worktree: git.CLI{}, Files: disk.FS{}},
		Projects: projects,
		Home:     userHome,
		Content:  content,
	}, nil
}
