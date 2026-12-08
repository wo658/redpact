// Package cli is the redpact command line.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/runner"
)

// Exit codes shared with agents.
const (
	ExitPassed = 0
	ExitFailed = 1
	ExitInput  = 2
	ExitEnv    = 3
	// ExitInterrupted is what shells report for a command stopped by Ctrl-C
	// (128 + SIGINT), kept apart from a failed test.
	ExitInterrupted = 130
)

// TestRequest asks for a recorded run of the worktree containing Dir.
type TestRequest struct {
	Dir   string
	Names []string
	// Scope is what to run when no names are given.
	Scope config.Scope
	// Progress receives the run's events as they happen.
	Progress func(evidence.Event)
}

// Tested is a finished run and its web page, if any.
type Tested struct {
	Run  evidence.Run
	Link string
}

// Tester runs tests as a recorded run, in the runtime or in this process.
// Errors with an ErrorCode method, or a *runner.Error, name an error code of
// schema/run.schema.json.
type Tester interface {
	Test(ctx context.Context, req TestRequest) (Tested, error)
}

// Env is what the command line needs from the process that runs it.
type Env struct {
	Explore func(context.Context, string, []string, io.Writer) error
	Dir     string
	Stdout  io.Writer
	Stderr  io.Writer
	Version string
	Tester  Tester
	// Home is the user's home folder, where user-scope skills go.
	Home            string
	Skills          fs.FS
	SessionServices func(context.Context, string) (map[string]map[int]string, error)
	Settings        SettingsReader
	Installer       Installer
	Connector       Connector
	// SetupScanner guesses test commands from build files.
	SetupScanner SetupScanner
	// Setup checks and writes proposed settings.
	Setup Setup
	// ProjectScanner drafts projects' service lists.
	ProjectScanner ProjectScanner
	// Projects checks, keeps and saves projects' service lists.
	Projects Projects
	// Diagrams hands projects' architecture diagrams to the runtime;
	// nil when this machine has no data folder.
	Diagrams Diagrammer
	// ReadFile reads a file the user named on the command line.
	ReadFile func(path string) ([]byte, error)
	// Environ is the process environment, passed to commands Redpact runs
	// in this process.
	Environ []string
	// Serve runs the runtime until it is asked to stop.
	Serve func(ctx context.Context) error
	// Open opens the web UI in a browser.
	Open func(ctx context.Context) error
	// Doctor checks the machine for what Redpact needs.
	Doctor Doctor
	// Reporter reaches work reports through the runtime; nil when this
	// machine has no data folder.
	Reporter Reporter
	// Reports reads stored reports for status; nil shows none.
	Reports ReportReader
	// Releaser removes a worktree's workspace volume; nil
	// when this machine has no data folder.
	Releaser Releaser
	// Vault keeps the local values of each repository.
	Vault Vault
	// Updater installs newer published builds; nil when this build has
	// none to follow.
	Updater Updater
	// ReadSecret reads one value from standard input, asking for it with
	// echo off on a terminal.
	ReadSecret func(prompt string) (string, error)
	// ReportStyle returns how work reports are written for the worktree
	// containing dir, the repository's settings over the machine's;
	// nil means the defaults.
	ReportStyle func(ctx context.Context, dir string) config.Report
	// Instructions returns the person's instructions for the worktree
	// containing dir, as the text the guide ends with; nil
	// adds nothing.
	Instructions func(ctx context.Context, dir string) string
}

// reportStyle is how work reports are written here, defaults filled in.
func (env Env) reportStyle(ctx context.Context) config.Report {
	if env.ReportStyle == nil {
		return config.Report{}.Over(config.Report{})
	}
	return env.ReportStyle(ctx, env.Dir).Over(config.Report{})
}

