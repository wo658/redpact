package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"

	"github.com/wo658/redpact/internal/app/architecture"
	"github.com/wo658/redpact/internal/domain/diagram"
	"github.com/wo658/redpact/web"
)

// Diagrams keeps each project's architecture diagram (decision 0022).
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
		URL:     "/api/projects/" + url.PathEscape(d.ProjectID) + "/diagram/page?v=" + strconv.FormatInt(d.UpdatedAt.UnixMilli(), 10),
	}
}

func (h *handler) submitDiagram(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dir  string `json:"dir"`
		HTML string `json:"html"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, diagramBodyLimit)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if !filepath.IsAbs(req.Dir) {
		writeError(w, http.StatusBadRequest, "invalid_request", "dir must be an absolute path")
		return
	}
	// Once accepted, the page is kept whether or not the client waits.
	d, err := h.Diagrams.Submit(context.WithoutCancel(r.Context()), req.Dir, []byte(req.HTML))
	if err != nil {
		writeDiagramError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, outOf(d))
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
	case errors.Is(err, architecture.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, diagram.ErrEmpty):
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	case errors.Is(err, diagram.ErrTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", err.Error())
	case errors.Is(err, architecture.ErrNoWorktree):
		writeError(w, http.StatusUnprocessableEntity, "no_worktree", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
	}
}
