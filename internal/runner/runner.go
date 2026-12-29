// Package runner runs a worktree's declared tests and decides the verdict.
//
// Tester runs the tests and reads their per-case results (JUnit XML,
// `go test -json`, Vitest). Recorder makes a run a record: IDs, times,
// source state and logs. Baseline runs failed commands again on the base
// branch so a new failure can be told from an old one, and Scheduler runs
// requests in the background, one per worktree at a time. Services starts
// what a test names with uses, Opener and the sync keep a worktree's
// workspace container and volume, Sweeper removes what runs leave on the
// engine, and PortChecker checks that a service accepts connections.
package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
)

// Worktree finds the worktree that contains a folder.
type Worktree interface {
	Root(ctx context.Context, dir string) (string, error)
	// Repo returns the main worktree of the repository dir is in.
	Repo(ctx context.Context, dir string) (string, error)
}

// Changes finds the commit where a worktree's branch left its base and the
// files changed since then. An empty base means there is none.
type Changes interface {
	Changes(ctx context.Context, root string) (base string, files []string, err error)
}

// Files reads files.
type Files interface {
	ReadFile(path string) ([]byte, error)
}

// Executor runs a command line in a folder and returns its exit code. A nil
// env inherits the executor's own environment.
type Executor interface {
	Run(ctx context.Context, dir, line string, env []string, out io.Writer) (int, error)
}

// Observer receives progress while tests run. Slices passed to TestOutput
// are only valid during the call.
type Observer interface {
	TestStarted(name, command string)
	TestOutput(name string, p []byte)
	TestFinished(run TestRun)
}

// Locals gives the values this machine keeps for the repository of a
// worktree.
type Locals interface {
	Values(ctx context.Context, root string) (map[string]string, error)
}

// ServiceStarter starts the services a test names with uses and returns what they
// export, with a function that stops them.
type ServiceStarter interface {
	Start(ctx context.Context, req ServiceRequest) (Started, func(), error)
	// Describe says what the services a test in the worktree at root gets
	// for uses are. Most of that is kept outside the worktree's code, so it
	// changes without a commit. It can hold secrets: only digest it.
	Describe(ctx context.Context, root string, uses []string) (string, error)
}

// Containers opens the container a run's tests run in when the worktree's
// settings have a workspace.
type Containers interface {
	Open(ctx context.Context, root string, ws config.Workspace, o OpenOptions, out io.Writer) (Session, error)
}

// OpenOptions says how to open a workspace container.
type OpenOptions struct {
	// Fresh starts from a new workspace volume, as a full run does.
	Fresh bool
	// Run is the run's ID, empty when unknown.
	Run string
}

// Session is a run's workspace container, open until Close.
type Session interface {
	// Run runs a command line in dir, relative to the worktree root, and
	// returns its exit code.
	Run(ctx context.Context, dir, line string, env []string, out io.Writer) (int, error)
	// Collect copies the files under dir that match glob into the host
	// folder into, keeping their paths relative to dir and their times.
	Collect(ctx context.Context, dir, glob, into string) error
	// Scratch returns an empty host folder for one test, removed by Close.
	Scratch(name string) string
	Network() string
	Close()
}

// RunIDer is an Observer that knows the ID of the run it records.
type RunIDer interface {
	RunID() string
}

// Results reads a test's per-case results. Start is called
// before the command runs, in the folder it runs in; the function it
// returns reads the results after the command, from files or from output,
// which is what the command printed.
type Results interface {
	Start(dir, ranIn string, spec config.Results) func(output []byte) ([]evidence.Case, error)
}

// Tester runs tests. Every field is required but Changes, Locals,
// Services, Results and Containers: without Changes every change run becomes a full
// run, without Services a test with uses cannot run, and without Results
// no test has cases.
type Tester struct {
	Worktree Worktree
	Files    Files
	Executor Executor
	Changes  Changes
	// Locals, when set, adds the repository's local values to every test
	// and hides them in its output.
	Locals   Locals
	Services ServiceStarter
	Results  Results
	// Key gives the key of the digests of tests' conditions. They cover local
	// values, which could be guessed from a digest anyone can compute. It is
	// asked for only when a test runs; nil digests without a key.
	Key func() []byte
	// Containers runs the tests of a worktree whose settings have a
	// workspace in a container; without it those tests cannot run.
	Containers Containers
}

// Request asks to run tests in the worktree that contains Dir.
type Request struct {
	Dir   string
	Names []string
	// Scope is what to run when no names are given; zero means full.
	Scope config.Scope
	// FullRunSettings, when set, gives the settings digest of the last full
	// run of the worktree at root, "" when none is known. A change run after
	// the settings changed becomes a full run.
	FullRunSettings func(root string) string
}

