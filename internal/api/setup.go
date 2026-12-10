package api

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/setup"
)

// Setup checks and writes a worktree's settings; internal/setup satisfies
// it. Guessing them needs no runtime: see LocalScanner.
type Setup interface {
	Check(ctx context.Context, req setup.CheckRequest) (setup.CheckResult, error)
	Apply(ctx context.Context, req setup.ApplyRequest) (setup.ApplyResult, error)
}

// SetupOutput is the answer to scanning a worktree or checking or writing
// its proposed settings. The runtime sends it and `redpact setup` prints
// it as it is.
type SetupOutput struct {
	OK         bool                `json:"ok"`
	Repo       string              `json:"repo,omitempty"`
	Settings   *SetupSettings      `json:"settings,omitempty"`
	Candidates *[]SetupTest        `json:"candidates,omitempty"`
	State      setup.State         `json:"state,omitempty"`
	Tests      *[]SetupCheckedTest `json:"tests,omitempty"`
	Warnings   *[]string           `json:"warnings,omitempty"`
	Path       string              `json:"path,omitempty"`
	Action     string              `json:"action,omitempty"`
	Error      *Problem            `json:"error,omitempty"`
	Next       *Next               `json:"next,omitempty"`
}

// Passed says nothing failed: a scan, a write or a check whose tests all
// passed.
func (o SetupOutput) Passed() bool {
	return o.Error == nil && (o.State == "" || o.State == setup.StatePassed)
}

// SetupSettings says whether a repository already has settings.
type SetupSettings struct {
	Path  string `json:"path"`
	Found bool   `json:"found"`
}

// SetupTest is a test command guessed from the build files.
type SetupTest struct {
	Name    string `json:"name"`
	Dir     string `json:"dir,omitempty"`
	Command string `json:"command"`
}

// SetupCheckedTest is how one proposed test ran.
type SetupCheckedTest struct {
	Name     string `json:"name"`
	Dir      string `json:"dir,omitempty"`
	Command  string `json:"command"`
	Result   string `json:"result"`
	ExitCode int    `json:"exitCode"`
	Detail   string `json:"detail,omitempty"`
	LogTail  string `json:"logTail"`
}

// SetupCheckRequest asks to check proposed settings in a checkout.
type SetupCheckRequest struct {
	// Dir is a folder in the worktree; the client turns it into the
	// checkout it asks about, so it never travels.
	Dir      string `json:"-"`
	Settings string `json:"settings"`
	// File is the proposal's path as the person named it; next repeats it.
	File string `json:"file,omitempty"`
	// Env is the environment the tests run with; empty means the
	// runtime's own.
	Env []string `json:"env,omitempty"`
}

// SetupApplyRequest asks to write checked settings into a checkout.
type SetupApplyRequest struct {
	// Dir is a folder in the worktree, as in SetupCheckRequest.
	Dir          string `json:"-"`
	Settings     string `json:"settings"`
	AcceptFailed bool   `json:"acceptFailed"`
	Replace      bool   `json:"replace"`
}

// SetupProgress is one step of a settings check as it runs: a test
// started, wrote output or finished.
type SetupProgress struct {
	Step    SetupStep `json:"step"`
	Test    string    `json:"test"`
	Command string    `json:"command,omitempty"`
	// Output is sent as bytes so the person sees exactly what the test
	// wrote, even when it is not UTF-8.
	Output   []byte `json:"output,omitempty"`
	Result   string `json:"result,omitempty"`
	ExitCode int    `json:"exitCode,omitempty"`
}

// SetupStep is what a SetupProgress line tells of a test.
type SetupStep string

// Steps of SetupProgress.
const (
	SetupStepStarted  SetupStep = "started"
	SetupStepOutput   SetupStep = "output"
	SetupStepFinished SetupStep = "finished"
)

// setupCheckLine is one line of a streamed check: progress, or the answer
// as the last line.
type setupCheckLine struct {
	Progress *SetupProgress `json:"progress,omitempty"`
	Answer   *SetupOutput   `json:"answer,omitempty"`
}

