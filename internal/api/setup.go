package api

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync"

	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/setup"
)

// Setup guesses, checks and writes a worktree's settings; internal/setup
// satisfies it.
type Setup interface {
	Scan(ctx context.Context, dir string) (setup.ScanResult, error)
	Check(ctx context.Context, req setup.CheckRequest) (setup.CheckResult, error)
	Apply(ctx context.Context, req setup.ApplyRequest) (setup.ApplyResult, error)
}

// SetupOutput is the answer to scanning a worktree or checking or writing
// its proposed settings. The runtime sends it and `redpact setup` prints
// it as it is (schema/setup-output.schema.json).
type SetupOutput struct {
	OK         bool                `json:"ok"`
	Repo       string              `json:"repo,omitempty"`
	Settings   *SetupSettings      `json:"settings,omitempty"`
	Candidates *[]SetupTest        `json:"candidates,omitempty"`
	State      string              `json:"state,omitempty"`
	Tests      *[]SetupCheckedTest `json:"tests,omitempty"`
	Warnings   *[]string           `json:"warnings,omitempty"`
	Path       string              `json:"path,omitempty"`
	Action     string              `json:"action,omitempty"`
	Error      *Problem            `json:"error,omitempty"`
	Next       string              `json:"next,omitempty"`
}

// Passed says nothing failed: a scan, a write or a check whose tests all
// passed.
func (o SetupOutput) Passed() bool {
	return o.Error == nil && (o.State == "" || o.State == string(setup.Passed))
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

// SetupCheckRequest asks to check proposed settings in the worktree that
// holds Dir.
type SetupCheckRequest struct {
	Dir      string `json:"dir"`
	Settings string `json:"settings"`
	// File is the proposal's path as the person named it; next repeats it.
	File string `json:"file"`
	// Env is the environment the tests run with; empty means the
	// runtime's own.
	Env []string `json:"env,omitempty"`
}

// SetupApplyRequest asks to write checked settings into the worktree that
// holds Dir.
type SetupApplyRequest struct {
	Dir          string `json:"dir"`
	Settings     string `json:"settings"`
	AcceptFailed bool   `json:"acceptFailed"`
	Replace      bool   `json:"replace"`
}

// SetupProgress is one step of a settings check as it runs: a test
// started, wrote output or finished.
type SetupProgress struct {
	Step    string `json:"step"`
	Test    string `json:"test"`
	Command string `json:"command,omitempty"`
	// Output is sent as bytes so the person sees exactly what the test
	// wrote, even when it is not UTF-8.
	Output   []byte `json:"output,omitempty"`
	Result   string `json:"result,omitempty"`
	ExitCode int    `json:"exitCode,omitempty"`
}

// Steps of SetupProgress.
const (
	SetupStarted  = "started"
	SetupOutputs  = "output"
	SetupFinished = "finished"
)

// setupCheckLine is one line of a streamed check: progress, or the answer
// as the last line.
type setupCheckLine struct {
	Progress *SetupProgress `json:"progress,omitempty"`
	Answer   *SetupOutput   `json:"answer,omitempty"`
}

// SetupCodes are the error codes a settings check or write answers with.
var SetupCodes = []string{string(setup.NoWorktree), string(setup.SettingsInvalid), string(setup.NotSupported), string(setup.NotChecked), string(setup.CheckFailed), string(setup.SettingsExist), "internal"}

var setupNext = map[setup.Code]string{
	setup.NoWorktree:      "Run redpact inside the git repository you are setting up.",
	setup.SettingsInvalid: "Fix the proposal as error.message says, then check it again.",
	setup.NotSupported:    "Leave out out-of-process tests for now; to start the app for a test, name it with uses (`redpact guide setup`).",
	setup.NotChecked:      "Run `redpact setup check` on exactly this file first.",
	setup.CheckFailed:     "Read the last `redpact setup check` result: fix the proposal and check again, or pass --accept-failed only if the user agreed to keep failing tests.",
	setup.SettingsExist:   "The repository already has settings. Pass --replace only if the user asked to replace them.",
}

type setupCheckOut struct {
	State    string             `json:"state"`
	Tests    []SetupCheckedTest `json:"tests"`
	Warnings []string           `json:"warnings"`
}

type setupApplyOut struct {
	Path   string `json:"path"`
	Action string `json:"action"`
}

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

// setupDir reads a request's proposed settings and finds the worktree they
// are for; it answers the request itself when either is missing.
func (h *handler) setupDir(w http.ResponseWriter, r *http.Request, req any, settings *string) (string, bool) {
	if !decode(w, r, req) {
		return "", false
	}
	c, ok := h.Checkouts.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "unknown checkout")
		return "", false
	}
	if strings.TrimSpace(*settings) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "settings is required")
		return "", false
	}
	return c.Path, true
}