// Status is how one test command ended. Its exit code decides between
// Passed and Failed; the log says why.
type Status string

const (
	Passed Status = "passed"
	Failed Status = "failed"
	// RunnerFailed means the command did not run to its end: it could not
	// start, the shell could not run it (exit 126 or 127), it timed out or
	// was canceled, so its exit code says nothing about the code under test.
	RunnerFailed Status = "runner_failed"
)

// TestRun is the outcome of one test command.
type TestRun struct {
	Name    string
	Mode    config.Mode
	Command string
	// Narrowed is true when Command is the test's change command.
	Narrowed bool
	ExitCode int
	Status   Status
	// Conditions is a digest of what decides the result besides the code and
	// the command; see evidence.Test.
	Conditions string
	// Detail explains a RunnerFailed status.
	Detail string
	// Cases are the cases the test's results name, failed ones with where
	// their output is in the log. They refine Status, never change it.
	Cases []evidence.Case
	// CasesRead is true when the results were read, even if they name no
	// case; only then can cases be compared.
	CasesRead bool
	// ResultsNote says why the results could not be read.
	ResultsNote string
}

// Code identifies why a request could not run.
type Code string

const (
	NoWorktree Code = "no_worktree"
	// GitMissing means git is not on PATH or will not run, so no worktree
	// can be found; it is an environment problem.
	GitMissing      Code = "git_missing"
	NotSetup        Code = "not_setup"
	SettingsInvalid Code = "settings_invalid"
	NoTestsMatched  Code = "no_tests_matched"
	NotSupported    Code = "not_supported"
)

// Error is a request that could not run.
type Error struct {
	Code Code
	Err  error
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Err.Error() }

func (e *Error) Unwrap() error { return e.Err }

// Plan is what a request would run.
type Plan struct {
	Root  string
	Tests []config.Def
	// Workspace is the container the tests run in; nil is the host.
	Workspace *config.Workspace
	// Settings is the digest of the settings the plan was read from.
	Settings string
	Warnings []string
	// Scope is what the run covers, after any escalation.
	Scope     config.Scope
	Escalated config.Escalation
	Skipped   []config.Skip
	// MergeBase is the merge base's commit and Changed the files changed since,
	// as commands see them through Vars.
	MergeBase string
	Changed   []string
}

// Pick is a test a queued run kept, as Resume finds it again.
type Pick struct {
	Name     string
	Narrowed bool
}

// Resume plans exactly the tests a queued run picked, so the run executes
// what was queued even if the changes moved since.
func (s Tester) Resume(ctx context.Context, dir string, picks []Pick) (Plan, error) {
	loaded, err := s.Settings(ctx, dir)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{Root: loaded.Root, Workspace: loaded.Settings.Workspace, Settings: loaded.Digest, Warnings: loaded.Warnings, Tests: []config.Def{}}
	for _, p := range picks {
		def, ok := loaded.Settings.Tests[p.Name]
		switch {
		case !ok:
			return Plan{}, &Error{Code: NoTestsMatched, Err: fmt.Errorf("%w: test %q is no longer in the settings", config.ErrNoMatch, p.Name)}
		case p.Narrowed && def.ChangeCommand == "":
			return Plan{}, &Error{Code: NoTestsMatched, Err: fmt.Errorf("%w: test %q no longer has a change command", config.ErrNoMatch, p.Name)}
		case p.Narrowed:
			def.Command, def.Narrowed = def.ChangeCommand, true
		}
		plan.Tests = append(plan.Tests, def)
	}
	if err := runnable(plan.Tests); err != nil {
		return Plan{}, err
	}
	plan.MergeBase, plan.Changed, err = s.changes(ctx, plan.Root)
	if err != nil {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("cannot read what changed since the base: %v", err))
	}
	return plan, nil
}

// Vars are the variables every test command gets.
func Vars(sc config.Scope, base, changedFiles string) map[string]string {
	return map[string]string{
		"REDPACT_SCOPE":         string(sc),
		"REDPACT_BASE":          base,
		"REDPACT_CHANGED_FILES": changedFiles,
	}
}

