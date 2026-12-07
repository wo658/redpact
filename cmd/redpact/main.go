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

	"github.com/wo658/redpact/internal/app/baseline"
	"github.com/wo658/redpact/internal/app/connector"
	"github.com/wo658/redpact/internal/app/project"
	"github.com/wo658/redpact/internal/app/record"
	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/app/setup"
	"github.com/wo658/redpact/internal/app/update"
	"github.com/wo658/redpact/internal/app/vault"
	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/environ"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/scope"
	"github.com/wo658/redpact/internal/infra/channel"
	"github.com/wo658/redpact/internal/infra/clock"
	"github.com/wo658/redpact/internal/infra/compose"
	"github.com/wo658/redpact/internal/infra/daemon"
	"github.com/wo658/redpact/internal/infra/disk"
	"github.com/wo658/redpact/internal/infra/git"
	"github.com/wo658/redpact/internal/infra/proc"
	"github.com/wo658/redpact/internal/infra/result"
	"github.com/wo658/redpact/internal/infra/store"
	"github.com/wo658/redpact/internal/infra/term"
	"github.com/wo658/redpact/internal/transport/cli"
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
	tests := testRunner("")
	env := cli.Env{
		Dir:       dir,
		Stdout:    stdout,
		Stderr:    stderr,
		Version:   currentVersion(),
		Home:      userHome,
		Skills:    skills.FS(),
		Settings:  tests,
		Installer: connector.Service{Worktree: git.CLI{}, Files: disk.FS{}},
		Connector: project.Service{
			Worktree: git.CLI{},
			Files:    disk.FS{},
			Skill:    connector.Service{Worktree: git.CLI{}, Files: disk.FS{}},
		},
		ReadFile: os.ReadFile,
		Environ:  os.Environ(),
		Doctor:   checkup(""),
		ReadSecret: func(prompt string) (string, error) {
			return term.ReadSecret(os.Stdin, stderr, prompt)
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
	env.ReportStyle = reportStyle(machineHome, func(ctx context.Context, dir string) config.Report {
		// Settings that cannot be read leave the report keys unset.
		loaded, _ := tests.Settings(ctx, dir)
		return loaded.Settings.Report
	})
	env.Instructions = guideInstructions(machineHome)
	env.Setup = setupService(home, err)
	env.Projects = projectLists(home, err)
	if err != nil {
		fail := func(context.Context) error { return err }
		env.Tester = failTester{err: err}
		env.Vault = failVault{err: err}
		env.Serve, env.Open = fail, fail
		return cli.Run(ctx, args, env)
	}
	if svc, ok := updateService(); ok {
		env.Updater = runtimeUpdater{Service: svc, home: home, log: stderr}
	}
	env.Explore = explore(home)
	env.Doctor = checkup(home)
	env.Reporter = remoteReporter{home: home}
	env.Diagrams = remoteDiagrams{home: home}
	env.SessionServices = sessionServices(home)
	env.Reports = storedReports{store: store.New(home)}
	env.Vault = locals(home)
	// Outside the runtime only the records say which runs are under way.
	records := store.New(home)
	env.Releaser = sweeper(home, recordedRuns{runs: records.ListRuns, load: records.LoadRun}, stderr)
	env.Tester = remoteTester{home: home, env: os.Environ()}
	if os.Getenv(noRuntimeEnv) == "1" {
		env.Tester = localTester{home: home, env: os.Environ()}
	}
	env.Serve = func(ctx context.Context) error { return serve(ctx, home, stderr) }
	env.Open = func(ctx context.Context) error { return open(ctx, home, stderr) }
	return cli.Run(ctx, args, env)
}

// updater follows the edge build of main. REDPACT_DOWNLOAD_URL, which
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
	update.Service
	home string
	log  io.Writer
}

func (u runtimeUpdater) Apply(ctx context.Context) (update.Status, error) {
	st, err := u.Service.Apply(ctx)
	if err != nil || !st.Updated {
		return st, err
	}
	if _, err := daemon.ReadInfo(u.home); err != nil {
		// No runtime: the next command starts the new one.
		return st, nil
	}
	c := daemon.Connector{Home: u.home, Version: st.Latest, Spawn: daemon.Spawner(u.home)}
	if _, err := c.Connect(ctx); err != nil {
		fmt.Fprintf(u.log, "redpact: the runtime was not restarted: %v\n", err)
		return st, nil
	}
	fmt.Fprintf(u.log, "redpact: the runtime now runs %s\n", st.Latest)
	return st, nil
}

func updateService() (update.Service, bool) {
	exe, err := os.Executable()
	if err != nil {
		return update.Service{}, false
	}
	base := os.Getenv("REDPACT_DOWNLOAD_URL")
	if base == "" {
		base = channel.EdgeURL
	}
	return update.Service{
		Current:    currentVersion(),
		FromSource: version == devVersion,
		Source: channel.Channel{
			BaseURL: base,
			OS:      runtime.GOOS,
			Arch:    runtime.GOARCH,
			Client:  &http.Client{Timeout: 5 * time.Minute},
		},
		Binary: channel.Executable{Path: exe},
	}, true
}

// setupService checks proposed settings and keeps the checks in the data
// folder; without one, scan still works and check and apply report why not.
func setupService(home string, homeErr error) setup.Service {
	var checks setup.Checks = failChecks{err: homeErr}
	tests := testRunner("")
	if homeErr == nil {
		checks = store.New(home)
		tests = testRunner(home)
	}
	return setup.Service{
		Worktree: git.CLI{},
		Files:    disk.FS{},
		Scanner:  disk.FS{},
		Runner:   tests,
		Checks:   checks,
		Clock:    clock.System{},
	}
}

