package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/runner"
)

// TestRequest asks to run tests in the worktree holding Dir, as
// `redpact test` does.
type TestRequest struct {
	// Dir is a folder in the worktree; the client turns it into the
	// checkout it asks about, so it never travels.
	Dir   string   `json:"-"`
	Names []string `json:"names,omitempty"`
	// Scope is what to run when no names are given: change or full.
	Scope config.Scope `json:"scope,omitempty"`
}

// TestOutput is the answer to a TestRequest. The runtime writes it and
// `redpact test` prints it as it is: the run plus ok, next, link or
// error.
type TestOutput struct {
	OK bool `json:"ok"`
	*evidence.Info
	Tests []evidence.Test `json:"tests,omitempty"`
	Error *Problem        `json:"error,omitempty"`
	Next  string          `json:"next,omitempty"`
	Link  string          `json:"link,omitempty"`
}

// Passed reports whether the answer is a finished run whose tests passed.
func (o TestOutput) Passed() bool {
	return o.OK && o.Info != nil && o.Status == evidence.StatusFinished && o.Result == evidence.ResultPassed
}

// TestPlan answers which variables the tests a TestRequest selects take
// from the caller's environment, or why they cannot run.
type TestPlan struct {
	// Passthrough names the variables; never null in a plan.
	Passthrough []string `json:"passthrough"`
	// Refused is the whole answer when the tests cannot run.
	Refused *TestOutput `json:"refused,omitempty"`
}

var testNext = map[string]string{
	string(runner.NoWorktree):      "Run redpact inside a git worktree.",
	string(runner.GitMissing):      GitMissingNext,
	string(runner.NotSetup):        "Redpact is not set up here. Tell the user; set it up only if they ask, as `redpact guide setup` describes.",
	string(runner.SettingsInvalid): "Fix .redpact/settings.json and run `redpact test` again.",
	string(runner.NoTestsMatched):  "Name a test from .redpact/settings.json, or run `redpact test` without names.",
	string(runner.NotSupported):    "Run only in-process tests for now.",
}

// TestCodes are the error codes `redpact test` prints; the guide's table
// explains each to agents.
var TestCodes = []string{
	string(runner.NoWorktree), string(runner.GitMissing), string(runner.NotSetup), string(runner.SettingsInvalid),
	string(runner.NoTestsMatched), string(runner.NotSupported), "docker_unavailable", "runtime_mismatch", "internal", "interrupted",
}

