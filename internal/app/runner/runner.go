// Package runner runs a worktree's declared tests and decides the verdict.
package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/environ"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/scope"
	"github.com/wo658/redpact/internal/domain/testdef"
	"github.com/wo658/redpact/internal/domain/verdict"
)

// SettingsPath is where a repository keeps its Redpact settings.
const SettingsPath = scope.SettingsFile

// Worktree finds the worktree that contains a folder.
type Worktree interface {
	Root(ctx context.Context, dir string) (string, error)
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
// worktree (decision 0017).
type Locals interface {
	Values(ctx context.Context, root string) (map[string]string, error)
}

// Services starts the services a test names with uses and returns what they
// export, with a function that stops them (decision 0019).
type Services interface {
	Start(ctx context.Context, req ServiceRequest) (map[string]string, func(), error)
}

// ServiceRequest asks for the services of one test.
type ServiceRequest struct {
	Root string
	Uses []string
	// Env is the caller's environment; Out receives the services' output.
	Env    []string
	Locals map[string]string
	Out    io.Writer
	// Network is the workspace container's network when the test runs in
	// one (decision 0028); Run is the run's ID, empty when unknown.
	Network, Run string
	Keep         bool
}

// Containers opens the container a run's tests run in when the worktree's
// settings have a workspace (decision 0028).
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

// Results reads a test's per-case results (decision 0020). Start is called
// before the command runs, in the folder it runs in; the function it
// returns reads the results after the command, from files or from output,
// which is what the command printed.
type Results interface {
	Start(dir, ranIn string, spec testdef.Results) func(output []byte) ([]evidence.Case, error)
}

// Service runs tests. Every field is required but Changes, Locals,
// Services and Results: without Changes every change run becomes a full
// run, without Services a test with uses cannot run, and without Results
// no test has cases.
type Service struct {
	Worktree Worktree
	Files    Files
	Executor Executor
	Changes  Changes
	// Locals, when set, adds the repository's local values to every test
	// and hides them in its output.
	Locals   Locals
	Services Services
	Results  Results
	// Containers, when set, runs the tests of a worktree whose settings
	// have a workspace in a container; without it they run on the host.
	Containers Containers
}

// Request asks to run tests in the worktree that contains Dir.
type Request struct {
	Dir   string
	Names []string
	// Scope is what to run when no names are given; zero means full.
	Scope scope.Scope
	// Observer receives progress; nil means nobody is watching.
	Observer Observer
	// Env is the caller's environment. Each test gets the allowed part of
	// it plus its own env settings (decision 0003); nil inherits the
	// executor's environment unchanged.
	Env []string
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
	Mode    testdef.Mode
	Command string
	// Narrowed is true when Command is the test's change command.
	Narrowed bool
	ExitCode int
	Status   Status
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

// Outcome is the result of a test request.
type Outcome struct {
	Root     string
	Tests    []TestRun
	Verdict  verdict.Verdict
	Warnings []string
	// Facts led to Verdict; callers that learn more facts decide again.
	Facts verdict.Facts
}

// Code identifies why a request could not run.
type Code string

const (
	NoWorktree Code = "no_worktree"
	// GitMissing means git is not on PATH or will not run, so no worktree
	// can be found; it is an environment problem (decision 0012).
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
	Root     string
	Tests    []testdef.Def
	Warnings []string
	// Scope is what the run covers, after any escalation.
	Scope     scope.Scope
	Escalated scope.Escalation
	Skipped   []scope.Skip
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
func (s Service) Resume(ctx context.Context, dir string, picks []Pick) (Plan, error) {
	loaded, err := s.Settings(ctx, dir)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{Root: loaded.Root, Warnings: loaded.Warnings, Tests: []testdef.Def{}}
	for _, p := range picks {
		def, ok := loaded.Settings.Tests[p.Name]
		switch {
		case !ok:
			return Plan{}, &Error{Code: NoTestsMatched, Err: fmt.Errorf("%w: test %q is no longer in the settings", testdef.ErrNoMatch, p.Name)}
		case p.Narrowed && def.ChangeCommand == "":
			return Plan{}, &Error{Code: NoTestsMatched, Err: fmt.Errorf("%w: test %q no longer has a change command", testdef.ErrNoMatch, p.Name)}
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

// Vars are the variables every test command gets (decision 0016).
func Vars(sc scope.Scope, base, changedFiles string) map[string]string {
	return map[string]string{
		"REDPACT_SCOPE":         string(sc),
		"REDPACT_BASE":          base,
		"REDPACT_CHANGED_FILES": changedFiles,
	}
}

// Check loads the settings through Settings and selects the tests without
// running them, refusing selections that cannot run yet.
func (s Service) Check(ctx context.Context, req Request) (Plan, error) {
	loaded, err := s.Settings(ctx, req.Dir)
	if err != nil {
		return Plan{}, err
	}
	root, settings := loaded.Root, loaded.Settings
	plan := Plan{Root: root, Warnings: loaded.Warnings}
	plan.MergeBase, plan.Changed, err = s.changes(ctx, root)
	if err != nil {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("cannot read what changed since the base, so every default test runs: %v", err))
	}
	asked := req.Scope
	if asked == "" {
		asked = scope.Full
	}
	sel, err := scope.Select(settings.Tests, settings.Default, req.Names, asked, scope.Changes{Base: plan.MergeBase, Files: plan.Changed})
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
func (s Service) changes(ctx context.Context, root string) (string, []string, error) {
	if s.Changes == nil {
		return "", nil, nil
	}
	base, files, err := s.Changes.Changes(ctx, root)
	if err != nil {
		return "", nil, err
	}
	return base, files, nil
}

func runnable(defs []testdef.Def) error {
	for _, def := range defs {
		if def.Mode == testdef.OutOfProcess {
			return &Error{Code: NotSupported, Err: fmt.Errorf("test %q is out-of-process; starting the app is not supported yet", def.Name)}
		}
	}
	return nil
}

// Test runs the selected tests in the worktree that contains req.Dir.
func (s Service) Test(ctx context.Context, req Request) (Outcome, error) {
	plan, err := s.Check(ctx, req)
	if err != nil {
		return Outcome{}, err
	}
	root, defs, warnings := plan.Root, plan.Tests, plan.Warnings

	out := Outcome{Root: root, Warnings: warnings}
	out.Tests = s.Run(ctx, root, defs, req.Env, Vars(plan.Scope, plan.MergeBase, ""), req.Observer)
	out.Facts = FactsOf(out.Tests)
	out.Facts.Partial = plan.Scope != scope.Full
	out.Verdict = verdict.Decide(out.Facts)
	return out, nil
}

// FactsOf counts what the test runs established.
func FactsOf(runs []TestRun) verdict.Facts {
	var facts verdict.Facts
	for _, run := range runs {
		switch run.Status {
		case RunnerFailed:
			facts.NotRun = true
		case Failed:
			// Nothing here compares with the base branch.
			facts.Uncompared++
		}
	}
	return facts
}

// Run runs test definitions in root one after another, the way Test does,
// whether or not they come from the worktree's settings file. env and obs
// are as in Request; vars are set over each test's env, so a project cannot
// replace them. A nil env inherits the executor's and gets no vars.
func (s Service) Run(ctx context.Context, root string, defs []testdef.Def, env []string, vars map[string]string, obs Observer) []TestRun {
	return s.RunIn(ctx, root, defs, s.workspace(root), env, vars, obs)
}

// RunIn is Run in the workspace ws instead of the one the worktree's
// settings on disk name; nil runs on the host.
func (s Service) RunIn(ctx context.Context, root string, defs []testdef.Def, ws *config.Workspace, env []string, vars map[string]string, obs Observer) []TestRun {
	if obs == nil {
		obs = nopObserver{}
	}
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
			run = s.run(ctx, root, def, env, locals, vars, obs, in)
		}
		obs.TestFinished(run)
		runs = append(runs, run)
	}
	return runs
}

func (s Service) locals(ctx context.Context, root string) (map[string]string, error) {
	if s.Locals == nil {
		return nil, nil
	}
	return s.Locals.Values(ctx, root)
}

func (s Service) run(ctx context.Context, root string, def testdef.Def, env []string, locals, vars map[string]string, obs Observer, in *container) TestRun {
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
		exports = got
	}
	// A nil env inherits the executor's, so local values only join an
	// environment the caller passed (decision 0017). The test's own env
	// settings come after what its services export, so it can override
	// them.
	switch {
	case session != nil:
		// The host's PATH and tool folders mean nothing in the container.
		env = environ.Pick(env, def.Env.Passthrough)
	case env != nil:
		env = environ.Filter(env, def.Env.Passthrough)
	}
	if env != nil {
		env = environ.Apply(env, locals)
		env = environ.Apply(env, exports)
		env = environ.Apply(env, def.Env.Set)
		env = environ.Apply(env, vars)
	}
	timeout := def.Timeout
	if timeout <= 0 {
		timeout = testdef.DefaultTimeout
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
// when the worktree's settings have a workspace (decision 0028).
type container struct {
	open  func(out io.Writer) (Session, error)
	close func()
	run   string
	keep  bool
}

func (s Service) container(ctx context.Context, root string, ws *config.Workspace, vars map[string]string, obs Observer) *container {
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
			o := OpenOptions{Fresh: vars["REDPACT_SCOPE"] == string(scope.Full), Run: c.run}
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

// workspace returns the worktree's workspace settings, nil when the tests
// run on the host. Settings that cannot be read leave the tests on the
// host; the run that loaded them has already reported why.
func (s Service) workspace(root string) *config.Workspace {
	if s.Containers == nil || s.Files == nil {
		return nil
	}
	data, err := s.Files.ReadFile(filepath.Join(root, SettingsPath))
	if err != nil {
		return nil
	}
	settings, _, err := config.Parse(data)
	if err != nil {
		return nil
	}
	return settings.Workspace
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

type nopObserver struct{}

func (nopObserver) TestStarted(string, string) {}
func (nopObserver) TestOutput(string, []byte)  {}
func (nopObserver) TestFinished(TestRun)       {}

// outputWriter forwards a command's output to the observer with local
// values hidden. The services a test uses write to it while the command
// runs, so it is safe for concurrent use.
type outputWriter struct {
	mu     sync.Mutex
	obs    Observer
	name   string
	values []string
	mask   *environ.Masker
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
	return &outputWriter{obs: obs, name: name, values: values, mask: environ.NewMasker(values)}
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
		if c.Status == evidence.CaseFailed {
			failed++
		}
	}
	out := make([]evidence.Case, len(cases))
	n := 0
	for i, c := range cases {
		c.Message = w.hide(c.Message)
		c.Output = ""
		out[i] = c
		if c.Status != evidence.CaseFailed || n >= evidence.MaxCases {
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
	m := environ.NewMasker(w.values)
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
