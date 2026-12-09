package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/runner"
)

// Worktrees reads the settings of the worktree holding a folder, finds
// its root and plans which tests a request selects; runner.Service is one.
type Worktrees interface {
	Settings(ctx context.Context, dir string) (runner.Loaded, error)
	Check(ctx context.Context, req runner.Request) (runner.Plan, error)
}

// ResultRequest asks for the work report of the worktree holding Dir, after
// submitting Summary when Submit is set, as `redpact result` does.
type ResultRequest struct {
	// Dir finds the checkout, which the route names; it is not sent.
	Dir     string `json:"-"`
	Summary string `json:"summary,omitempty"`
	// File is the base name of the file the summary came from, if any: its
	// extension tells the format, and a refusal names it.
	File string `json:"file,omitempty"`
	// FileError says why the CLI could not read that file, which lives in
	// the caller's sandbox; the runtime refuses the summary with it.
	FileError string `json:"fileError,omitempty"`
	Submit    bool   `json:"submit,omitempty"`
}

// ResultOutput is the answer to a ResultRequest. The runtime sends it and
// `redpact result` prints it as it is (schema/result-output.schema.json):
// the report plus ok, next, link or error.
type ResultOutput struct {
	OK bool `json:"ok"`
	*report.View
	Error *Problem `json:"error,omitempty"`
	Next  string   `json:"next,omitempty"`
	Link  string   `json:"link,omitempty"`
}

// ResultCodes are the error codes a result answers with; `redpact result`
// adds interrupted.
var ResultCodes = []string{string(runner.NoWorktree), string(runner.GitMissing), "not_tested", "invalid_request", "uncommitted", "runtime_mismatch", "internal"}

var resultNext = map[string]string{
	string(runner.NoWorktree): "Run redpact inside a git worktree.",
	string(runner.GitMissing): GitMissingNext,
	"not_tested":              "This worktree has no run yet, so it has no report. Run `redpact test` first, then `redpact result` again.",
	"invalid_request":         "Write the report to a file and pass it with " + SummaryHint + ".",
	"uncommitted":             "Commit the tested changes as they are, then submit again with " + SummaryHint + ". Committing them as they are keeps the verdict, so no new run is needed.",
}

var resultStatus = map[string]int{
	string(runner.NoWorktree): http.StatusUnprocessableEntity,
	string(runner.GitMissing): http.StatusServiceUnavailable,
	"not_tested":              http.StatusUnprocessableEntity,
	"invalid_request":         http.StatusBadRequest,
	"uncommitted":             http.StatusConflict,
}

// ResultOf is the answer for a report and its web page.
func ResultOf(v report.View, link string, style config.Report) ResultOutput {
	return ResultOutput{OK: true, View: &v, Next: WithStyle(reportNext(v, link), style), Link: link}
}

// resultFailure is the answer for an error code of ResultCodes.
func resultFailure(code, message string, style config.Report) ResultOutput {
	return ResultOutput{Error: &Problem{Code: code, Message: message}, Next: WithStyle(resultNext[code], style)}
}

// refusedFormat says why a summary in format does not meet the settings
// and what to write instead.
func refusedFormat(style config.Report, file, format string) ResultOutput {
	what := "the summary"
	if file != "" {
		what = file
	}
	example := "report.html"
	if style.Format == config.FormatMarkdown {
		example = "report.md"
	}
	return ResultOutput{
		Error: &Problem{Code: "invalid_request", Message: fmt.Sprintf("the settings ask for %s reports, and %s is %s", style.Format, what, format)},
		Next:  fmt.Sprintf("%s Pass it with `redpact result --summary-file %s`.", style.Instruction(), example),
	}
}

func (h *handler) result(w http.ResponseWriter, r *http.Request) {
	var req ResultRequest
	if !decode(w, r, &req) {
		return
	}
	c, ok := h.checkoutAt(w, r)
	if !ok {
		return
	}
	req.Dir = c.Path
	out := h.answerResult(r.Context(), req, c.LastRunID != nil)
	status := http.StatusOK
	if out.Error != nil {
		status = http.StatusInternalServerError
		if s, ok := resultStatus[out.Error.Code]; ok {
			status = s
		}
	}
	writeJSON(w, status, out)
}