// Check loads the settings through Settings and selects the tests without
// running them, refusing selections that cannot run yet.
func (s Tester) Check(ctx context.Context, req Request) (Plan, error) {
	loaded, err := s.Settings(ctx, req.Dir)
	if err != nil {
		return Plan{}, err
	}
	root, settings := loaded.Root, loaded.Settings
	plan := Plan{Root: root, Workspace: settings.Workspace, Settings: loaded.Digest, Warnings: loaded.Warnings}
	plan.MergeBase, plan.Changed, err = s.changes(ctx, root)
	if err != nil {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("cannot read what changed since the base, so every default test runs: %v", err))
	}
	asked := req.Scope
	if asked == "" {
		asked = config.ScopeFull
	}
	changes := config.Changes{Base: plan.MergeBase, Files: plan.Changed}
	if req.FullRunSettings != nil {
		last := req.FullRunSettings(root)
		changes.Settings = last != "" && last != loaded.Digest
	}
	sel, err := config.Select(settings.Tests, settings.Default, req.Names, asked, changes)
	if err != nil {
		return Plan{}, &Error{Code: NoTestsMatched, Err: err}
	}
	if err := runnable(sel.Tests); err != nil {
		return Plan{}, err
	}
	plan.Tests, plan.Scope, plan.Escalated, plan.Skipped = sel.Tests, sel.Scope, sel.Escalated, sel.Skipped
	return plan, nil
}

// changes asks the Changes port, if any, what the worktree changed.
func (s Tester) changes(ctx context.Context, root string) (string, []string, error) {
	if s.Changes == nil {
		return "", nil, nil
	}
	base, files, err := s.Changes.Changes(ctx, root)
	if err != nil {
		return "", nil, err
	}
	return base, files, nil
}

func runnable(defs []config.Def) error {
	for _, def := range defs {
		if def.Mode == config.ModeOutOfProcess {
			return &Error{Code: NotSupported, Err: fmt.Errorf("test %q is out-of-process; starting the app is not supported yet", def.Name)}
		}
	}
	return nil
}

// RunIn runs test definitions in root one after another, whether or not they
// come from the worktree's settings file. ws is the workspace whose container
// they run in; nil runs on the host. It is never read from disk here: settings
// that changed or broke since the run was planned must not move it to the
// host. env is the caller's environment: each test gets the allowed part of it
// plus its own env settings. vars are set over each test's env, so a project
// cannot replace them. A nil env inherits the executor's unchanged and gets no
// vars. obs receives the progress.
func (s Tester) RunIn(ctx context.Context, root string, defs []config.Def, ws *config.Workspace, env []string, vars map[string]string, obs Observer) []TestRun {
	locals, localsErr := s.locals(ctx, root)
	in := s.container(ctx, root, ws, vars, obs)
	defer in.close()
	runs := make([]TestRun, 0, len(defs))
	for _, def := range defs {
		obs.TestStarted(def.Name, def.Command)
		var run TestRun
		if localsErr != nil {
			run = TestRun{Name: def.Name, Mode: def.Mode, Command: def.Command, Status: RunnerFailed,
				Detail: fmt.Sprintf("cannot read this repository's local values: %v", localsErr)}
		} else {
			// Taken before the run, from the same values the command gets.
			conditions := s.conditions(ctx, root, def, ws != nil, ws, env, locals)
			run = s.run(ctx, root, def, env, locals, vars, obs, in)
			run.Conditions = conditions
		}
		obs.TestFinished(run)
		runs = append(runs, run)
	}
	return runs
}

func (s Tester) locals(ctx context.Context, root string) (map[string]string, error) {
	if s.Locals == nil {
		return nil, nil
	}
	return s.Locals.Values(ctx, root)
}

