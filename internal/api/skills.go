package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/wo658/redpact/internal/setup"
)

// Skills lists and installs the connector skill for each install target.
type Skills interface {
	List(ctx context.Context, projectID string) ([]setup.Group, error)
	Install(ctx context.Context, req setup.InstallRequest) (setup.ConnectorResult, error)
}

func (h *handler) listSkills(w http.ResponseWriter, r *http.Request) {
	groups, err := h.Skills.List(r.Context(), r.URL.Query().Get("project"))
	writeSkills(w, SkillsOverview{Agents: groups}, err)
}

func (h *handler) installSkill(w http.ResponseWriter, r *http.Request) {
	var req SkillInstallRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := h.Skills.Install(r.Context(), setup.InstallRequest{Target: req.Target, Scope: req.Scope, Repo: req.Repo})
	writeSkills(w, SkillInstall{Target: req.Target, Scope: req.Scope, Repo: req.Repo, Path: res.Path, Action: res.Action}, err)
}

// writeSkills writes v or maps the connector's refusal to a status.
func writeSkills(w http.ResponseWriter, v any, err error) {
	if err == nil {
		writeJSON(w, http.StatusOK, v)
		return
	}
	var refused *setup.ConnectorError
	if !errors.As(err, &refused) {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	status := http.StatusInternalServerError
	switch refused.Code {
	case setup.Invalid:
		status = http.StatusBadRequest
	case setup.NotFound:
		status = http.StatusNotFound
	case setup.Conflict:
		status = http.StatusConflict
	case setup.ConnectorNoWorktree:
		status = http.StatusUnprocessableEntity
	case setup.ConnectorNotSupported:
		status = http.StatusNotImplemented
	}
	writeError(w, status, string(refused.Code), refused.Err.Error())
}