// SetupCodes are the error codes a settings check or write answers with.
var SetupCodes = []string{string(setup.NoWorktree), string(setup.SettingsInvalid), string(setup.NotSupported), string(setup.NotChecked), string(setup.CheckFailed), string(setup.SettingsExist), "internal"}

var setupRefusals = refusals{manual: SetupGuideCodes, setup: true, other: http.StatusBadRequest, codes: map[string]refusal{
	string(setup.NoWorktree):      {http.StatusNotFound},
	string(runner.GitMissing):     {http.StatusServiceUnavailable},
	string(setup.SettingsInvalid): {},
	string(setup.NotSupported):    {},
	string(setup.NotChecked):      {http.StatusConflict},
	string(setup.CheckFailed):     {http.StatusConflict},
	string(setup.SettingsExist):   {http.StatusConflict},
}}

func (h *handler) askSetup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Message string `json:"message"`
		Session string `json:"session"`
	}
	if !decode(w, r, &req) {
		return
	}
	// The agent answers whether or not the client waits.
	rec, err := h.Questions.Setup(context.WithoutCancel(r.Context()), r.PathValue("id"), req.Session, req.Message)
	writeAgent(w, http.StatusAccepted, rec, err)
}

// SetupScanner guesses test commands from a worktree's build files;
// internal/setup satisfies it.
type SetupScanner interface {
	Scan(ctx context.Context, dir string) (setup.ScanResult, error)
}

// LocalScanner answers `redpact setup scan` in the CLI's own process. A
// setup agent runs it in a sandbox that can neither read the data folder,
// where the runtime's address and token are, nor reach the network, and a
// scan only reads the worktree, so it needs no runtime.
type LocalScanner struct {
	Setup SetupScanner
}

// Scan answers with the commands guessed for the worktree holding dir. A
// refused scan is an answer, not an error: its Error says why.
func (l LocalScanner) Scan(ctx context.Context, dir string) (SetupOutput, error) {
	return setupScanAnswer(l.Setup.Scan(ctx, dir)), nil
}

// setupScanAnswer turns a scan into its answer.
func setupScanAnswer(res setup.ScanResult, err error) SetupOutput {
	if err != nil {
		_, out := SetupRefusal(err)
		return out
	}
	candidates := []SetupTest{}
	for _, c := range res.Candidates {
		candidates = append(candidates, SetupTest{Name: c.Name, Dir: c.Dir, Command: c.Command})
	}
	out := SetupOutput{
		OK:         true,
		Repo:       res.Root,
		Settings:   &SetupSettings{Path: res.SettingsPath, Found: res.SettingsFound},
		Candidates: &candidates,
		Next:       &Next{Command: "redpact setup check <file>", Guide: GuideSetupSettings},
	}
	return out
}

// setupFile stands for the proposal in next when the request did not name
// its file, as the web UI does not.
const setupFile = "<file>"

// checkSetup checks proposed settings in a checkout. A client that accepts
// NDJSON, as `redpact setup check` does, gets each test's progress before
// the answer; any other gets the answer alone.
func (h *handler) checkSetup(w http.ResponseWriter, r *http.Request) {
	var req SetupCheckRequest
	c, ok := h.decodeAt(w, r, &req)
	if !ok {
		return
	}
	env := req.Env
	if len(env) == 0 {
		env = h.Environ
	}
	file := req.File
	if file == "" {
		file = setupFile
	}
	check := setup.CheckRequest{Dir: c.Path, Content: []byte(req.Settings), Env: env}
	var stream *setupStream
	if strings.Contains(r.Header.Get("Accept"), ndjson) {
		stream = &setupStream{w: w}
		check.Observer = stream
	}
	// A check runs every proposed test; it ends with them, not with the
	// request.
	res, err := h.Setup.Check(context.WithoutCancel(r.Context()), check)
	status, out := setupCheckAnswer(res, err, file)
	if stream == nil {
		writeJSON(w, status, out)
		return
	}
	stream.send(status, setupCheckLine{Answer: &out})
}