func (h *handler) checkSetup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Settings string `json:"settings"`
	}
	dir, ok := h.setupDir(w, r, &req, &req.Settings)
	if !ok {
		return
	}
	// A check runs every proposed test; it ends with them, not with the
	// request.
	res, err := h.Setup.Check(context.WithoutCancel(r.Context()), setup.CheckRequest{Dir: dir, Content: []byte(req.Settings), Env: h.Environ})
	if err != nil {
		writeSetupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, setupCheckOut{State: string(res.State), Tests: checkedTests(res.Tests), Warnings: append([]string{}, res.Warnings...)})
}

func (h *handler) applySetup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Settings     string `json:"settings"`
		AcceptFailed bool   `json:"acceptFailed"`
		Replace      bool   `json:"replace"`
	}
	dir, ok := h.setupDir(w, r, &req, &req.Settings)
	if !ok {
		return
	}
	res, err := h.Setup.Apply(r.Context(), setup.ApplyRequest{Dir: dir, Content: []byte(req.Settings), AcceptFailed: req.AcceptFailed, Replace: req.Replace})
	if err != nil {
		writeSetupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, setupApplyOut{Path: res.Path, Action: string(res.Action)})
}

// SetupScanRequest asks for test commands guessed from the build files of
// the worktree holding Dir, as `redpact setup scan` does.
type SetupScanRequest struct {
	Dir string `json:"dir"`
}

const setupScanNext = "These are guesses from the build files. Check them against the project's README, scripts and CI, add what they miss (integration tests, linters, builds), write the proposal to a file outside .redpact/ and run `redpact setup check <file>`."

// scanSetupIn guesses test commands for the worktree holding a folder.
func (h *handler) scanSetupIn(w http.ResponseWriter, r *http.Request) {
	var req SetupScanRequest
	if !decode(w, r, &req) {
		return
	}
	if !filepath.IsAbs(req.Dir) {
		writeError(w, http.StatusBadRequest, "invalid_request", "dir must be an absolute path")
		return
	}
	status, out := setupScanAnswer(h.Setup.Scan(r.Context(), req.Dir))
	writeJSON(w, status, out)
}

// setupScanAnswer turns a scan into its HTTP status and answer.
func setupScanAnswer(res setup.ScanResult, err error) (int, SetupOutput) {
	if err != nil {
		return SetupRefusal(err)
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
		Next:       setupScanNext,
	}
	if !res.SettingsFound {
		out.Next = "New settings run in a container by default. Set workspace.image to choose the image or workspace to null to run on the host. " + out.Next
	}
	return http.StatusOK, out
}

// checkSetupIn checks proposed settings for the worktree holding a folder,
// as `redpact setup check` asks, and streams each test's progress before
// the answer.
func (h *handler) checkSetupIn(w http.ResponseWriter, r *http.Request) {
	var req SetupCheckRequest
	if !decode(w, r, &req) {
		return
	}
	if !filepath.IsAbs(req.Dir) {
		writeError(w, http.StatusBadRequest, "invalid_request", "dir must be an absolute path")
		return
	}
	env := req.Env
	if len(env) == 0 {
		env = h.Environ
	}
	stream := &setupStream{w: w}
	// A check runs every proposed test; it ends with them, not with the
	// request.
	res, err := h.Setup.Check(context.WithoutCancel(r.Context()), setup.CheckRequest{Dir: req.Dir, Content: []byte(req.Settings), Env: env, Observer: stream})
	status, out := setupCheckAnswer(res, err, req.File)
	stream.send(status, setupCheckLine{Answer: &out})
}