// TestAnswer is the answer for a run and its web page. A passing full run
// is the moment the agent writes its report, so its next says how, in
// style.
func TestAnswer(run evidence.Run, link string, style config.Report) TestOutput {
	out := TestOutput{OK: true, Info: &run.Info, Tests: run.Tests, Link: link}
	var runnerFailed, fresh, flaky, uncompared, onBase []string
	for _, t := range run.Tests {
		switch {
		case t.Result == string(runner.RunnerFailed):
			runnerFailed = append(runnerFailed, t.Name)
		case t.Result != string(runner.Failed):
		case t.State == evidence.TestStateNewFailure:
			fresh = append(fresh, t.Name)
		case t.State == evidence.TestStateFlaky:
			flaky = append(flaky, t.Name)
		case t.State == evidence.TestStateBrokenOnBase:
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
	if len(steps) == 0 && run.Status == evidence.StatusFinished {
		steps = append(steps, passedNext(run, style)...)
	}
	out.Next = strings.Join(steps, " ")
	return out
}

// passedNext is what a finished run without failures asks next.
func passedNext(run evidence.Run, style config.Report) []string {
	switch run.Scope {
	case config.ScopeChange:
		return []string{"Only the tests your changes touch ran. Keep working with `redpact test`; when the work is done, run `redpact test --full` before you report it."}
	case config.ScopeNamed:
		return []string{"Only the named tests ran. When the work is done, run `redpact test --full` before you report it."}
	case config.ScopeFull:
		if run.Result != evidence.ResultPassed {
			return nil
		}
		// The verdict then stays unverified, so a report would not be
		// ready: the run has to cover the code as it is.
		if slices.Contains(run.Verdict.Reasons, evidence.ReasonSourceChanged) {
			return []string{"Every test passed, but the code changed while they ran, so the result does not cover it. Run `redpact test --full` again without editing meanwhile."}
		}
		return []string{WithStyle("Every test passed. Write the work report to a file and submit it with "+SummaryHint+".", style)}
	}
	return nil
}

// TestRefusal is the answer for tests that could not run. Its code is one
// of TestCodes: a code outside them is internal.
func TestRefusal(err error) TestOutput {
	code, message := "internal", err.Error()
	var rerr *runner.Error
	var coded interface{ ErrorCode() string }
	switch {
	case errors.As(err, &rerr):
		code, message = string(rerr.Code), rerr.Err.Error()
	case errors.As(err, &coded) && slices.Contains(TestCodes, coded.ErrorCode()):
		code = coded.ErrorCode()
	}
	return TestOutput{Error: &Problem{Code: code, Message: message}, Next: testNext[code]}
}

// Interrupted is the answer for a Ctrl-C while waiting for the runtime.
// The run belongs to the runtime and goes on, so the answer says where its
// result will be rather than cancel it; runID and link are empty when no
// run was confirmed yet.
func Interrupted(runID, link string) TestOutput {
	if runID == "" || link == "" {
		return TestOutput{
			Error: &Problem{Code: "interrupted", Message: "interrupted before the runtime confirmed a run"},
			Next:  "If a run had started, it goes on in the runtime: see it with `redpact open`. Otherwise run `redpact test` again.",
		}
	}
	return TestOutput{
		Error: &Problem{Code: "interrupted", Message: "interrupted while waiting for run " + runID},
		Next:  fmt.Sprintf("Run %s is still running in the runtime; interrupting redpact test does not cancel it. See its result at %s.", runID, link),
		Link:  link,
	}
}

// testStatus is the HTTP status of a refusal with code.
func testStatus(code string) int {
	switch code {
	case string(runner.GitMissing), "docker_unavailable":
		return http.StatusServiceUnavailable
	case "internal":
		return http.StatusInternalServerError
	}
	return http.StatusUnprocessableEntity
}

// planTests checks the settings and names the variables the selected tests
// pass through. Worktrees plans without reading the changes, so a change
// run plans every default test and the names cover whichever the run
// picks.
func (h *handler) planTests(w http.ResponseWriter, r *http.Request) {
	var req TestRequest
	if !decode(w, r, &req) {
		return
	}
	c, ok := h.Checkouts.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "unknown checkout")
		return
	}
	plan, err := h.Worktrees.Check(r.Context(), runner.Request{Dir: c.Path, Names: req.Names, Scope: req.Scope})
	if err != nil {
		refused := TestRefusal(err)
		writeJSON(w, testStatus(refused.Error.Code), TestPlan{Refused: &refused})
		return
	}
	names := []string{}
	for _, def := range plan.Tests {
		for _, name := range def.Env.Passthrough {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	writeJSON(w, http.StatusOK, TestPlan{Passthrough: names})
}

// runRequest creates a run of what `redpact test` names, with the
// variables the CLI sends. Empty, it runs the whole default list.
type runRequest struct {
	Names []string `json:"names,omitempty"`
	// Scope is change or full; names, when given, win.
	Scope config.Scope `json:"scope,omitempty"`
	Env   []string     `json:"env,omitempty"`
}

func (h *handler) createRun(w http.ResponseWriter, r *http.Request) {
	var req runRequest
	// No body at all is an empty request.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	c, ok := h.checkoutAt(w, r)
	if !ok {
		return
	}
	switch req.Scope {
	case "":
		// Clients from before scopes asked for the whole default list.
		req.Scope = config.ScopeFull
	case config.ScopeChange, config.ScopeFull:
	default:
		writeError(w, http.StatusBadRequest, "invalid_request", "scope must be change or full; pass names to run named tests")
		return
	}
	// The run belongs to the runtime, not to this request.
	run, err := h.Runs.Submit(context.WithoutCancel(r.Context()), runner.RecordRequest{Dir: c.Path, Names: req.Names, Scope: req.Scope, Env: req.Env})
	writeRun(w, run, err)
}

// retest runs the checkout's tests again whole with the runtime's
// environment, as the web UI asks; it takes no body.
func (h *handler) retest(w http.ResponseWriter, r *http.Request) {
	c, ok := h.checkoutAt(w, r)
	if !ok {
		return
	}
	run, err := h.Runs.Retest(context.WithoutCancel(r.Context()), c.ID)
	writeRun(w, run, err)
}

// writeRun answers a queued run or why it was not queued.
func writeRun(w http.ResponseWriter, run evidence.Run, err error) {
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, run)
}

// runAnswer is what `redpact test` prints for a run: next in the report
// style of the run's worktree and the run's web page on this runtime.
func (h *handler) runAnswer(w http.ResponseWriter, r *http.Request) {
	run, err := h.Runs.Run(r.PathValue("id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	// Settings that cannot be read leave the machine's style.
	loaded, _ := h.Worktrees.Settings(r.Context(), run.Worktree)
	writeJSON(w, http.StatusOK, TestAnswer(run, h.runLink(run.ID), h.reportStyle(loaded.Settings)))
}

// runLink is a run's web page on this runtime.
func (h *handler) runLink(id string) string {
	return "http://" + h.hosts[0] + "/#/runs/" + url.PathEscape(id)
}

// Test runs tests in the runtime and answers what `redpact test` prints,
// passing the run's events to progress as they happen.
//
// environ is the caller's whole environment, but only the variables the
// selected tests list leave this process: the runtime first answers which
// names those are (the checkout's test plan), so local values and tokens
// in the shell are neither sent nor kept in the runtime's memory for
// nothing. A separate plan call was chosen over a streamed exchange
// because it is one more cheap request on loopback and keeps every
// endpoint a plain request and answer.
//
// The folder is first resolved to its checkout, whose runs collection the
// run is created in.
//
// Canceling ctx stops waiting; a run already queued goes on in the
// runtime, and the answer says where.
func (c Client) Test(ctx context.Context, req TestRequest, environ []string, progress func(evidence.Event)) (TestOutput, error) {
	co, problem, err := c.checkoutOf(ctx, req.Dir)
	if err != nil {
		return TestOutput{}, err
	}
	if problem != nil {
		return TestOutput{Error: problem, Next: testNext[problem.Code]}, nil
	}
	path := "/api/v1/checkouts/" + url.PathEscape(co.ID)
	var plan TestPlan
	if err := c.answer(ctx, http.MethodPost, path+":planTests", req, &plan, func() bool { return plan.Refused != nil || plan.Passthrough != nil }); err != nil {
		return TestOutput{}, err
	}
	if plan.Refused != nil {
		return *plan.Refused, nil
	}
	if progress == nil {
		progress = func(evidence.Event) {}
	}
	body := runRequest{Names: req.Names, Scope: req.Scope, Env: evidence.FilterEnv(environ, plan.Passthrough)}
	var run evidence.Run
	if err := c.call(ctx, http.MethodPost, path+"/runs", body, &run); err != nil {
		var aerr *Error
		if ctx.Err() == nil && errors.As(err, &aerr) && aerr.Status != 0 {
			// The settings changed since the plan; the runtime refused.
			return TestRefusal(err), nil
		}
		return TestOutput{}, err
	}
	// Once queued, the run is the runtime's: even when waiting for it is
	// interrupted, the answer can point at it.
	if err := c.await(ctx, run.ID, progress); err != nil {
		if ctx.Err() != nil {
			return Interrupted(run.ID, c.Link(run.ID)), nil
		}
		return TestOutput{}, err
	}
	var out TestOutput
	if err := c.call(ctx, http.MethodGet, "/api/v1/runs/"+url.PathEscape(run.ID)+"/testOutput", nil, &out); err != nil {
		if ctx.Err() != nil {
			return Interrupted(run.ID, c.Link(run.ID)), nil
		}
		return TestOutput{}, err
	}
	return out, nil
}

// await passes a run's events to progress until it ends, polling the run
// in case the event stream misses its end.
func (c Client) await(ctx context.Context, runID string, progress func(evidence.Event)) error {
	wctx, cancel := context.WithCancel(ctx)
	defer cancel()
	watched := make(chan error, 1)
	go func() { watched <- c.watch(wctx, runID, progress) }()

	poll := c.Poll
	if poll <= 0 {
		poll = 2 * time.Second
	}
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	doneOnce := false
	for {
		select {
		case err := <-watched:
			got, gerr := c.Run(ctx, runID)
			if gerr != nil {
				return gerr
			}
			if err != nil && !ended(got) {
				return &Error{Code: "internal", Message: err.Error()}
			}
			return nil
		case <-ticker.C:
			got, err := c.Run(ctx, runID)
			if err != nil || !ended(got) {
				continue
			}
			// Give the stream one more period to deliver the last logs.
			if doneOnce {
				cancel()
				<-watched //nolint:errcheck // cancelled above; the error is expected
				return nil
			}
			doneOnce = true
		case <-ctx.Done():
			cancel()
			<-watched //nolint:errcheck // cancelled above; the error is expected
			return ctx.Err()
		}
	}
}

// LocalTester runs and records tests in this process, without a runtime,
// and answers what the runtime would.
type LocalTester struct {
	Recorder runner.Recorder
	// Env is this process's environment; the runner gives each test what
	// it lists.
	Env []string
	// Style returns how work reports are written for the worktree
	// containing dir; nil means the defaults.
	Style func(ctx context.Context, dir string) config.Report
}

func (l LocalTester) Test(ctx context.Context, req TestRequest, progress func(evidence.Event)) (TestOutput, error) {
	rec := l.Recorder
	if progress != nil {
		rec.Events = publishFunc(progress)
	}
	run, err := rec.Test(ctx, runner.RecordRequest{Dir: req.Dir, Names: req.Names, Scope: req.Scope, Env: l.Env})
	if err != nil && ctx.Err() != nil {
		return Interrupted("", ""), nil
	}
	if err != nil {
		return TestRefusal(err), nil
	}
	style := config.Report{}
	if l.Style != nil {
		style = l.Style(ctx, run.Worktree)
	}
	return TestAnswer(run, "", style.Over(config.Report{})), nil
}

// publishFunc turns a progress callback into an evidence.Publisher.
type publishFunc func(evidence.Event)

func (f publishFunc) Publish(e evidence.Event) { f(e) }