const usage = `usage: redpact <command>

commands:
  connect          connect this repository: install the agent skill in it
  setup scan       guess test commands from the build files, as JSON
  setup check <file>
                   run every test of proposed settings once and report
  setup apply <file> [--accept-failed] [--replace]
                   write checked settings to .redpact/settings.json
  project scan [<dir>...]
                   read the repositories in dirs and draft a project's
                   service list from their Compose files, as JSON
  project check <file>
                   validate a proposed service list on this machine
  project apply <file> [--replace]
                   keep a checked list on this machine
  project save <name> [--replace]
                   write a kept list to this repository's
                   .redpact/stack.json, to commit
  project diagram <file.html>
                   keep a self-contained HTML page as the architecture
                   diagram of this repository's project
  status           print the worktree's setup, report and next step as JSON
  doctor [--json]  check git, test tools, Docker and agent CLIs, and say
                   how to install what is missing
  test             run the tests the worktree's changes touch and print the
                   verdict as JSON
  explore start <title> | curl [options] URL | finish [--result pass|fail|observed] [--note text]
                   record exploratory HTTP requests in the Tests tab
  test --full      run every default test; only this can make the verdict ready
  test <name>...   run the named tests
  result [--summary <text> | --summary-file <path>]
                   print the worktree's work report as JSON, after
                   submitting your summary of the work when one is given
  release          remove the worktree's containers and workspace volume
  env set <name>   keep a value for this repository's tests on this
                   machine, read from standard input
  env list         print the names of this repository's local values
  env unset <name> remove a local value
  guide [setup|report]
                   print the agent guide for this version, the guide to
                   setting repositories and projects up, or the guide to
                   making a work report's page
  skills install [--target claude|codex] [--scope user|repo]
                   install a skill that tells agents to run redpact guide
  open             open the web UI in a browser
  serve            run the runtime (started for you by test and open)
  update [--check] install the newest build of main, or with --check only
                   say whether there is one
  version          print the version`

// InputError is a command's mistake the caller can fix, such as a wrong
// argument or the wrong folder: it exits 2.
type InputError struct{ Err error }

func (e InputError) Error() string { return e.Err.Error() }
func (e InputError) Unwrap() error { return e.Err }

// Run runs one command and returns the process exit code.
func Run(ctx context.Context, args []string, env Env) int {
	if len(args) == 0 {
		fmt.Fprintln(env.Stderr, usage)
		return ExitInput
	}
	switch args[0] {
	case "explore":
		if env.Explore == nil {
			fmt.Fprintln(env.Stderr, "exploration storage unavailable")
			return ExitEnv
		}
		// stdout carries the response body, so errors stay plain text on
		// stderr; the exit code still tells input problems apart.
		if err := env.Explore(ctx, env.Dir, args[1:], env.Stdout); err != nil {
			fmt.Fprintln(env.Stderr, err)
			if errors.As(err, new(InputError)) {
				return ExitInput
			}
			return ExitFailed
		}
		return ExitPassed
	case "version", "--version":
		fmt.Fprintln(env.Stdout, env.Version)
		return ExitPassed
	case "test":
		return test(ctx, args[1:], env)
	case "result":
		return result(ctx, args[1:], env)
	case "connect":
		return connect(ctx, args[1:], env)
	case "setup":
		return setupCommand(ctx, args[1:], env)
	case "project":
		return projectCommand(ctx, args[1:], env)
	case "doctor":
		return doctor(ctx, args[1:], env)
	case "status":
		return status(ctx, args[1:], env)
	case "guide":
		return guide(ctx, args[1:], env)
	case "skills":
		return skillsCommand(ctx, args[1:], env)
	case "env":
		return envCommand(ctx, args[1:], env)
	case "release":
		return release(ctx, args[1:], env)
	case "update":
		return updateCommand(ctx, args[1:], env)
	case "serve", "open":
		return service(ctx, args, env)
	case "help", "-h", "--help":
		fmt.Fprintln(env.Stdout, usage)
		return ExitPassed
	default:
		fmt.Fprintf(env.Stderr, "redpact: unknown command %q\n%s\n", args[0], usage)
		return ExitInput
	}
}

func test(ctx context.Context, args []string, env Env) int {
	sc := config.Change
	var names []string
	for _, arg := range args {
		switch {
		case arg == "--full":
			sc = config.Full
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(env.Stderr, "redpact test: unknown flag %q\n%s\n", arg, usage)
			return ExitInput
		default:
			names = append(names, arg)
		}
	}
	if sc == config.Full && len(names) > 0 {
		fmt.Fprintf(env.Stderr, "redpact test: --full runs every default test; pass no test names with it\n%s\n", usage)
		return ExitInput
	}
	tested, err := env.Tester.Test(ctx, TestRequest{Dir: env.Dir, Names: names, Scope: sc, Progress: printer(env.Stderr)})
	if err != nil && (ctx.Err() != nil || errors.Is(err, context.Canceled)) {
		writeJSON(env, interruptedOutput(tested))
		return ExitInterrupted
	}
	if err != nil {
		out, code := errorOutput(err)
		writeJSON(env, out)
		return code
	}
	out := runOutput(tested.Run, env.reportStyle(ctx))
	out.Link = tested.Link
	writeJSON(env, out)
	if tested.Run.Status == evidence.Finished && tested.Run.Result == evidence.Passed {
		return ExitPassed
	}
	return ExitFailed
}

