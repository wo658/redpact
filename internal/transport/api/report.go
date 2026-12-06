package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"

	reporting "github.com/wo658/redpact/internal/app/report"
	"github.com/wo658/redpact/internal/domain/report"
)

// Reports reads and changes work reports (decision 0014).
type Reports interface {
	Get(ctx context.Context, id string) (report.View, error)
	Submit(ctx context.Context, dir, summary, format string) (report.View, error)
	RequestChanges(ctx context.Context, id, body string) (report.View, error)
	// Diff is what changed between version n-1 and version n.
	Diff(ctx context.Context, id string, n int) (report.VersionDiff, error)
}

// versionDiff is its own endpoint rather than part of the report: it costs
// three more Git reads and only a newer version's screen needs it, while the
// report is read again on every report event.
func (h *handler) versionDiff(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 {
		writeError(w, http.StatusBadRequest, "invalid_request", "the version must be a positive number")
		return
	}
	d, err := h.Reports.Diff(r.Context(), r.PathValue("id"), n)
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, d)
	case errors.Is(err, reporting.ErrUnknownVersion):
		writeError(w, http.StatusNotFound, "unknown_version", err.Error())
	case errors.Is(err, reporting.ErrFirstVersion):
		writeError(w, http.StatusUnprocessableEntity, "first_version", err.Error())
	default:
		writeReport(w, report.View{}, err)
	}
}

func (h *handler) getReport(w http.ResponseWriter, r *http.Request) {
	v, err := h.Reports.Get(r.Context(), r.PathValue("id"))
	writeReport(w, v, err)
}

func (h *handler) submitReport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dir     string `json:"dir"`
		Summary string `json:"summary"`
		// Format is html or markdown; left out, it is told from the text.
		Format string `json:"format"`
	}
	if !decode(w, r, &req) {
		return
	}
	if !filepath.IsAbs(req.Dir) {
		writeError(w, http.StatusBadRequest, "invalid_request", "dir must be an absolute path")
		return
	}
	// Once accepted, a change is stored whether or not the client waits.
	if req.Format == "" {
		req.Format = report.FormatOf("", req.Summary)
	}
	v, err := h.Reports.Submit(context.WithoutCancel(r.Context()), req.Dir, req.Summary, req.Format)
	writeReport(w, v, err)
}

func (h *handler) requestChanges(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Body string `json:"body"`
		// Failures adds a text that asks to fix chosen failed cases
		// (decision 0020).
		Failures *failureChoice `json:"failures"`
	}
	if !decode(w, r, &req) {
		return
	}
	id := r.PathValue("id")
	body := req.Body
	if req.Failures != nil {
		text, ok := h.failureText(w, id, *req.Failures)
		if !ok {
			return
		}
		body = joinText(body, text)
	}
	v, err := h.Reports.RequestChanges(context.WithoutCancel(r.Context()), id, body)
	writeReport(w, v, err)
}

// decode reads a JSON request body, answering invalid_request when it
// cannot.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return false
	}
	return true
}

// writeReport writes a report or maps the service's error.
func writeReport(w http.ResponseWriter, v report.View, err error) {
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, v)
	case errors.Is(err, reporting.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, reporting.ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	case errors.Is(err, reporting.ErrUncommitted):
		writeError(w, http.StatusConflict, "uncommitted", err.Error())
	case errors.Is(err, reporting.ErrNotTested):
		writeError(w, http.StatusUnprocessableEntity, "not_tested", err.Error())
	case errors.Is(err, reporting.ErrNoWorktree):
		writeError(w, http.StatusUnprocessableEntity, "no_worktree", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
	}
}
