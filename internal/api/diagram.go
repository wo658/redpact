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
	"strconv"

	"github.com/wo658/redpact/internal/diagram"
	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/web"
)

// Diagrams keeps each project's architecture diagram.
type Diagrams interface {
	Submit(ctx context.Context, dir string, page []byte) (diagram.Diagram, error)
	Get(projectID string) (diagram.Diagram, error)
	Page(projectID string) ([]byte, error)
}

// diagramBodyLimit takes a page of diagram.MaxBytes even when every byte
// of it is escaped as <, the longest JSON escape.
const diagramBodyLimit = 6*diagram.MaxBytes + 64<<10

// diagramOut is a diagram's record and where its page is served.
type diagramOut struct {
	diagram.Diagram
	// URL changes with every new page, so a frame showing it reloads.
	URL string `json:"url"`
}

func outOf(d diagram.Diagram) diagramOut {
	return diagramOut{
		Diagram: d,
		URL:     "/api/v1/projects/" + url.PathEscape(d.ProjectID) + "/diagram:render?v=" + strconv.FormatInt(d.UpdatedAt.UnixMilli(), 10),
	}
}

// DiagramRequest asks to keep HTML as the architecture diagram of the
// project of the repository holding Dir, as `redpact project diagram`
// does.
type DiagramRequest struct {
	// Dir finds the checkout, which the route names; it is not sent.
	Dir  string `json:"-"`
	HTML string `json:"html"`
	// File is the page's path as the person named it; a refusal names it.
	File string `json:"file,omitempty"`
}

// DiagramCodes are the error codes `redpact project diagram` prints.
var DiagramCodes = []string{"page_unreadable", "too_large", "invalid_request", string(runner.NoWorktree), string(runner.GitMissing), "runtime_mismatch", "internal"}

// drawHint is what a page should be, said in every next that asks for one.
var drawHint = fmt.Sprintf("one self-contained HTML file of at most %d KiB: inline SVG and CSS, no scripts and nothing loaded from elsewhere", diagram.MaxBytes>>10)

var diagramNext = map[string]string{
	"page_unreadable":         "Write the diagram to a file, " + drawHint + ", and pass its path.",
	"too_large":               "Make the page smaller: " + drawHint + ". Draw with SVG shapes rather than embedded images.",
	"invalid_request":         "The page is empty. Write the diagram as " + drawHint + ".",
	string(runner.NoWorktree): "Run redpact inside one of the project's repositories.",
	string(runner.GitMissing): GitMissingNext,
	"runtime_mismatch":        "Ask the user to stop the runtime of the older Redpact version, then run this again.",
}

var diagramStatus = map[string]int{
	"too_large":               http.StatusRequestEntityTooLarge,
	"invalid_request":         http.StatusBadRequest,
	string(runner.NoWorktree): http.StatusUnprocessableEntity,
	string(runner.GitMissing): http.StatusServiceUnavailable,
}

// diagramFailure is the answer for an error code of DiagramCodes.
func diagramFailure(code, message string) (int, ProjectOutput) {
	status, ok := diagramStatus[code]
	if !ok {
		status = http.StatusInternalServerError
	}
	return status, ProjectOutput{Error: &Problem{Code: code, Message: message}, Next: diagramNext[code]}
}

// DiagramUnreadable is the answer for a page file the CLI cannot read: the
// file lives in the caller's sandbox, so the runtime never sees it.
func DiagramUnreadable(message string) ProjectOutput {
	_, out := diagramFailure("page_unreadable", message)
	return out
}

// DiagramRefusal is the answer for a diagram the runtime did not answer,
// such as one that could not be started. A code outside DiagramCodes is
// internal.
func DiagramRefusal(err error) ProjectOutput {
	code := "internal"
	var coded interface{ ErrorCode() string }
	if errors.As(err, &coded) && slices.Contains(DiagramCodes, coded.ErrorCode()) {
		code = coded.ErrorCode()
	}
	_, out := diagramFailure(code, err.Error())
	return out
}

// diagramTooLarge refuses a page over diagram.MaxBytes, naming the file.
func diagramTooLarge(file string, size int) (int, ProjectOutput) {
	if file == "" {
		file = "the page"
	}
	return diagramFailure("too_large", fmt.Sprintf("%s has %d bytes, more than %d", file, size, diagram.MaxBytes))
}

// diagramKept is the answer for a page just kept; link opens it.
func diagramKept(d diagram.Diagram, link string) (int, ProjectOutput) {
	at := d.UpdatedAt
	return http.StatusOK, ProjectOutput{
		OK:        true,
		Project:   d.ProjectID,
		UpdatedAt: &at,
		Bytes:     d.Bytes,
		Link:      link,
		Next:      "The diagram replaced the project's previous one; people see it under Infra, Architecture. Draw it again and submit it when the project's repositories or services change.",
	}
}