func service(ctx context.Context, args []string, env Env) int {
	if len(args) > 1 {
		fmt.Fprintf(env.Stderr, "redpact %s: unexpected argument %q\n%s\n", args[0], args[1], usage)
		return ExitInput
	}
	run := env.Serve
	if args[0] == "open" {
		run = env.Open
	}
	if run == nil {
		fmt.Fprintf(env.Stderr, "redpact %s: not available in this build\n", args[0])
		return ExitEnv
	}
	if err := run(ctx); err != nil {
		fmt.Fprintf(env.Stderr, "redpact %s: %v\n", args[0], err)
		return ExitEnv
	}
	return ExitPassed
}

// output follows schema/test-output.schema.json: the run plus ok, next,
// link or error.
type output struct {
	OK bool `json:"ok"`
	*evidence.Info
	Tests []evidence.Test `json:"tests,omitempty"`
	Error *errorOut       `json:"error,omitempty"`
	Next  string          `json:"next,omitempty"`
	Link  string          `json:"link,omitempty"`
}

type errorOut struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// runOutput reads a finished run into output. A passing full run is the
// moment the agent writes its report, so its next says how.
func runOutput(run evidence.Run, style config.Report) output {
	out := output{OK: true, Info: &run.Info, Tests: run.Tests}
	var runnerFailed, fresh, flaky, uncompared, onBase []string
	for _, t := range run.Tests {
		switch {
		case t.Result == string(runner.RunnerFailed):
			runnerFailed = append(runnerFailed, t.Name)
		case t.Result != string(runner.Failed):
		case t.State == evidence.NewFailure:
			fresh = append(fresh, t.Name)
		case t.State == evidence.FlakyTest:
			flaky = append(flaky, t.Name)
		case t.State == evidence.BrokenOnBase:
			onBase = append(onBase, t.Name)
		default:
			uncompared = append(uncompared, t.Name)
		}
	}
	list := func(names []string) string { return strings.Join(names, ", ") }
	var steps []string
	if len(runnerFailed) > 0 {
		steps = append(steps, fmt.Sprintf("%s did not finish (see detail). Fix that and run `redpact test` again.", list(runnerFailed)))
	}
	if len(fresh) > 0 {
		steps = append(steps, fmt.Sprintf("Fix what failed in %s (see its log on stderr): it passes on the base branch, so this worktree broke it. Then run `redpact test` again.", list(fresh)))
	}
	if len(uncompared) > 0 {
		steps = append(steps, fmt.Sprintf("Fix what failed in %s (see its log on stderr) and run `redpact test` again.", list(uncompared)))
	}
	if len(flaky) > 0 {
		steps = append(steps, fmt.Sprintf("%s failed but has passed on this same code. Run `redpact test` again; if the result keeps changing, tell the user the test is flaky.", list(flaky)))
	}
	if len(onBase) > 0 {
		steps = append(steps, fmt.Sprintf("%s fails on the base branch too, so this worktree did not break it. Tell the user; fix it only if that is your task.", list(onBase)))
	}
	if len(run.Conflicts) > 0 {
		base := "the base branch"
		if run.Base != nil {
			base = run.Base.Branch
		}
		steps = append(steps, fmt.Sprintf("Merging this branch into %s conflicts in %s. Merge %s into this branch, resolve the conflicts, commit and run `redpact test` again.", base, list(run.Conflicts), base))
	}
	if len(steps) == 0 && run.Status == evidence.Finished {
		switch run.Scope {
		case config.Change:
			steps = append(steps, "Only the tests your changes touch ran. Keep working with `redpact test`; when the work is done, run `redpact test --full` before you report it.")
		case config.Named:
			steps = append(steps, "Only the named tests ran. When the work is done, run `redpact test --full` before you report it.")
		case config.Full:
			if run.Result != evidence.Passed {
				break
			}
			// The verdict then stays unverified, so a report would not be
			// ready: the run has to cover the code as it is.
			if slices.Contains(run.Verdict.Reasons, evidence.SourceChanged) {
				steps = append(steps, "Every test passed, but the code changed while they ran, so the result does not cover it. Run `redpact test --full` again without editing meanwhile.")
				break
			}
			steps = append(steps, withStyle("Every test passed. Write the work report to a file and submit it with "+summaryHint+".", style))
		}
	}
	out.Next = strings.Join(steps, " ")
	return out
}

