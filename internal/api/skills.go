package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/wo658/redpact/internal/setup"
)

// Skills lists where the entry skill is for each install target and how to
// install it. Redpact never writes the skill itself.
type Skills interface {
	List(ctx context.Context, projectID string) ([]setup.Group, error)
}

func (h *handler) listSkills(w http.ResponseWriter, r *http.Request) {
	groups, err := h.Skills.List(r.Context(), r.URL.Query().Get("project"))
	writeSkills(w, SkillsOverview{Agents: groups}, err)
}

// writeSkills writes v or maps a refusal to a status.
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
	case setup.NotFound:
		status = http.StatusNotFound
	}
	writeError(w, status, string(refused.Code), refused.Err.Error())
}
