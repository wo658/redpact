// Command redpact runs tests for agent worktrees against real dependencies,
// records evidence and reports merge verdicts.
package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/cli"
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/proc"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/setup"
	"github.com/wo658/redpact/internal/store"
)

// version is set at release time with -ldflags "-X main.version=...".
var version = setup.DevVersion

// noRuntimeEnv makes `redpact test` run in its own process instead of the
// runtime. Tests and debugging use it.
const noRuntimeEnv = "REDPACT_NO_RUNTIME"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(stderr, "redpact: %v\n", err)
		return cli.ExitEnv
	}
	// A missing home only matters to the runtime's user-scope skill check,
	// which reports it.
	userHome, _ := os.UserHomeDir()
	// Without its own path this binary cannot be replaced, so it has no
	// updates, and a dev build keeps its plain version.
	exe, exeErr := os.Executable()
	current := setup.Executable{Path: exe}.Version(version)
	updates := setup.NewUpdateService(version, current, exe, os.Getenv("REDPACT_DOWNLOAD_URL"))
	if exeErr != nil {
		// The runtime then watches for no builds either.
		updates.FromSource = true
	}
	tests := testRunner("", nil, nil)
	env := cli.Env{
		Dir:     dir,
		Stdout:  stdout,
		Stderr:  stderr,
		Version: current,
		Connector: setup.ProjectService{
			Worktree: git.CLI{},
			Files:    store.FS{},
			Skill:    setup.ConnectorService{Worktree: git.CLI{}, Files: store.FS{}},
		},
		// A scan only reads the worktree, so it runs here: a setup agent's
		// sandbox reaches no runtime.
		Scanner:  api.LocalScanner{Setup: setup.Service{Worktree: git.CLI{}, Files: store.FS{}, Scanner: setup.FileScanner{}}},
		ReadFile: os.ReadFile,
		Environ:  os.Environ(),
		Doctor:   checkup(docker.NewFinder("")),
		ReadSecret: func(prompt string) (string, error) {
			return cli.ReadSecret(os.Stdin, stderr, prompt)
		},
	}
	if exeErr == nil {
		env.Updater = updates
	}
	// Only the commands that record or reach the runtime need the data
	// folder, so context and connect still work without one.
	home, err := store.Home()
	machineHome := home
	if err != nil {
		// Without a data folder only the repository's settings apply.
		machineHome = ""
	}
	// One of each per process: every run in it shares the build locks, and
	// everything that needs Docker uses the engine doctor names.
	var engine *docker.Finder
	var services *runner.Services
	if err == nil {
		engine = dockerFinder(home)
		services = newServices(home, engine)
	}
	env.ReportStyle = report.Preferences{Home: machineHome, Settings: tests.Settings}.Style
	if err != nil {
		missing := cli.Unavailable{Err: err}
		env.Tester = missing
		noRuntime := func(context.Context) (api.Client, error) { return api.Client{}, err }
		env.Vault = cli.RuntimeVault{Connect: noRuntime}
		env.Reporter = cli.RuntimeReporter{Connect: noRuntime}
		env.Status = cli.RuntimeStatus{Connect: noRuntime}
		env.Setup = cli.RuntimeSetup{Connect: noRuntime}
		env.Projects = cli.RuntimeProjects{Connect: noRuntime}
		env.Diagrams = cli.RuntimeDiagrams{Connect: noRuntime}
		env.Serve, env.Open = missing.Run, missing.Run
		return cli.Run(ctx, args, env)
	}
	if exeErr == nil {
		env.Updater = cli.RuntimeUpdater{Updater: updates, Home: home, Spawn: api.Spawner(home), Log: stderr}
	}
	env.Doctor = checkup(engine)
	connect := api.Connector{Home: home, Version: current, Spawn: api.Spawner(home)}.Connect
	env.Explore = cli.Explorer{Records: cli.RuntimeExplorations{Connect: connect}}.Run
	env.Reporter = cli.RuntimeReporter{Connect: connect}
	env.Diagrams = cli.RuntimeDiagrams{Connect: connect}
	env.Status = cli.RuntimeStatus{Connect: connect}
	env.Vault = cli.RuntimeVault{Connect: connect}
	env.Releaser = cli.RuntimeReleaser{Connect: connect}
	env.Bases = cli.RuntimeBases{Connect: connect}
	env.BaseApps = cli.RuntimeBaseApps{Connect: connect}
	env.Setup = cli.RuntimeSetup{Connect: connect}
	env.Projects = cli.RuntimeProjects{Connect: connect}
	env.Tester = cli.RuntimeTester{Connect: connect, Env: os.Environ()}
	if os.Getenv(noRuntimeEnv) == "1" {
		env.Tester = api.LocalTester{Recorder: recorder(home, services, engine), Env: os.Environ()}
	}
	// An agent's sandbox needs the data folder by an absolute path.
	dataDir, absErr := filepath.Abs(home)
	if absErr != nil {
		dataDir = home
	}
	p := runtimeConfig{home: home, dataDir: dataDir, userHome: userHome, version: current, updates: updates, engine: engine}
	env.Serve = func(ctx context.Context) error { return serve(ctx, p, services, stderr) }
	env.Open = cli.RuntimeOpener{
		Connect: connect,
		Browse:  proc.Browser{OS: runtime.GOOS, App: os.Getenv("REDPACT_BROWSER")}.Open,
		Log:     stderr,
	}.Open
	return cli.Run(ctx, args, env)
}

// setupService checks proposed settings and keeps the checks in the data
// folder.
func setupService(home string, services *runner.Services, engine *docker.Finder) setup.Service {
	return setup.Service{
		Worktree: git.CLI{},
		Files:    store.FS{},
		Scanner:  setup.FileScanner{},
		Runner:   testRunner(home, services, engine),
		Checks:   store.New(home),
	}
}