var nextByCode = map[runner.Code]string{
	runner.NoWorktree:      "Run redpact inside a git worktree.",
	runner.GitMissing:      gitMissingNext,
	runner.NotSetup:        "Redpact is not set up here. Tell the user; set it up only if they ask, as `redpact guide setup` describes.",
	runner.SettingsInvalid: "Fix .redpact/settings.json and run `redpact test` again.",
	runner.NoTestsMatched:  "Name a test from .redpact/settings.json, or run `redpact test` without names.",
	runner.NotSupported:    "Run only in-process tests for now.",
}

// envCodes are the error codes of schema/test-output.schema.json that mean
// an environment problem (exit 3); the runner's codes are input problems
// (exit 2).
var envCodes = []string{string(runner.GitMissing), "docker_unavailable", "runtime_mismatch", "internal"}

func errorOutput(err error) (output, int) {
	var rerr *runner.Error
	if errors.As(err, &rerr) {
		return output{
			Error: &errorOut{Code: string(rerr.Code), Message: rerr.Err.Error()},
			Next:  nextByCode[rerr.Code],
		}, exitFor(rerr.Code)
	}
	var coded interface{ ErrorCode() string }
	if errors.As(err, &coded) {
		code := coded.ErrorCode()
		if next, known := nextByCode[runner.Code(code)]; known {
			return output{Error: &errorOut{Code: code, Message: err.Error()}, Next: next}, exitFor(runner.Code(code))
		}
		if !slices.Contains(envCodes, code) {
			code = "internal"
		}
		return output{Error: &errorOut{Code: code, Message: err.Error()}}, ExitEnv
	}
	return output{Error: &errorOut{Code: "internal", Message: err.Error()}}, ExitEnv
}

// exitFor is 3 for a runner code that means an environment problem and 2
// for the rest, which are input problems.
func exitFor(code runner.Code) int {
	if slices.Contains(envCodes, string(code)) {
		return ExitEnv
	}
	return ExitInput
}

// interruptedOutput reports a Ctrl-C while waiting for the runtime. The run
// belongs to the runtime and goes on, so the output says
// where its result will be rather than cancel it.
func interruptedOutput(tested Tested) output {
	if tested.Run.ID == "" || tested.Link == "" {
		return output{
			Error: &errorOut{Code: "interrupted", Message: "interrupted before the runtime confirmed a run"},
			Next:  "If a run had started, it goes on in the runtime: see it with `redpact open`. Otherwise run `redpact test` again.",
		}
	}
	id := tested.Run.ID
	return output{
		Error: &errorOut{Code: "interrupted", Message: "interrupted while waiting for run " + id},
		Next:  fmt.Sprintf("Run %s is still running in the runtime; interrupting redpact test does not cancel it. See its result at %s.", id, tested.Link),
		Link:  tested.Link,
	}
}

func writeJSON(env Env, out output) {
	enc := json.NewEncoder(env.Stdout)
	enc.SetIndent("", "  ")
	// Commands contain shell redirects; keep them readable.
	enc.SetEscapeHTML(false)
	if err := enc.Encode(out); err != nil {
		fmt.Fprintf(env.Stderr, "redpact: cannot write output: %v\n", err)
	}
}

// printer prints progress and command output for a person or agent
// watching the terminal; stdout stays reserved for the JSON result.
func printer(w io.Writer) func(evidence.Event) {
	return func(e evidence.Event) {
		switch e.Type {
		case evidence.TestStarted:
			fmt.Fprintf(w, "redpact: %s: %s\n", e.Test, e.Command)
		case evidence.TestLog:
			_, _ = io.WriteString(w, e.Text)
		case evidence.TestFinished:
			fmt.Fprintf(w, "redpact: %s: %s\n", e.Test, e.Result)
		}
	}
}