// applySetup writes checked settings into a checkout.
func (h *handler) applySetup(w http.ResponseWriter, r *http.Request) {
	var req SetupApplyRequest
	c, ok := h.decodeAt(w, r, &req)
	if !ok {
		return
	}
	res, err := h.Setup.Apply(r.Context(), setup.ApplyRequest{Dir: c.Path, Content: []byte(req.Settings), AcceptFailed: req.AcceptFailed, Replace: req.Replace})
	status, out := setupApplyAnswer(res, err)
	writeJSON(w, status, out)
}

// setupCheckAnswer turns a check into its HTTP status and answer; file is
// the proposal as the person named it.
func setupCheckAnswer(res setup.CheckResult, err error, file string) (int, SetupOutput) {
	if err != nil {
		return SetupRefusal(err)
	}
	tests := checkedTests(res.Tests)
	out := SetupOutput{OK: true, Repo: res.Root, State: res.State, Tests: &tests, Warnings: list(res.Warnings)}
	switch res.State {
	case setup.StatePassed:
		out.Next = &Next{Command: "redpact setup apply " + file, Guide: GuideSetupSettings}
	case setup.StateFailing:
		// Keeping failing tests is the user's call, so no command.
		out.Next = &Next{Guide: GuideSetupSettings}
	default:
		out.Next = &Next{Command: "redpact setup check " + file, Guide: GuideSetupSettings}
	}
	return http.StatusOK, out
}

// setupApplyAnswer turns a write into its HTTP status and answer.
func setupApplyAnswer(res setup.ApplyResult, err error) (int, SetupOutput) {
	if err != nil {
		return SetupRefusal(err)
	}
	return http.StatusOK, SetupOutput{
		OK:     true,
		Path:   res.Path,
		Action: string(res.Action),
		Next:   &Next{Guide: GuideSetupSettings},
	}
}

// SetupRefusal is the answer to a settings request that could not be done.
func SetupRefusal(err error) (int, SetupOutput) {
	status, problem, next := coded(setupRefusals, err, func(e *setup.Error) (string, error) { return string(e.Code), e.Err })
	return status, SetupOutput{Error: problem, Next: next}
}

func checkedTests(tests []setup.Checked) []SetupCheckedTest {
	out := []SetupCheckedTest{}
	for _, t := range tests {
		out = append(out, SetupCheckedTest{
			Name: t.Name, Dir: t.Dir, Command: t.Command, Result: string(t.Status),
			ExitCode: t.ExitCode, Detail: t.Detail, LogTail: t.LogTail,
		})
	}
	return out
}

// ndjson is the type of a streamed check: one JSON value per line.
const ndjson = "application/x-ndjson"

// setupStream sends a check's progress as it happens, one JSON line each,
// and the answer as the last line. A check is not a run: it has no ID or
// record the event stream could name, and only the client that asked
// watches it, so its progress travels in its own answer. The status goes
// out with the first line, so a check refused before any test started
// still answers with the refusal's status.
type setupStream struct {
	mu      sync.Mutex
	w       http.ResponseWriter
	started bool
}

func (s *setupStream) send(status int, line setupCheckLine) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started {
		s.w.Header().Set("Content-Type", ndjson)
		s.w.WriteHeader(status)
		s.started = true
	}
	enc := json.NewEncoder(s.w)
	enc.SetEscapeHTML(false)
	// A client that went away misses the rest; the check goes on.
	_ = enc.Encode(line)
	if f, ok := s.w.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *setupStream) TestStarted(name, command string) {
	s.send(http.StatusOK, setupCheckLine{Progress: &SetupProgress{Step: SetupStepStarted, Test: name, Command: command}})
}

func (s *setupStream) TestOutput(name string, p []byte) {
	s.send(http.StatusOK, setupCheckLine{Progress: &SetupProgress{Step: SetupStepOutput, Test: name, Output: p}})
}