func (h *handler) submitDiagram(w http.ResponseWriter, r *http.Request) {
	var req DiagramRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, diagramBodyLimit)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	c, ok := h.checkoutAt(w, r)
	if !ok {
		return
	}
	req.Dir = c.Path
	status, out := h.answerDiagram(r.Context(), req)
	writeJSON(w, status, out)
}

// answerDiagram checks the page's size before the worktree, as the
// command always has, then keeps it for the worktree's project.
func (h *handler) answerDiagram(ctx context.Context, req DiagramRequest) (int, ProjectOutput) {
	if len(req.HTML) > diagram.MaxBytes {
		return diagramTooLarge(req.File, len(req.HTML))
	}
	loaded, err := h.Worktrees.Settings(ctx, req.Dir)
	var rerr *runner.Error
	switch {
	case errors.As(err, &rerr) && (rerr.Code == runner.NoWorktree || rerr.Code == runner.GitMissing):
		return diagramFailure(string(rerr.Code), rerr.Err.Error())
	case err != nil && loaded.Root == "":
		return diagramFailure("internal", err.Error())
	}
	// A worktree whose settings are missing or invalid still belongs to a
	// project. Once accepted, the page is kept whether or not the client
	// waits.
	d, err := h.Diagrams.Submit(context.WithoutCancel(ctx), loaded.Root, []byte(req.HTML))
	switch {
	case errors.Is(err, diagram.ErrEmpty):
		return diagramFailure("invalid_request", err.Error())
	case errors.Is(err, diagram.ErrTooLarge):
		return diagramFailure("too_large", err.Error())
	case errors.Is(err, diagram.ErrNoWorktree):
		return diagramFailure(string(runner.NoWorktree), err.Error())
	case err != nil:
		return diagramFailure("internal", err.Error())
	}
	return diagramKept(d, "http://"+h.hosts[0]+outOf(d).URL)
}

// Diagram asks the runtime to keep a project's architecture diagram and
// answers what `redpact project diagram` prints. A refusal is an answer,
// not an error: its Error says why.
func (c Client) Diagram(ctx context.Context, req DiagramRequest) (ProjectOutput, error) {
	// Refusing here spares sending a page the runtime would refuse, and
	// one too large for its request limit gets the same answer.
	if len(req.HTML) > diagram.MaxBytes {
		_, out := diagramTooLarge(req.File, len(req.HTML))
		return out, nil
	}
	co, problem, err := c.checkoutOf(ctx, req.Dir)
	if err != nil {
		return ProjectOutput{}, err
	}
	if problem != nil {
		_, out := diagramFailure(problem.Code, problem.Message)
		return out, nil
	}
	var out ProjectOutput
	err = c.answer(ctx, http.MethodPost, "/api/v1/agent/checkouts/"+url.PathEscape(co.ID)+":uploadDiagram", req, &out, projectAnswered(&out))
	return out, err
}

func (h *handler) getDiagram(w http.ResponseWriter, r *http.Request) {
	d, err := h.Diagrams.Get(r.PathValue("project"))
	if err != nil {
		writeDiagramError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, outOf(d))
}

func (h *handler) diagramPage(w http.ResponseWriter, r *http.Request) {
	page, err := h.Diagrams.Page(r.PathValue("project"))
	if err != nil {
		writeDiagramError(w, err)
		return
	}
	writeAgentPage(w, r, page)
}

// writeAgentPage serves HTML an agent wrote, which Redpact neither reads
// nor trusts. The CSP sandbox gives the page an opaque origin and no
// scripts, framed or opened on its own, so it cannot call the API with the
// person's cookie; the page may only style itself and show images and
// fonts it carries inline. The web frames it with an empty sandbox
// attribute as well.
func writeAgentPage(w http.ResponseWriter, r *http.Request, page []byte) {
	h := w.Header()
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:; frame-ancestors 'self'; form-action 'none'; base-uri 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	// The URL carries the version; a revalidation still sees a replaced page.
	h.Set("Cache-Control", "no-cache")
	h.Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(page)
		_, _ = io.WriteString(w, "<style>"+web.Scrollbars+"</style>")
	}
}

func writeDiagramError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, diagram.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, diagram.ErrEmpty):
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	case errors.Is(err, diagram.ErrTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", err.Error())
	case errors.Is(err, diagram.ErrNoWorktree):
		writeError(w, http.StatusUnprocessableEntity, "no_worktree", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
	}
}
