package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/wo658/redpact"
	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/checkout"
	"github.com/wo658/redpact/internal/diagram"
	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/proc"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/setup"
	"github.com/wo658/redpact/internal/store"
	"github.com/wo658/redpact/web"
)

// Events invalidate Git reads immediately. Between events, reuse reads across
// review screens to avoid refreshing every worktree on each navigation.
const listReadTTL = 15 * time.Second

// keptEvents is how many events the runtime keeps for clients that resume.
const keptEvents = 10000

// serve runs the runtime until it is asked to stop (finishing its runs) or
// gets a signal (stopping its runs). After an update from the web UI it
// starts a runtime on the new binary once it has let go of the data folder.
func serve(ctx context.Context, p runtimeConfig, services *runner.Services, stderr io.Writer) error {
	return api.Run(ctx, api.Runtime{
		Home:     p.home,
		Settings: store.New(p.home),
		Log:      stderr,
		Build: func(ctx context.Context, s api.Started) (api.Built, error) {
			return buildRuntime(ctx, s, p, services, stderr)
		},
		Spawn: api.Spawner(p.home),
	})
}

// runtimeConfig is what run reads from the machine once for the runtime.
type runtimeConfig struct {
	// home is the data folder.
	home string
	// dataDir is home made absolute, as an agent's sandbox needs.
	dataDir string
	// userHome is the user's home folder, or "" when it is unknown.
	userHome string
	// version is this build's, as runtimes compare it.
	version string
	// updates follows the published builds; a build from source never
	// asks.
	updates setup.UpdateService
	// engine finds the Docker engine everything in the runtime uses.
	engine *docker.Finder
}

// runtimeState is what the runtime knows about checkouts, repositories and
// runs. Every feature reads it, so it is built first. The checkouts and
// repos also read some features back; connect hands them those.
type runtimeState struct {
	bus       *checkout.Bus
	checkouts *checkout.Registry
	repos     *checkout.Service
	index     *store.Index
	// recorder is complete: it saves through index and publishes on bus.
	recorder runner.Recorder
	runs     *runner.Scheduler
}

// newState loads the data folder and closes the runs a runtime that died
// left behind. Its runs live as long as runCtx.
func newState(ctx, runCtx context.Context, p runtimeConfig, starter *runner.Services, stderr io.Writer) runtimeState {
	home := p.home
	st := store.New(home)
	bus := checkout.NewBus(keptEvents)
	starter.OnChange = func(project string) {
		bus.Publish(evidence.Event{Type: evidence.StackChanged, At: time.Now().UTC(), ProjectID: project})
	}
	// Listing checkouts reads every worktree of every known repository;
	// one tracker answers those reads from a snapshot per repository, so
	// git starts only when something in it moved.
	tracked := git.NewTracked()
	checkouts := checkout.New(tracked, systemClock{})
	checkouts.UseAdded(st)
	checkouts.UseSettings(func(root, repo string) (string, error) {
		return runner.SettingsDigest(store.FS{}, root, repo)
	})
	// The web lists checkouts on every event and from every tab; they
	// share git's answers for a moment, and an event that says a checkout
	// changed drops them before any client hears it.
	checkouts.CacheReads(listReadTTL)
	// Boards read git for every checkout off the base branch; every open
	// tab asks for the inbox they make up. Heard only touches this cache and
	// the one above, so the rest of the service is filled in below.
	repoService := checkout.NewService(tracked, store.FS{}, checkouts)
	repoService.CacheBoard(listReadTTL)
	repoService.Bases = tracked
	bus.Before = repoService.Heard
	// Every save goes through the index, so it lists runs without reading
	// them; it is rebuilt from the records here, once.
	index := store.NewIndex(st)
	rec := recorder(home, starter, p.engine)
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
	rec.Events = bus
	rec.Finished = func(run evidence.Run) { checkouts.Note(context.WithoutCancel(runCtx), run) }
	runs := runner.NewScheduler(runCtx, runner.Deps{
		Recorder:  rec,
		Records:   index,
		Checkouts: checkouts,
		Env:       os.Environ(),
		// config.json has no setting for it.
		Limit: runner.DefaultLimit(runtime.NumCPU()),
	})
	checkouts.UseQueue(runs)
	repoService.Lists = st
	repoService.Runs = runs
	repoService.Instances = starter
	repoService.Dialer = runner.PortChecker{}
	checkouts.UseProjects(func(repo string) string { return repoService.ProjectOf(runCtx, repo) })
	return runtimeState{bus: bus, checkouts: checkouts, repos: repoService, index: index, recorder: rec, runs: runs}
}

