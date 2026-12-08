// Command redpact runs tests for agent worktrees against real dependencies,
// records evidence and reports merge verdicts.
package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/cli"
	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/proc"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/setup"
	"github.com/wo658/redpact/internal/store"
	"github.com/wo658/redpact/skills"
)

// version is set at release time with -ldflags "-X main.version=...".
var version = devVersion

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
	// A missing home only matters to user-scope skill installs, which report it.
	userHome, _ := os.UserHomeDir()
	tests := testRunner("", nil)
	env := cli.Env{
		Dir:       dir,
		Stdout:    stdout,
		Stderr:    stderr,
		Version:   currentVersion(),
		Home:      userHome,
		Skills:    skills.FS(),
		Settings:  tests,
		Installer: setup.ConnectorService{Worktree: git.CLI{}, Files: store.FS{}},
		Connector: setup.ProjectService{
			Worktree: git.CLI{},
			Files:    store.FS{},
			Skill:    setup.ConnectorService{Worktree: git.CLI{}, Files: store.FS{}},
		},
		ReadFile: os.ReadFile,
		Environ:  os.Environ(),
		Doctor:   checkup(docker.NewFinder("")),
		ReadSecret: func(prompt string) (string, error) {
			return cli.ReadSecret(os.Stdin, stderr, prompt)
		},
		Updater: updater(),
	}
	// Only the commands that record or reach the runtime need the data
	// folder, so status, guide and skills still work without one.
	home, err := store.Home()
	machineHome := home
	if err != nil {
		// Without a data folder only the repository's settings and
		// instructions apply.
		machineHome = ""
	}
	// One per process, so every run in it shares the build locks.
	var services *runner.Services
	if err == nil {
		services = newServices(home)
	}
	env.ReportStyle = report.Preferences{Home: machineHome, Settings: tests.Settings}.Style
	env.Instructions = agent.Instructions{Home: machineHome, Worktree: git.CLI{}}.ForGuide
	env.Setup = setupService(home, err, services)
	env.Projects = projectLists(home, err)
	if err != nil {
		missing := cli.Unavailable{Err: err}
		env.Tester, env.Vault = missing, missing
		env.Serve, env.Open = missing.Run, missing.Run
		return cli.Run(ctx, args, env)
	}
	if svc, ok := updateService(); ok {
		env.Updater = runtimeUpdater{UpdateService: svc, home: home, log: stderr}
	}
	env.Explore = explore(home)
	env.Doctor = checkup(dockerFinder(home))
	connect := runtimeConnector(home).Connect
	env.Reporter = cli.RuntimeReporter{Connect: connect}
	env.Diagrams = cli.RuntimeDiagrams{Connect: connect}
	portHost, _ := dockerEnv().Published()
	env.SessionServices = runner.SessionServices{Engine: docker.Docker{}, Home: evidence.RepoID(home), PortHost: portHost}.List
	env.Reports = cli.StoredReports{Files: report.Files{Dir: home}}
	env.Vault = locals(home)
	// Outside the runtime only the records say which runs are under way.
	records := store.New(home)
	env.Releaser = sweeper(home, runner.RecordedRuns{Runs: records.ListRuns, Load: records.LoadRun}, stderr)
	env.Tester = cli.RuntimeTester{Connect: connect, Runner: testRunner("", nil), Env: os.Environ()}
	if os.Getenv(noRuntimeEnv) == "1" {
		env.Tester = cli.LocalTester{Recorder: recorder(home, services), Env: os.Environ()}
	}
	// An agent's sandbox needs the data folder by an absolute path.
	dataDir, absErr := filepath.Abs(home)
	if absErr != nil {
		dataDir = home
	}
	p := paths{home: home, dataDir: dataDir, userHome: userHome}
	env.Serve = func(ctx context.Context) error { return serve(ctx, p, services, stderr) }
	env.Open = func(ctx context.Context) error { return open(ctx, home, stderr) }
	return cli.Run(ctx, args, env)
}

// updater follows the newest release. REDPACT_DOWNLOAD_URL, which
// install.sh also reads, points it at a mirror.
func updater() cli.Updater {
	svc, ok := updateService()
	if !ok {
		return nil
	}
	return svc
}

// runtimeUpdater restarts a running runtime on the new binary right after
// `redpact update`, so the dashboard does not keep the old build until a
// later command reaches the runtime.
type runtimeUpdater struct {
	setup.UpdateService
	home string
	log  io.Writer
}

func (u runtimeUpdater) Apply(ctx context.Context) (setup.Status, error) {
	st, err := u.UpdateService.Apply(ctx)
	if err != nil || !st.Updated {
		return st, err
	}
	if _, err := api.ReadInfo(u.home); err != nil {
		// No runtime: the next command starts the new one.
		return st, nil
	}
	c := api.Connector{Home: u.home, Version: st.Latest, Spawn: api.Spawner(u.home)}
	if _, err := c.Connect(ctx); err != nil {
		fmt.Fprintf(u.log, "redpact: the runtime was not restarted: %v\n", err)
		return st, nil
	}
	fmt.Fprintf(u.log, "redpact: the runtime now runs %s\n", st.Latest)
	return st, nil
}