// projectLists sets projects up and keeps their lists in the data folder.
func projectLists(home string, engine *docker.Finder) setup.Lists {
	return setup.Lists{
		Repos:   git.CLI{},
		Files:   store.FS{},
		Compose: docker.Reader{Host: engine.Configured()},
		Store:   store.New(home),
	}
}

// testRunner runs tests; with a data folder, they also get the
// repository's local values, services and workspace containers on engine.
func testRunner(home string, services *runner.Services, engine *docker.Finder) runner.Tester {
	s := runner.Tester{
		Worktree: git.CLI{},
		Files:    store.FS{},
		Executor: proc.Shell{},
		Results:  runner.Reader{},
	}
	if home != "" {
		s.Locals = locals(home)
		s.Key = sync.OnceValue(func() []byte { return store.New(home).ConditionsKey(rand.Reader) })
		s.Services = services
		s.Containers = &runner.Opener{
			Engine:  docker.Docker{Engine: engine.Engine},
			Git:     git.CLI{},
			Scratch: runner.HostScratch{},
			Repo:    git.CLI{},
			Home:    evidence.RepoID(home),
			Uses:    store.New(home).Uses(),
			Lock:    store.New(home).LockSession,
		}
	}
	return s
}

// dockerFinder looks for Docker the way the Docker CLI does, unless
// config.json in the data folder names a docker.host. A config.json that
// cannot be read is reported where Docker is asked for.
func dockerFinder(home string) *docker.Finder {
	local, err := store.New(home).Local()
	f := docker.NewFinder(local.DockerHost)
	f.Err = err
	return f
}

// checkup is what `redpact doctor` runs.
func checkup(finder *docker.Finder) setup.DoctorService {
	return setup.DoctorService{System: proc.System{}, Settings: testRunner("", nil, nil), Docker: finder, OS: runtime.GOOS}
}

// sessionServices lists, starts and stops the services worktrees' sessions
// keep; runs says which runs are queued or running.
func sessionServices(home string, services *runner.Services, engine *docker.Finder, runs runner.Runs) runner.SessionServices {
	return runner.SessionServices{
		Engine:   docker.Docker{Engine: engine.Engine},
		Home:     evidence.RepoID(home),
		Services: services,
		Uses:     store.New(home).Uses(),
		TryLock:  store.New(home).TryLockSession,
		Runs:     runs,
	}
}

// newServices starts the services tests name with uses.
func newServices(home string, engine *docker.Finder) *runner.Services {
	return &runner.Services{
		Lists:   store.New(home),
		Git:     git.CLI{},
		Files:   store.FS{},
		Compose: docker.Reader{Host: engine.Configured()},
		Containers: docker.Docker{
			Engine:      engine.Engine,
			SnapshotDir: store.New(home).SnapshotDir(),
			LockBuilder: store.New(home).LockSession,
		},
		Shell:   proc.Shell{},
		Network: runner.PortChecker{},
		Locks:   store.FS{},
		AppsDir: store.New(home).AppsDir(),
		Labels:  map[string]string{docker.LabelHome: evidence.RepoID(home)},
		BaseDir: store.New(home).BaseDir(),
	}
}

// baseApps keeps repositories' apps running at the tip of their base
// branch, in containers beside the base worktrees.
func baseApps(home string, services *runner.Services, finder *docker.Finder, events evidence.Publisher, log io.Writer) *runner.BaseApps {
	engine := docker.Docker{Engine: finder.Engine}
	return &runner.BaseApps{
		Refs:   runner.NewBaseline(git.CLI{}, nil, store.New(home).BaseDir()),
		Git:    git.CLI{},
		Files:  store.FS{},
		Engine: engine,
		Copy:   runner.CopyInto(git.CLI{}, func(id string) runner.WorkspaceVolume { return engine.Volume(id, config.WorkspaceDir) }),
		Deps:   services,
		Locals: locals(home),
		Wants:  store.New(home).BaseApps(),
		Ports:  store.New(home).BaseAppPorts(),
		HTTP:   runner.PortChecker{},
		Clock:  systemClock{},
		Events: events,
		Home:   evidence.RepoID(home),
		Dir:    store.New(home).BaseDir(),
		Log:    log,
	}
}

// sweeper cleans up the data folder's resources on the engine; runs says
// which runs are queued or running.
func sweeper(home string, engine *docker.Finder, runs runner.Runs, log io.Writer) *runner.Sweeper {
	return &runner.Sweeper{
		Home:     evidence.RepoID(home),
		Engine:   docker.Docker{Engine: engine.Engine},
		Runs:     runs,
		Uses:     store.New(home).Uses(),
		Paths:    store.FS{},
		Worktree: git.CLI{},
		Now:      systemClock{}.Now,
		TryLock:  store.New(home).TryLockSession,
		Merged:   report.MergeCheck{Files: report.Files{Dir: home}, Git: git.CLI{}}.Merged,
		Log:      log,
	}
}

func locals(home string) setup.VaultService {
	return setup.VaultService{Repos: git.CLI{}, Store: store.New(home)}
}

// recorder runs tests in this process and records them in the data folder.
// Only recorded runs read what changed since the base: checks that merely
// plan a run need not pay for it.
func recorder(home string, services *runner.Services, engine *docker.Finder) runner.Recorder {
	tests := testRunner(home, services, engine)
	tests.Changes = git.CLI{}
	return runner.Recorder{
		Runner:   tests,
		Worktree: git.CLI{},
		Store:    store.New(home),
		Clock:    systemClock{},
		Random:   rand.Reader,
		// Base worktrees are a cache: they can be made again.
		Base: runner.NewBaseline(git.CLI{}, testRunner(home, services, engine), store.New(home).BaseDir()),
	}
}