// connect hands the state the features it reads back. They read the state
// themselves, so neither side can be complete before the other exists.
func (s runtimeState) connect(reports *report.Service, deliveries *report.Merger, agents checkout.Agents, engine checkout.Engine) {
	s.checkouts.UseReports(reports)
	s.checkouts.UseMergeQueue(deliveries)
	s.repos.Agents = agents
	s.repos.Engine = engine
}

// newCleanup removes the containers and volumes runs leave behind.
func newCleanup(p runtimeConfig, state runtimeState, stderr io.Writer) *runner.Sweeper {
	// Runs the scheduler did not start, such as a merge's or one outside
	// the runtime, are known only from their records.
	live := runner.RecordedRuns{
		Scheduler: state.runs,
		Runs:      func() ([]evidence.Run, error) { return state.index.Latest("", 0), nil },
		Load:      store.New(p.home).LoadRun,
	}
	return sweeper(p.home, p.engine, live, stderr)
}

// newDeliveries lands reports. Deliveries end with a signal like runs do,
// and a shutdown request waits for them. plugin is the merge agent's.
func newDeliveries(runCtx context.Context, p runtimeConfig, state runtimeState, reports *report.Service, agents *agent.Launcher, cleanup *runner.Sweeper, harnessOf func() evidence.Harness, plugin string) *report.Merger {
	home := p.home
	prefs := report.Preferences{Home: home, Settings: testRunner("", nil, nil).Settings}
	return report.NewMerger(runCtx, report.MergeDeps{
		Git:             git.CLI{},
		OnMerged:        cleanup.AfterMerge,
		GitHub:          report.CLI{},
		DeliveryHow:     prefs.DeliveryHow,
		ReviewConflicts: prefs.ReviewConflicts,
		Plugin:          plugin,
		Reports:         reports,
		Checkouts:       state.checkouts,
		Agents:          agents,
		// Tests merged code when the target moved.
		Recorder: state.recorder,
		Env:      os.Environ(),
		Events:   state.bus,
		Clock:    systemClock{},
		// Merge worktrees are a cache beside the data folder: they can be
		// made again.
		Dir:       store.New(home).MergeDir(),
		Harness:   evidence.HarnessClaude,
		HarnessOf: harnessOf,
		// Without a home folder the agent's credential folders cannot be
		// named, and agent.Build refuses the start.
		Home:    p.userHome,
		DataDir: p.dataDir,
	})
}

// newAsker answers people's questions with agents. plugin is the entry
// plugin.
func newAsker(runCtx context.Context, p runtimeConfig, state runtimeState, reports *report.Service, agents *agent.Launcher, harnessOf func() evidence.Harness, plugin string) *report.Asker {
	st := store.New(p.home)
	return report.NewAsker(runCtx, report.AskDeps{
		Checkouts: state.checkouts,
		Reports:   reports,
		Agents:    agents,
		Git:       git.CLI{},
		Runs:      st,
		Records:   st,
		Files:     store.FS{},
		Clock:     systemClock{},
		Random:    rand.Reader,
		HarnessOf: harnessOf,
		Home:      p.userHome,
		DataDir:   p.dataDir,
		Plugin:    plugin,
	})
}