func (s *setupStream) TestFinished(run runner.TestRun) {
	s.send(http.StatusOK, setupCheckLine{Progress: &SetupProgress{Step: SetupStepFinished, Test: run.Name, Result: string(run.Status), ExitCode: run.ExitCode}})
}

// checkoutOf registers the worktree holding dir with the runtime, as
// adding it on the web does, and answers its checkout; asking again finds
// the same one. A folder outside a git repository, or a git that cannot
// run, is a problem to show, not an error.
func (c Client) checkoutOf(ctx context.Context, dir string) (evidence.Checkout, *Problem, error) {
	var out evidence.Checkout
	err := c.call(ctx, http.MethodPost, "/api/v1/checkouts", struct {
		Dir string `json:"dir"`
	}{dir}, &out)
	var refused *Error
	if errors.As(err, &refused) && refused.Code == "not_repository" {
		return evidence.Checkout{}, &Problem{Code: string(setup.NoWorktree), Message: refused.Message}, nil
	}
	if errors.As(err, &refused) && refused.Code == string(runner.GitMissing) {
		return evidence.Checkout{}, &Problem{Code: refused.Code, Message: refused.Message}, nil
	}
	if err != nil {
		return evidence.Checkout{}, nil, err
	}
	return out, nil, nil
}

// CheckSetup checks proposed settings in the runtime and passes each
// test's progress to progress as it runs. A check the runtime refused is
// an answer, not an error: its Error says why.
func (c Client) CheckSetup(ctx context.Context, req SetupCheckRequest, progress func(SetupProgress)) (SetupOutput, error) {
	co, refused, err := c.checkoutOf(ctx, req.Dir)
	if err != nil || refused != nil {
		return SetupOutput{Error: refused, Next: setupRefusals.next(refused)}, err
	}
	httpReq, err := c.request(ctx, http.MethodPost, checkoutPath(co.ID)+":checkSettings", req)
	if err != nil {
		return SetupOutput{}, err
	}
	httpReq.Header.Set("Accept", ndjson)
	resp, err := c.http().Do(httpReq)
	if err != nil {
		return SetupOutput{}, &Error{Code: "internal", Message: fmt.Sprintf("cannot reach the runtime: %v", err)}
	}
	defer resp.Body.Close()
	r := bufio.NewReaderSize(resp.Body, 64*1024)
	for {
		data, err := r.ReadBytes('\n')
		if out, ok := setupLine(data, progress); ok {
			return out, nil
		}
		if err != nil {
			return SetupOutput{}, &Error{Status: resp.StatusCode, Code: "internal", Message: "runtime answered " + resp.Status + " without an answer"}
		}
	}
}

// setupLine reads one line of a streamed check: progress goes to
// progress, and ok says the line was the answer. A refusal made before the
// stream began, such as a wrong token, is a plain error object.
func setupLine(data []byte, progress func(SetupProgress)) (SetupOutput, bool) {
	var line setupCheckLine
	if json.Unmarshal(data, &line) != nil {
		return SetupOutput{}, false
	}
	switch {
	case line.Answer != nil:
		return *line.Answer, true
	case line.Progress != nil:
		if progress != nil {
			progress(*line.Progress)
		}
		return SetupOutput{}, false
	}
	var out SetupOutput
	if json.Unmarshal(data, &out) == nil && (out.OK || out.Error != nil) {
		return out, true
	}
	return SetupOutput{}, false
}

// ApplySetup writes checked settings through the runtime. A write the
// runtime refused is an answer, not an error: its Error says why.
func (c Client) ApplySetup(ctx context.Context, req SetupApplyRequest) (SetupOutput, error) {
	co, refused, err := c.checkoutOf(ctx, req.Dir)
	if err != nil || refused != nil {
		return SetupOutput{Error: refused, Next: setupRefusals.next(refused)}, err
	}
	return ask[SetupOutput](ctx, c, http.MethodPost, checkoutPath(co.ID)+":applySettings", req)
}
