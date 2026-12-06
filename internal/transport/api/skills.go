package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/wo658/redpact/internal/app/connector"
)

// Skills lists and installs the connector skill for each install target
// (decisions 0001 and 0010).
type Skills interface {
	List(ctx context.Context, projectID string) ([]connector.Group, error)
	Install(ctx context.Context, req connector.InstallRequest) (connector.Result, error)
}

func (h *handler) listSkills(w http.ResponseWriter, r *http.Request) {
	groups, err := h.Skills.List(r.Context(), r.URL.Query().Get("project"))
	writeSkills(w, map[string]any{"agents": groups}, err)
}

func (h *handler) installSkill(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target connector.Target `json:"target"`
		Scope  connector.Scope  `json:"scope"`
		Repo   string           `json:"repo,omitempty"`
	}
	if !decode(w, r, &req) {
		return
	}
	res, err := h.Skills.Install(r.Context(), connector.InstallRequest{Target: req.Target, Scope: req.Scope, Repo: req.Repo})
	writeSkills(w, struct {
		Target connector.Target `json:"target"`
		Scope  connector.Scope  `json:"scope"`
		Repo   string           `json:"repo,omitempty"`
		Path   string           `json:"path"`
		Action connector.Action `json:"action"`
	}{req.Target, req.Scope, req.Repo, res.Path, res.Action}, err)
}

// writeSkills writes v or maps the connector's refusal to a status.
func writeSkills(w http.ResponseWriter, v any, err error) {
	if err == nil {
		writeJSON(w, http.StatusOK, v)
		return
	}
	var refused *connector.Error
	if !errors.As(err, &refused) {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	status := http.StatusInternalServerError
	switch refused.Code {
	case connector.Invalid:
		status = http.StatusBadRequest
	case connector.NotFound:
		status = http.StatusNotFound
	case connector.Conflict:
		status = http.StatusConflict
	case connector.NoWorktree:
		status = http.StatusUnprocessableEntity
	case connector.NotSupported:
		status = http.StatusNotImplemented
	}
	writeError(w, status, string(refused.Code), refused.Err.Error())
}