// buildRuntime assembles what the runtime serves. api.Run calls it once it
// holds the data folder and its port, and closes what it returns. Nothing
// runs in the background until every part is connected.
func buildRuntime(ctx context.Context, s api.Started, p runtimeConfig, starter *runner.Services, stderr io.Writer) (api.Built, error) {
	home := p.home
	runCtx := s.Runs
	st := store.New(home)
	token, err := st.Token(rand.Reader)
	if err != nil {
		return api.Built{}, fmt.Errorf("cannot keep the runtime token: %w", err)
	}
	state := newState(ctx, runCtx, p, starter, stderr)
	cleanup := newCleanup(p, state, stderr)
	// Commits carry the verdict of the run that tested their tree.
	verdicts := checkout.Verdicts{Git: git.CLI{}, Runs: state.index}
	reports := report.New(report.Deps{
		Git:       git.CLI{},
		Checkouts: state.checkouts,
		Runs:      state.index,
		Verdicts:  verdicts,
		Store:     report.Files{Dir: st.Dir},
		Clock:     systemClock{},
		Events:    state.bus,
	})
	// One launcher for every agent the runtime starts, so one runs per
	// checkout whatever its role.
	si := signIns(home)
	agents := launcher(home, state.bus)
	entryPlugin, mergePlugin := unpackPlugins(stderr)
	deliveries := newDeliveries(runCtx, p, state, reports, agents, cleanup, si.Harness, mergePlugin)
	asks := newAsker(runCtx, p, state, reports, agents, si.Harness, entryPlugin)
	diagrams := diagram.NewService(diagram.Deps{
		Git:       git.CLI{},
		ProjectOf: state.repos.ProjectOf,
		Store:     diagram.Files{Dir: st.Dir},
		Clock:     systemClock{},
		Events:    state.bus,
	})
	skillCatalog := setup.Catalog{
		Service:  setup.ConnectorService{Worktree: git.CLI{}, Files: store.FS{}},
		Projects: state.repos,
		Home:     p.userHome,
	}
	// One cached check serves the environment banner and the services'
	// health.
	environment := &setup.DoctorWatch{
		Machine:   checkup(p.engine),
		Checkouts: state.checkouts,
		Files:     store.FS{},
		Runtime:   setup.Runtime{Version: p.version, OS: runtime.GOOS, Arch: runtime.GOARCH, PID: os.Getpid(), StartedAt: s.At},
		Now:       func() time.Time { return time.Now().UTC() },
	}
	state.connect(reports, deliveries, agents, environment)
	// The published builds are checked once a local day.
	updates := &setup.Watch{
		Service: p.updates,
		Memory:  st.UpdateChecks(),
		Now:     time.Now,
		Restart: s.Restart,
	}
	apps := baseApps(home, starter, p.engine, state.bus, stderr)
	services := sessionServices(home, starter, p.engine, cleanup.Runs)
	worktreeApps := &runner.WorktreeApps{Apps: apps, Lock: st.LockSession, Uses: st.Uses(), Services: services, Sources: state.checkouts, Git: git.CLI{}}
	release := background{
		cleanup:    cleanup,
		asks:       asks,
		deliveries: deliveries,
		checkouts:  state.checkouts,
		bus:        state.bus,
		updates:    updates,
		apps:       apps,

		worktreeApps: worktreeApps,
	}.start(ctx, runCtx, stderr)

	return api.Built{
		Config: api.Config{
			Explorations: st.Explorations,
			Version:      p.version,
			Token:        token,
			Runs:         state.runs,
			Checkouts:    state.checkouts,
			Adder:        state.checkouts,
			Home:         p.userHome,
			Events:       state.bus,
			Repos:        state.repos,
			Reports:      reports,
			Diagrams:     diagrams,
			Deliveries:   deliveries,
			Questions:    asks,
			Skills:       skillCatalog,
			SignIns:      si,
			Environment:  environment,
			Setup:        setupService(home, starter, p.engine),
			Lists:        projectLists(home, p.engine),
			Environ:      os.Environ(),
			Updates:      updates,
			Releaser:     cleanup,
			BaseApps:     apps,
			WorktreeApps: worktreeApps,
			Web:          web.FS(),
			Docker:       p.engine,
			Reveal:       proc.Reveal,
			Settings:     st,
			LocalValues:  locals(home),
			Explorer:     runner.Explorer{Store: st, Git: git.CLI{}, Clock: systemClock{}},
			Services:     services,
			Worktrees:    testRunner("", nil, nil),
		},
		Questions:  asks,
		Deliveries: deliveries,
		Runs:       state.runs,
		Release:    release,
	}, nil
}

