package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/report"
)

// Questions answers questions about a checkout through an ask or setup
// agent and reads back the agents Redpact started.
type Questions interface {
	Ask(ctx context.Context, checkoutID, session, message string) (evidence.AgentRecord, error)
	Setup(ctx context.Context, checkoutID, session, message string) (evidence.AgentRecord, error)
	List(checkoutID string) ([]evidence.AgentRecord, error)
	Output(id string) ([]evidence.AgentItem, error)
	Stop(id string) error
}

func (h *handler) askQuestion(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Message string `json:"message"`
		Session string `json:"session"`
	}
	if !decode(w, r, &req) {
		return
	}
	// The agent answers whether or not the client waits.
	rec, err := h.Questions.Ask(context.WithoutCancel(r.Context()), r.PathValue("id"), req.Session, req.Message)
	writeAgent(w, http.StatusAccepted, rec, err)
}

func (h *handler) listAgents(w http.ResponseWriter, r *http.Request) {
	checkout := r.URL.Query().Get("checkout")
	if checkout == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "checkout is required")
		return
	}
	list, err := h.Questions.List(checkout)
	writeAgent(w, http.StatusOK, list, err)
}

func (h *handler) agentOutput(w http.ResponseWriter, r *http.Request) {
	items, err := h.Questions.Output(r.PathValue("id"))
	writeAgent(w, http.StatusOK, items, err)
}

func (h *handler) stopAgent(w http.ResponseWriter, r *http.Request) {
	err := h.Questions.Stop(r.PathValue("id"))
	writeAgent(w, http.StatusAccepted, map[string]string{}, err)
}

// writeAgent writes v with status or maps the service's refusal, which
// keeps launch's code when an agent could not start.
func writeAgent(w http.ResponseWriter, status int, v any, err error) {
	if err == nil {
		writeJSON(w, status, v)
		return
	}
	var refused *report.Error
	if !errors.As(err, &refused) {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	status = http.StatusInternalServerError
	switch refused.Code {
	case report.NotFound:
		status = http.StatusNotFound
	case report.Invalid:
		status = http.StatusBadRequest
	case report.NotRunning, report.NoReport, "agent_running":
		status = http.StatusConflict
	case "not_supported":
		status = http.StatusNotImplemented
	case report.Closed:
		status = http.StatusServiceUnavailable
	}
	writeError(w, status, string(refused.Code), refused.Err.Error())
}