func (s Tester) run(ctx context.Context, root string, def config.Def, env []string, locals, vars map[string]string, obs Observer, in *container) TestRun {
	run := TestRun{Name: def.Name, Mode: def.Mode, Command: def.Command, Narrowed: def.Narrowed}
	fail := func(format string, args ...any) TestRun {
		run.Status = RunnerFailed
		run.Detail = fmt.Sprintf(format, args...)
		return run
	}

	out := newOutputWriter(obs, def.Name, locals)
	defer out.flush()
	session, err := in.open(out)
	if err != nil {
		return fail("cannot start the workspace container: %v", err)
	}
	var exports map[string]string
	if len(def.Uses) > 0 {
		if s.Services == nil {
			return fail("this Redpact cannot start services, so a test with uses cannot run here")
		}
		if env == nil {
			// Exports only reach an environment the caller passed, and an
			// app needs PATH like the test does.
			return fail("a test with uses needs the caller's environment; run it through `redpact test`")
		}
		req := ServiceRequest{Root: root, Uses: def.Uses, Env: env, Locals: locals, Out: out, Run: in.run}
		if session != nil {
			req.Network = session.Network()
			req.Keep = in.keep
		}
		got, stop, err := s.Services.Start(ctx, req)
		if err != nil {
			return fail("cannot start the services this test uses: %v", err)
		}
		defer stop()
		exports = got.Env
	}
	// A nil env inherits the executor's, so local values only join an
	// environment the caller passed. The test's own env
	// settings come after what its services export, so it can override
	// them.
	switch {
	case session != nil:
		// The host's PATH and tool folders mean nothing in the container.
		env = evidence.PickEnv(env, def.Env.Passthrough)
	case env != nil:
		env = evidence.FilterEnv(env, def.Env.Passthrough)
	}
	if env != nil {
		env = evidence.ApplyEnv(env, locals)
		env = evidence.ApplyEnv(env, exports)
		env = evidence.ApplyEnv(env, def.Env.Set)
		env = evidence.ApplyEnv(env, vars)
	}
	timeout := def.Timeout
	if timeout <= 0 {
		timeout = config.DefaultTimeout
	}
	cmdCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	dir := filepath.Join(root, def.Dir)
	var read func([]byte) ([]evidence.Case, error)
	var captured *capture
	var cmdOut io.Writer = out
	resultsDir, ranIn := dir, dir
	if session != nil {
		ranIn = path.Join(config.WorkspaceDir, filepath.ToSlash(def.Dir))
		if def.Results != nil && def.Results.Path != "" {
			resultsDir = session.Scratch(def.Name)
		}
	}
	if def.Results != nil && s.Results != nil {
		read = s.Results.Start(resultsDir, ranIn, *def.Results)
		if def.Results.Path == "" {
			captured = &capture{}
			cmdOut = io.MultiWriter(out, captured)
		}
	}
	var code int
	if session != nil {
		code, err = session.Run(cmdCtx, def.Dir, def.Command, env, cmdOut)
	} else {
		code, err = s.Executor.Run(cmdCtx, dir, def.Command, env, cmdOut)
	}
	out.flush()
	run.ExitCode = code
	switch {
	case ctx.Err() != nil:
		return fail("canceled; the command and its child processes were stopped")
	case cmdCtx.Err() != nil:
		return fail("timed out after %s; the command and its child processes were stopped", timeout)
	case err != nil:
		return fail("cannot start the command: %v", err)
	case code == 126:
		return fail("the shell could not run the command (exit 126): a program it calls is not executable; `redpact doctor` lists what is missing")
	case code == 127:
		return fail("the shell could not run the command (exit 127): a program it calls is not installed; `redpact doctor` lists what is missing")
	case code != 0:
		run.Status = Failed
	default:
		run.Status = Passed
	}
	if read != nil && resultsDir != dir {
		if err := session.Collect(ctx, def.Dir, def.Results.Path, resultsDir); err != nil {
			run.ResultsNote = "cannot copy the results out of the workspace container: " + err.Error()
			read = nil
		}
	}
	if read != nil {
		readResults(&run, read, captured, out)
	}
	return run
}

// container opens a run's workspace container once, for its first test,
// when the worktree's settings have a workspace.
type container struct {
	open  func(out io.Writer) (Session, error)
	close func()
	run   string
	keep  bool
}

func (s Tester) container(ctx context.Context, root string, ws *config.Workspace, vars map[string]string, obs Observer) *container {
	c := &container{open: func(io.Writer) (Session, error) { return nil, nil }, close: func() {}}
	if r, ok := obs.(RunIDer); ok {
		c.run = r.RunID()
	}
	if ws == nil {
		return c
	}
	c.keep = ws.Keep != config.KeepRun
	if s.Containers == nil {
		c.open = func(io.Writer) (Session, error) {
			return nil, errors.New("this Redpact cannot run tests in containers")
		}
		return c
	}
	var session Session
	var err error
	opened := false
	c.open = func(out io.Writer) (Session, error) {
		if !opened {
			opened = true
			o := OpenOptions{Fresh: vars["REDPACT_SCOPE"] == string(config.ScopeFull), Run: c.run}
			session, err = s.Containers.Open(ctx, root, *ws, o, out)
		}
		return session, err
	}
	c.close = func() {
		if session != nil {
			session.Close()
		}
	}
	return c
}

// Workspace returns the workspace named by the settings at root, a worktree of
// repo, as ReadSettings finds them; nil when they have none or there is no
// settings file. Settings that cannot be read
// are an error, since they do not say the tests run on the host.
func (s Tester) Workspace(root, repo string) (*config.Workspace, error) {
	data, _, err := ReadSettings(s.Files, root, inRepo(repo))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	settings, _, err := config.Parse(data)
	if err != nil {
		return nil, err
	}
	return settings.Workspace, nil
}