func updateService() (setup.UpdateService, bool) {
	exe, err := os.Executable()
	if err != nil {
		return setup.UpdateService{}, false
	}
	base := os.Getenv("REDPACT_DOWNLOAD_URL")
	if base == "" {
		base = setup.LatestURL
	}
	return setup.UpdateService{
		Current:    currentVersion(),
		FromSource: version == devVersion,
		Source: setup.Channel{
			BaseURL: base,
			OS:      runtime.GOOS,
			Arch:    runtime.GOARCH,
			Client:  &http.Client{Timeout: 5 * time.Minute},
		},
		Binary: setup.Executable{Path: exe},
	}, true
}

// setupService checks proposed settings and keeps the checks in the data
// folder; without one, scan still works and check and apply report why not.
func setupService(home string, homeErr error, services *runner.Services) setup.Service {
	var checks setup.Checks = store.Unavailable{Err: homeErr}
	tests := testRunner("", nil)
	if homeErr == nil {
		checks = store.New(home)
		tests = testRunner(home, services)
	}
	return setup.Service{
		Worktree: git.CLI{},
		Files:    store.FS{},
		Scanner:  setup.FileScanner{},
		Runner:   tests,
		Checks:   checks,
		Clock:    systemClock{},
	}
}

// projectLists sets projects up and keeps their lists in the data folder;
// without one, scan still works and the rest report why not.
func projectLists(home string, homeErr error) setup.Lists {
	var lists setup.ListStore = store.Unavailable{Err: homeErr}
	if homeErr == nil {
		lists = store.New(home)
	}
	return setup.Lists{
		Repos:   git.CLI{},
		Files:   store.FS{},
		Compose: docker.Reader{},
		Store:   lists,
		Clock:   systemClock{},
	}
}

// testRunner runs tests; with a data folder, they also get the
// repository's local values, services and workspace containers.
func testRunner(home string, services *runner.Services) runner.Service {
	s := runner.Service{
		Worktree: git.CLI{},
		Files:    store.FS{},
		Executor: proc.Shell{},
		Results:  runner.Reader{},
	}
	if home != "" {
		s.Locals = locals(home)
		s.Services = services
		s.Containers = &runner.Opener{
			Engine:  docker.Docker{},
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
	return setup.DoctorService{System: proc.System{}, Settings: testRunner("", nil), Docker: finder, OS: runtime.GOOS}
}

// dockerEnv is the engine DOCKER_HOST names, empty for a local socket;
// where published ports are reached follows it.
func dockerEnv() docker.Host {
	return docker.Host{Addr: os.Getenv("DOCKER_HOST")}
}

// newServices starts the services tests name with uses.
func newServices(home string) *runner.Services {
	host, publish := dockerEnv().Published()
	return &runner.Services{
		Lists:   store.New(home),
		Git:     git.CLI{},
		Files:   store.FS{},
		Compose: docker.Reader{},
		Containers: docker.Docker{
			PublishIP:   publish,
			SnapshotDir: store.New(home).SnapshotDir(),
			LockBuilder: store.New(home).LockSession,
		},
		Shell:    proc.Shell{},
		Network:  runner.PortChecker{},
		Locks:    store.FS{},
		AppsDir:  store.New(home).AppsDir(),
		Labels:   map[string]string{docker.LabelHome: evidence.RepoID(home)},
		PortHost: host,
		BaseDir:  store.New(home).BaseDir(),
	}
}

// sweeper cleans up the data folder's resources on the engine; runs says
// which runs are queued or running.
func sweeper(home string, runs runner.Runs, log io.Writer) *runner.Sweeper {
	return &runner.Sweeper{
		Home:     evidence.RepoID(home),
		Engine:   docker.Docker{},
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
func recorder(home string, services *runner.Services) runner.Recorder {
	tests := testRunner(home, services)
	tests.Changes = git.CLI{}
	return runner.Recorder{
		Runner:   tests,
		Worktree: git.CLI{},
		Store:    store.New(home),
		Clock:    systemClock{},
		Random:   rand.Reader,
		// Base worktrees are a cache: they can be made again.
		Base: runner.NewBaseline(git.CLI{}, testRunner(home, services), store.New(home).BaseDir()),
	}
}

func runtimeConnector(home string) api.Connector {
	return api.Connector{Home: home, Version: currentVersion(), Spawn: api.Spawner(home)}
}

// open signs the browser in to the runtime's web UI.
func open(ctx context.Context, home string, stderr io.Writer) error {
	client, err := runtimeConnector(home).Connect(ctx)
	if err != nil {
		return err
	}
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	link, err := client.OpenURL(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(stderr, "redpact: opening http://%s/\n", client.Addr)
	if browser := os.Getenv("REDPACT_BROWSER"); runtime.GOOS == "darwin" && browser != "" {
		return exec.CommandContext(ctx, opener, "-a", browser, link).Run()
	}
	return exec.CommandContext(ctx, opener, link).Run()
}