// applySetupIn writes checked settings into the worktree holding a folder,
// as `redpact setup apply` asks.
func (h *handler) applySetupIn(w http.ResponseWriter, r *http.Request) {
	var req SetupApplyRequest
	if !decode(w, r, &req) {
		return
	}
	if !filepath.IsAbs(req.Dir) {
		writeError(w, http.StatusBadRequest, "invalid_request", "dir must be an absolute path")
		return
	}
	res, err := h.Setup.Apply(r.Context(), setup.ApplyRequest{Dir: req.Dir, Content: []byte(req.Settings), AcceptFailed: req.AcceptFailed, Replace: req.Replace})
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
	out := SetupOutput{OK: true, Repo: res.Root, State: string(res.State), Tests: &tests, Warnings: list(res.Warnings)}
	switch res.State {
	case setup.Passed:
		out.Next = fmt.Sprintf("Show the user the proposed settings and this result, and ask whether to write them. Only after they agree, run `redpact setup apply %s`.", file)
	case setup.Failing:
		out.Next = fmt.Sprintf("Some tests failed. If a command is wrong, fix the proposal and check again. If the code itself fails, show the user which tests fail and why; only if they agree to keep those tests, run `redpact setup apply %s --accept-failed`.", file)
	default:
		out.Next = "Some commands could not run: not found, not executable, timed out or canceled. Fix the proposal, or ask the user to install what is missing, then check again."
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
		Next:   "Commit .redpact/settings.json. From now on run `redpact test`.",
	}
}

// SetupRefusal is the answer to a settings request that could not be done.
func SetupRefusal(err error) (int, SetupOutput) {
	var refused *setup.Error
	if !errors.As(err, &refused) {
		return http.StatusInternalServerError, SetupOutput{Error: &Problem{Code: "internal", Message: err.Error()}}
	}
	return setupStatus(refused.Code), SetupOutput{Error: &Problem{Code: string(refused.Code), Message: refused.Err.Error()}, Next: setupNext[refused.Code]}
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

// writeSetupError maps setup's refusals to HTTP statuses.
func writeSetupError(w http.ResponseWriter, err error) {
	var refused *setup.Error
	if !errors.As(err, &refused) {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeError(w, setupStatus(refused.Code), string(refused.Code), refused.Err.Error())
}

func setupStatus(code setup.Code) int {
	switch code {
	case setup.NotChecked, setup.CheckFailed, setup.SettingsExist:
		return http.StatusConflict
	case setup.NoWorktree:
		return http.StatusNotFound
	}
	return http.StatusBadRequest
}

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
		s.w.Header().Set("Content-Type", "application/x-ndjson")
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
	s.send(http.StatusOK, setupCheckLine{Progress: &SetupProgress{Step: SetupStarted, Test: name, Command: command}})
}

func (s *setupStream) TestOutput(name string, p []byte) {
	s.send(http.StatusOK, setupCheckLine{Progress: &SetupProgress{Step: SetupOutputs, Test: name, Output: p}})
}

func (s *setupStream) TestFinished(run runner.TestRun) {
	s.send(http.StatusOK, setupCheckLine{Progress: &SetupProgress{Step: SetupFinished, Test: run.Name, Result: string(run.Status), ExitCode: run.ExitCode}})
}

// CheckSetup checks proposed settings in the runtime and passes each
// test's progress to progress as it runs. A check the runtime refused is
// an answer, not an error: its Error says why.
func (c Client) CheckSetup(ctx context.Context, req SetupCheckRequest, progress func(SetupProgress)) (SetupOutput, error) {
	httpReq, err := c.request(ctx, http.MethodPost, "/api/setup/check", req)
	if err != nil {
		return SetupOutput{}, err
	}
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

// ScanSetup guesses test commands for the worktree holding dir. A scan
// the runtime refused is an answer, not an error: its Error says why.
func (c Client) ScanSetup(ctx context.Context, dir string) (SetupOutput, error) {
	var out SetupOutput
	err := c.answer(ctx, http.MethodPost, "/api/setup/scan", SetupScanRequest{Dir: dir}, &out, func() bool { return out.OK || out.Error != nil })
	return out, err
}

// ApplySetup writes checked settings through the runtime. A write the
// runtime refused is an answer, not an error: its Error says why.
func (c Client) ApplySetup(ctx context.Context, req SetupApplyRequest) (SetupOutput, error) {
	var out SetupOutput
	err := c.answer(ctx, http.MethodPost, "/api/setup/apply", req, &out, func() bool { return out.OK || out.Error != nil })
	return out, err
}