// projectLists sets projects up and keeps their lists in the data folder;
// without one, scan still works and the rest report why not.
func projectLists(home string, homeErr error) project.Lists {
	var lists project.ListStore = failLists{err: homeErr}
	if homeErr == nil {
		lists = store.New(home)
	}
	return project.Lists{
		Repos:   git.CLI{},
		Files:   disk.FS{},
		Compose: compose.Reader{},
		Store:   lists,
		Clock:   clock.System{},
	}
}

// failLists reports why project lists cannot be kept on this machine.
type failLists struct{ err error }

func (f failLists) SaveList(string, []byte) error        { return f.err }
func (f failLists) LoadList(string) ([]byte, error)      { return nil, f.err }
func (f failLists) ListNames() ([]string, error)         { return nil, nil }
func (f failLists) ListPath(string) string               { return "" }
func (f failLists) SaveListCheck(string, []byte) error   { return f.err }
func (f failLists) LoadListCheck(string) ([]byte, error) { return nil, f.err }

// failChecks reports why checks cannot be kept on this machine.
type failChecks struct{ err error }

func (f failChecks) SaveCheck(string, []byte) error   { return f.err }
func (f failChecks) LoadCheck(string) ([]byte, error) { return nil, f.err }

// testRunner runs tests; with a data folder, they also get the
// repository's local values.
func testRunner(home string) runner.Service {
	s := runner.Service{
		Worktree: git.CLI{},
		Files:    disk.FS{},
		Executor: proc.Shell{},
		Results:  result.Reader{},
	}
	if home != "" {
		s.Locals = locals(home)
		s.Services = serviceStarter(home)
		s.Containers = workspaceRunner(home)
	}
	return s
}

func locals(home string) vault.Service {
	return vault.Service{Repos: git.CLI{}, Store: store.New(home)}
}

// failVault reports why local values cannot be kept on this machine.
type failVault struct{ err error }

func (f failVault) Set(context.Context, string, string, string) (string, error) { return "", f.err }

func (f failVault) Unset(context.Context, string, string) (string, bool, error) {
	return "", false, f.err
}

func (f failVault) Names(context.Context, string) (string, []string, error) { return "", nil, f.err }

// recorder runs tests in this process and records them in the data folder.
// Only recorded runs read what changed since the base: checks that merely
// plan a run need not pay for it.
func recorder(home string) record.Service {
	tests := testRunner(home)
	tests.Changes = git.CLI{}
	return record.Service{
		Runner:   tests,
		Worktree: git.CLI{},
		Store:    store.New(home),
		Clock:    clock.System{},
		Random:   rand.Reader,
		// Base worktrees are a cache: they can be made again.
		Base: baseline.New(git.CLI{}, testRunner(home), filepath.Join(home, "state", "base")),
	}
}

func runtimeConnector(home string) daemon.Connector {
	return daemon.Connector{Home: home, Version: currentVersion(), Spawn: daemon.Spawner(home)}
}

// failTester reports why tests cannot be recorded on this machine.
type failTester struct{ err error }

func (f failTester) Test(context.Context, cli.TestRequest) (cli.Tested, error) {
	return cli.Tested{}, f.err
}

// publishFunc adapts a progress callback to record.Publisher.
type publishFunc func(evidence.Event)

func (f publishFunc) Publish(e evidence.Event) { f(e) }

// localTester runs and records tests in this process.
type localTester struct {
	home string
	env  []string
}

func (l localTester) Test(ctx context.Context, req cli.TestRequest) (cli.Tested, error) {
	rec := recorder(l.home)
	if req.Progress != nil {
		rec.Events = publishFunc(req.Progress)
	}
	run, err := rec.Test(ctx, record.Request{Dir: req.Dir, Names: req.Names, Scope: req.Scope, Env: l.env})
	return cli.Tested{Run: run}, err
}

// remoteTester hands the run to the runtime, starting it when needed.
type remoteTester struct {
	home string
	env  []string
}

func (r remoteTester) Test(ctx context.Context, req cli.TestRequest) (cli.Tested, error) {
	// Checking here reports settings problems without a runtime and names
	// the variables the tests may take from this shell. Without the changes
	// port it plans every default test, so passthrough covers any selection.
	plan, err := testRunner("").Check(ctx, runner.Request{Dir: req.Dir, Names: req.Names, Scope: req.Scope})
	if err != nil {
		return cli.Tested{}, err
	}
	var passthrough []string
	for _, def := range plan.Tests {
		passthrough = append(passthrough, def.Env.Passthrough...)
	}
	client, err := runtimeConnector(r.home).Connect(ctx)
	if err != nil {
		return cli.Tested{}, err
	}
	return testInRuntime(ctx, client, req, environ.Filter(r.env, passthrough))
}

// runtimeClient is the part of daemon.Client that runs tests.
type runtimeClient interface {
	Test(ctx context.Context, dir string, names []string, sc scope.Scope, env []string, progress func(evidence.Event)) (evidence.Run, error)
	Link(id string) string
}

func testInRuntime(ctx context.Context, client runtimeClient, req cli.TestRequest, env []string) (cli.Tested, error) {
	run, err := client.Test(ctx, req.Dir, req.Names, req.Scope, env, req.Progress)
	if run.ID == "" {
		return cli.Tested{}, err
	}
	// Once queued, the run is the runtime's: even when waiting for it fails
	// or is interrupted, the CLI can still point at it.
	return cli.Tested{Run: run, Link: client.Link(run.ID)}, err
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