// answerResult checks the summary before the worktree, so an empty or
// misformatted one is told as such wherever it was sent from. Finding the
// checkout adds it, so an untested one is told apart here: a report sums
// up tested work.
func (h *handler) answerResult(ctx context.Context, req ResultRequest, tested bool) ResultOutput {
	loaded, err := h.Worktrees.Settings(ctx, req.Dir)
	// Settings that cannot be read leave the machine's style.
	style := h.reportStyle(loaded.Settings)
	var format report.Format
	if req.Submit {
		if req.FileError != "" {
			return ResultOutput{
				Error: &Problem{Code: "invalid_request", Message: "cannot read the summary file: " + req.FileError},
				Next:  WithStyle("Write the report to a file and pass its path: "+SummaryHint+".", style),
			}
		}
		if strings.TrimSpace(req.Summary) == "" {
			return resultFailure("invalid_request", "the summary is empty", style)
		}
		format = report.FormatOf(req.File, req.Summary)
		if !style.Accepts(string(format)) {
			return refusedFormat(style, req.File, string(format))
		}
	}
	var rerr *runner.Error
	switch {
	case errors.As(err, &rerr) && (rerr.Code == runner.NoWorktree || rerr.Code == runner.GitMissing):
		return resultFailure(string(rerr.Code), rerr.Err.Error(), style)
	case err != nil && loaded.Root == "":
		return resultFailure("internal", err.Error(), style)
	}
	// A worktree whose settings are missing or invalid still has a report.
	root := loaded.Root
	var view report.View
	if req.Submit {
		// Once accepted, a summary is stored whether or not the client waits.
		view, err = h.Reports.Submit(context.WithoutCancel(ctx), root, req.Summary, format)
	} else if !tested {
		err = report.ErrNotFound
	} else {
		view, err = h.Reports.Get(ctx, evidence.CheckoutID(root))
	}
	if err != nil {
		return resultFailure(reportCode(err), reportMessage(err, root), style)
	}
	return ResultOf(view, h.reportLink(view.ID), style)
}

// reportCode is the code of ResultCodes a report service error means.
func reportCode(err error) string {
	switch {
	case errors.Is(err, report.ErrNotFound), errors.Is(err, report.ErrNotTested):
		// A checkout the runtime does not know has no run yet.
		return "not_tested"
	case errors.Is(err, report.ErrInvalid):
		return "invalid_request"
	case errors.Is(err, report.ErrUncommitted):
		return "uncommitted"
	case errors.Is(err, report.ErrNoWorktree):
		return string(runner.NoWorktree)
	}
	return "internal"
}

func reportMessage(err error, root string) string {
	if errors.Is(err, report.ErrNotFound) {
		return "this worktree has no run yet: " + root
	}
	return err.Error()
}

// reportStyle is how reports are written under settings: the repository's
// choices over the machine's config.json, defaults filled in.
func (h *handler) reportStyle(s config.Settings) config.Report {
	var machine config.Local
	if h.Settings != nil {
		if local, err := h.Settings.Local(); err == nil {
			machine = local
		}
	}
	return s.Report.Over(machine.Report)
}

// reportLink is a report's web page on this runtime.
func (h *handler) reportLink(id string) string {
	return "http://" + h.hosts[0] + "/#/reports/" + url.PathEscape(id)
}

// Result asks for a worktree's work report, submitting a summary first
// when asked. A refusal is an answer, not an error: its Error says why.
func (c Client) Result(ctx context.Context, req ResultRequest) (ResultOutput, error) {
	co, problem, err := c.checkoutOf(ctx, req.Dir)
	if err != nil {
		return ResultOutput{}, err
	}
	if problem != nil {
		// Neither answer's next names a summary, so no style is needed.
		return resultFailure(problem.Code, problem.Message, config.Report{}), nil
	}
	var out ResultOutput
	err = c.answer(ctx, http.MethodPost, "/api/v1/agent/checkouts/"+url.PathEscape(co.ID)+":submitReport", req, &out, func() bool { return out.OK || out.Error != nil })
	return out, err
}
