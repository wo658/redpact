package api

import (
	"errors"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/wo658/redpact/internal/checkout"
	"github.com/wo658/redpact/internal/runner"
)

// addCheckout adds the worktree that holds a folder, so a repository shows
// before its first run.
func (h *handler) addCheckout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dir string `json:"dir"`
	}
	if !decode(w, r, &req) {
		return
	}
	dir := strings.TrimSpace(req.Dir)
	if rest, ok := strings.CutPrefix(dir, "~"); ok && h.Home != "" && (rest == "" || strings.HasPrefix(rest, "/")) {
		dir = filepath.Join(h.Home, rest)
	}
	c, err := h.Adder.Add(r.Context(), dir)
	var coded interface{ ErrorCode() string }
	if errors.As(err, &coded) && coded.ErrorCode() == string(runner.GitMissing) {
		writeError(w, http.StatusServiceUnavailable, string(runner.GitMissing), err.Error())
		return
	}
	if errors.Is(err, checkout.ErrNotRepository) {
		writeError(w, http.StatusBadRequest, "not_repository", "no git repository at "+dir+"; give the absolute path of a folder in one")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

// signInCheck tells whether agents can sign in. It runs the CLI, which
// takes a few seconds, so the web UI asks only when it needs to.
func (h *handler) signInCheck(w http.ResponseWriter, r *http.Request) {
	check, err := h.SignIns.Check(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, check)
}

// removeCheckout forgets a worktree added by path.
func (h *handler) removeCheckout(w http.ResponseWriter, r *http.Request) {
	err := h.Adder.Remove(r.PathValue("id"))
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, struct{}{})
	case errors.Is(err, checkout.ErrNotAdded):
		writeError(w, http.StatusNotFound, "not_added", "no worktree added by path has this id")
	case errors.Is(err, checkout.ErrHasRuns):
		writeError(w, http.StatusConflict, "has_runs", "this worktree has runs, so Redpact keeps it")
	default:
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
	}
}