// background is what works without being asked once the runtime is
// assembled.
type background struct {
	cleanup    *runner.Sweeper
	asks       *report.Asker
	deliveries *report.Merger
	checkouts  *checkout.Registry
	bus        *checkout.Bus
	updates    *setup.Watch
	apps       *runner.BaseApps

	worktreeApps *runner.WorktreeApps
}

// start recovers what the last runtime left, in the order given here, and
// then follows what changes outside Redpact. No request is served before it
// returns. api.Run calls release once the questions, deliveries and runs
// are closed, so cleanup outlives them.
func (b background) start(ctx, runCtx context.Context, stderr io.Writer) (release func()) {
	// Container runs leave containers when a runtime dies and volumes that
	// outlive their worktree. No run is live yet, so the first sweep
	// removes what a crashed runtime left. It starts before a recovered
	// delivery can start a run, and does not hold recovery up.
	sweepCtx, stopSweep := context.WithCancel(context.WithoutCancel(ctx))
	sweepTicker := time.NewTicker(runner.SweepEvery)
	go runner.SweepLoop(sweepCtx, b.cleanup.Sweep, sweepTicker.C, stderr)
	// Close abandoned agent records before a recovered delivery starts an agent.
	b.asks.Recover()
	b.deliveries.Recover(ctx)
	// Work merged outside Redpact while it was stopped closes its report.
	b.deliveries.Settle(ctx)

	// Pull requests are merged or closed on GitHub, not here.
	followTicker := time.NewTicker(report.FollowEvery)
	go b.deliveries.FollowEach(runCtx, followTicker.C)
	// Commits, branch switches and new worktrees, as they happen.
	go b.checkouts.WatchGit(runCtx, b.bus, stderr)
	updateTicker := time.NewTicker(setup.UpdateCheckEvery)
	go b.updates.Run(runCtx, updateTicker.C, stderr)
	// Base branch apps a person asked for come back with the runtime and
	// follow their base branch.
	followBaseTicker := time.NewTicker(runner.BaseAppFollowEvery)
	go func() {
		b.apps.Resume(runCtx)
		b.apps.FollowLoop(runCtx, followBaseTicker.C)
	}()

	// Worktrees' apps whose settings ask for it are rebuilt on commits.
	go b.worktreeApps.FollowCommits(runCtx, b.bus)

	return func() {
		stopSweep()
		sweepTicker.Stop()
		followTicker.Stop()
		updateTicker.Stop()
		followBaseTicker.Stop()
		b.apps.Close()
	}
}

// unpackPlugins writes the embedded plugins into the user's cache for the
// agents Redpact starts, outside the data folder they may not read, and
// returns the entry plugin's folder and the merge agent's. A setup agent
// without one still starts and a merge agent is refused, so a failure is
// only said.
func unpackPlugins(stderr io.Writer) (entry, merge string) {
	cache, err := os.UserCacheDir()
	if err == nil {
		var dir string
		if dir, err = redpact.Unpack(filepath.Join(cache, "redpact", "plugin")); err == nil {
			return filepath.Join(dir, redpact.EntryPlugin), filepath.Join(dir, redpact.MergePlugin)
		}
	}
	fmt.Fprintf(stderr, "redpact: agents have no skills to load: %v\n", err)
	return "", ""
}
