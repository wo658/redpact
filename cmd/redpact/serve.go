package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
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

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/checkout"
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/diagram"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/proc"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/setup"
	"github.com/wo658/redpact/internal/store"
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
func serve(ctx context.Context, p paths, services *runner.Services, stderr io.Writer) error {
	var restart atomic.Bool
	if err := runRuntime(ctx, p, services, stderr, &restart); err != nil || !restart.Load() {
		return err
	}
	fmt.Fprintln(stderr, "redpact: restarting on the updated binary")
	return api.Spawner(p.home)()
}

// paths are the folders run reads once.
type paths struct {
	// home is the data folder.
	home string
	// dataDir is home made absolute, as an agent's sandbox needs.
	dataDir string
	// userHome is the user's home folder, or "" when it is unknown.
	userHome string
}

func runRuntime(ctx context.Context, p paths, starter *runner.Services, stderr io.Writer, restart *atomic.Bool) error {
	home := p.home
	release, err := lock(ctx, home)
	if errors.Is(err, api.ErrLocked) {
		return fmt.Errorf("another runtime is running; see %s", filepath.Join(home, "runtime.json"))
	}
	if err != nil {
		return err
	}
	defer release()

	local, err := store.New(home).Local()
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
	bus := checkout.NewBus(keptEvents)
	starter.OnChange = func(project string) {
		bus.Publish(evidence.Event{Type: evidence.StackChanged, At: time.Now().UTC(), ProjectID: project})
	}
	// Listing checkouts reads every worktree of every known repository;
	// one tracker answers those reads from a snapshot per repository, so
	// git starts only when something in it moved.
	tracked := git.NewTracked()
	checkouts := checkout.New(tracked, st, systemClock{})
	checkouts.UseAdded(st)
	// The web lists checkouts on every event and from every tab; they
	// share git's answers for a moment, and an event that says a checkout
	// changed drops them before any client hears it.
	checkouts.CacheReads(listReadTTL)
	// Boards read git for every checkout off the base branch; History and
	// the inbox ask for them together. Heard only touches this cache, so
	// the rest of the service is filled in below.
	repoService := checkout.NewService(tracked, store.FS{}, checkouts)
	repoService.CacheBoard(listReadTTL)
	bus.Before = func(e evidence.Event) {
		checkouts.Heard(e)
		repoService.Heard(e)
	}
	// Every save goes through the index, so it lists runs without reading
	// them; it is rebuilt from the records here, once.
	index := store.NewIndex(st)
	rec := recorder(home, starter)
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
	runs := runner.NewScheduler(runCtx, runner.Deps{
		Recorder:  rec,
		Records:   index,
		Checkouts: checkouts,
		Env:       os.Environ(),
		// A constant until config.json (M2) makes it a setting.
		Limit: runner.DefaultLimit(runtime.NumCPU()),
	})
	checkouts.UseQueue(runs)
	// Container runs leave containers when a runtime dies and volumes that
	// outlive their worktree. No run is live yet, so the first sweep
	// removes what a crashed runtime left.
	sweepCtx, stopSweep := context.WithCancel(context.WithoutCancel(ctx))
	defer stopSweep()
	sweepTicker := time.NewTicker(runner.SweepEvery)
	defer sweepTicker.Stop()
	// Runs the scheduler did not start, such as a merge's or one outside
	// the runtime, are known only from their records.
	live := runner.RecordedRuns{
		Scheduler: runs,
		Runs:      func() ([]evidence.Run, error) { return index.Latest("", 0), nil },
		Load:      st.LoadRun,
	}
	cleanup := sweeper(home, live, stderr)
	go runner.SweepLoop(sweepCtx, cleanup.Sweep, sweepTicker.C, stderr)
	// Commits carry the verdict of the run that tested their tree.
	verdicts := checkout.Verdicts{Git: git.CLI{}, Runs: index}
	reports := report.New(report.Deps{
		Git:       git.CLI{},
		Checkouts: checkouts,
		Runs:      index,
		Verdicts:  verdicts,
		Store:     report.Files{Dir: st.Dir},
		Clock:     systemClock{},
		Events:    bus,
	})
	checkouts.UseReports(reports)
	// One launcher for every agent the runtime starts, so one runs per
	// checkout whatever its role.
	agents := launcher(home, bus)
	var merging report.MergeAgents = agents
	if mergeAgents != nil {
		merging = mergeAgents
	}
	// Deliveries end with a signal like runs do, and a shutdown request
	// waits for them. Their merge worktrees are a cache beside the data
	// folder: they can be made again.
	deliveries := report.NewMerger(runCtx, report.MergeDeps{
		Git:      git.CLI{},
		OnMerged: cleanup.AfterMerge,
		GitHub:   report.CLI{},
		DeliveryHow: report.Preferences{
			Home:     home,
			Settings: testRunner("", nil).Settings,
		}.DeliveryHow,
		Reports:   reports,
		Checkouts: checkouts,
		Agents:    merging,
		// Tests merged code when the target moved.
		Recorder: rec,
		Env:      os.Environ(),
		Events:   bus,
		Clock:    systemClock{},
		Dir:      st.MergeDir(),
		// The one CLI Redpact can sandbox today; a setting comes with a
		// second one.
		Harness: evidence.Claude,
		// Without a home folder the agent's credential folders cannot be
		// named, and agent.Build refuses the start.
		Home:    p.userHome,
		DataDir: p.dataDir,
	})
	checkouts.UseMergeQueue(deliveries)
	asks := report.NewAsker(runCtx, report.AskDeps{
		Checkouts: checkouts,
		Reports:   reports,
		Agents:    agents,
		Git:       git.CLI{},
		Runs:      st,
		Records:   st,
		Files:     store.FS{},
		Clock:     systemClock{},
		Random:    rand.Reader,
		Home:      p.userHome,
		DataDir:   p.dataDir,
	})
	// Close abandoned agent records before a recovered delivery starts an agent.
	asks.Recover()
	deliveries.Recover(ctx)
	// Work merged outside Redpact while it was stopped closes its report.
	deliveries.Settle(ctx)
	// Pull requests are merged or closed on GitHub, not here.
	followTicker := time.NewTicker(report.FollowEvery)
	defer followTicker.Stop()
	go deliveries.FollowEach(runCtx, followTicker.C)
	// Commits, branch switches and new worktrees, as they happen.
	go checkouts.WatchGit(runCtx, bus, stderr)
	findDocker := dockerFinder(home)
	repoService.Lists = st
	repoService.Runs = runs
	repoService.Instances = starter
	repoService.Agents = agents
	checkouts.UseProjects(func(repo string) string { return repoService.ProjectOf(runCtx, repo) })
	skillCatalog, err := connectorCatalog(repoService, p.userHome)
	if err != nil {
		return err
	}
	diagrams := diagram.NewService(diagram.Deps{
		Git:       git.CLI{},
		ProjectOf: repoService.ProjectOf,
		Store:     diagram.Files{Dir: st.Dir},
		Clock:     systemClock{},
		Events:    bus,
	})
	started := time.Now().UTC()
	// One cached check serves the environment banner and the services'
	// health.
	environment := &setup.DoctorWatch{
		Machine:   checkup(dockerFinder(home)),
		Checkouts: checkouts,
		Files:     store.FS{},
		Runtime:   setup.Runtime{Version: currentVersion(), OS: runtime.GOOS, Arch: runtime.GOARCH, PID: os.Getpid(), StartedAt: started},
		Now:       func() time.Time { return time.Now().UTC() },
	}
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
			Explorations: st.Explorations,
			Version:      currentVersion(),
			Token:        token,
			Runs:         runs,
			Checkouts:    checkouts,
			Adder:        checkouts,
			Home:         p.userHome,
			Events:       bus,
			Repos:        checkout.Judged{Service: repoService, Verdicts: verdicts},
			Reports:      reports,
			Diagrams:     diagrams,
			Deliveries:   deliveries,
			Questions:    asks,
			Skills:       skillCatalog,
			SignIns:      signIns(home),
			Environment:  environment,
			Setup:        setupService(home, nil, starter),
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
	if err := api.WriteInfo(home, api.Info{Version: currentVersion(), PID: pid, Addr: addr, Token: token, StartedAt: started}); err != nil {
		srv.Close()
		return err
	}
	// runtime.json stays while runs finish so new clients of the same
	// version see the runtime is busy rather than start a second one.
	defer api.RemoveInfo(home, pid)
	fmt.Fprintf(stderr, "redpact: runtime %s listening on http://%s\n", currentVersion(), addr)
	// Look once in the background so runtime.log says early which engine
	// stacks will use, without holding up the start.
	go func() {
		if h, err := findDocker.Host(runCtx); err == nil {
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
		release, err := api.Lock(home)
		if !errors.Is(err, api.ErrLocked) || time.Now().After(deadline) {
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
func updateWatch(home string, restart func()) *setup.Watch {
	svc, ok := updateService()
	if !ok {
		svc = setup.UpdateService{Current: currentVersion(), FromSource: true}
	}
	return &setup.Watch{Service: svc, Memory: store.New(home).UpdateChecks(), Now: time.Now, Restart: restart}
}

func watchUpdates(ctx context.Context, w *setup.Watch, every <-chan time.Time, log io.Writer) {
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
func connectorCatalog(projects setup.Projects, userHome string) (setup.Catalog, error) {
	content, err := fs.ReadFile(skills.FS(), skills.ConnectorPath)
	if err != nil {
		return setup.Catalog{}, err
	}
	return setup.Catalog{
		Service:  setup.ConnectorService{Worktree: git.CLI{}, Files: store.FS{}},
		Projects: projects,
		Home:     userHome,
		Content:  content,
	}, nil
}
