package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/report"
)

// Reports reads and changes work reports.
type Reports interface {
	Get(ctx context.Context, id string) (report.View, error)
	Submit(ctx context.Context, dir, summary, format string) (report.View, error)
	RequestChanges(ctx context.Context, id, body string) (report.View, error)
	// Stored returns a checkout's stored report, zero when there is none,
	// and the code its worktree holds now.
	Stored(ctx context.Context, id string) (report.Report, evidence.SourceState, error)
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
		// Failures adds a text that asks to fix chosen failed cases.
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
	case errors.Is(err, report.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, report.ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	case errors.Is(err, report.ErrUncommitted):
		writeError(w, http.StatusConflict, "uncommitted", err.Error())
	case errors.Is(err, report.ErrNotTested):
		writeError(w, http.StatusUnprocessableEntity, "not_tested", err.Error())
	case errors.Is(err, report.ErrNoWorktree):
		writeError(w, http.StatusUnprocessableEntity, "no_worktree", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
	}
}