// maxOutput bounds the output kept for results read from it.
const maxOutput = 64 << 20

// capture keeps a command's output for its results, up to maxOutput.
type capture struct {
	buf  bytes.Buffer
	full bool
}

func (c *capture) Write(p []byte) (int, error) {
	if c.buf.Len()+len(p) > maxOutput {
		c.full = true
		return len(p), nil
	}
	c.buf.Write(p)
	return len(p), nil
}

// readResults gives a command that ran to its end its cases and writes the
// failed ones' output into its log. Results that cannot be read leave a
// note; the exit code has decided the run either way.
func readResults(run *TestRun, read func([]byte) ([]evidence.Case, error), captured *capture, out *outputWriter) {
	var output []byte
	if captured != nil {
		if captured.full {
			run.ResultsNote = fmt.Sprintf("cannot read the results: the output is larger than %d MiB", maxOutput>>20)
			return
		}
		output = captured.buf.Bytes()
	}
	cases, err := read(output)
	if err != nil {
		run.ResultsNote = "cannot read the results: " + err.Error()
	}
	if err != nil && len(cases) == 0 {
		return
	}
	run.CasesRead = err == nil
	run.Cases = out.section(cases)
}

// outputWriter forwards a command's output to the observer with local
// values hidden. The services a test uses write to it while the command
// runs, so it is safe for concurrent use.
type outputWriter struct {
	mu     sync.Mutex
	obs    Observer
	name   string
	values []string
	mask   *evidence.Masker
	// lines counts the line ends passed on; midLine is true when the last
	// line has not ended yet.
	lines   int
	midLine bool
}

func newOutputWriter(obs Observer, name string, locals map[string]string) *outputWriter {
	values := make([]string, 0, len(locals))
	for _, v := range locals {
		values = append(values, v)
	}
	return &outputWriter{obs: obs, name: name, values: values, mask: evidence.NewMasker(values)}
}

func (w *outputWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.emit(w.mask.Write(p))
	return len(p), nil
}

// flush passes on what the masker held back once the command has ended.
func (w *outputWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.emit(w.mask.Flush())
}

func (w *outputWriter) emit(p []byte) {
	if len(p) == 0 {
		return
	}
	w.lines += bytes.Count(p, []byte{'\n'})
	w.midLine = p[len(p)-1] != '\n'
	w.obs.TestOutput(w.name, p)
}

// maxCaseLines bounds the lines one case adds to the log.
const maxCaseLines = 200

// section writes the failed cases' output after the command's own, each
// under a header line, and returns the cases with local values hidden and
// failed ones pointing at their lines. It holds the lock throughout, so
// output of services still running cannot fall between the lines it counts.
func (w *outputWriter) section(cases []evidence.Case) []evidence.Case {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.emit(w.mask.Flush())
	if w.midLine {
		w.emit([]byte{'\n'})
	}
	failed := 0
	for _, c := range cases {
		if c.Status == evidence.CaseStatusFailed {
			failed++
		}
	}
	out := make([]evidence.Case, len(cases))
	n := 0
	for i, c := range cases {
		c.Message = w.hide(c.Message)
		c.Output = ""
		out[i] = c
		if c.Status != evidence.CaseStatusFailed || n >= evidence.MaxCases {
			continue
		}
		n++
		body := cases[i].Output
		if strings.TrimSpace(body) == "" {
			body = cases[i].Message
		}
		text := fmt.Sprintf("[redpact] failed case %d of %d: %s\n%s", n, failed, title(c), clipLines(body, maxCaseLines))
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		from := w.lines + 1
		w.emit(w.mask.Write([]byte(text)))
		w.emit(w.mask.Flush())
		out[i].Log = &evidence.LineRange{From: from, To: w.lines}
	}
	return out
}

// hide masks local values in a text kept in the run record.
func (w *outputWriter) hide(s string) string {
	m := evidence.NewMasker(w.values)
	return string(append(m.Write([]byte(s)), m.Flush()...))
}

func title(c evidence.Case) string {
	if c.Suite == "" {
		return c.Name
	}
	return c.Suite + " > " + c.Name
}

// clipLines keeps the first n lines of s and says how many it dropped.
func clipLines(s string, n int) string {
	lines := strings.SplitAfter(s, "\n")
	if len(lines) <= n {
		return s
	}
	return strings.Join(lines[:n], "") + fmt.Sprintf("[redpact] %d more lines left out\n", len(lines)-n)
}
