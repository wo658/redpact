package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/wo658/redpact/internal/app/ask"
	"github.com/wo658/redpact/internal/domain/agent"
)

// Questions answers questions about a checkout through an ask or setup
// agent and reads back the agents Redpact started (decisions 0018, 0021).
type Questions interface {
	Ask(ctx context.Context, checkoutID, session, message string) (agent.Record, error)
	Setup(ctx context.Context, checkoutID, session, message string) (agent.Record, error)
	List(checkoutID string) ([]agent.Record, error)
	Get(id string) (agent.Record, error)
	Output(id string) ([]agent.Item, error)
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

func (h *handler) getAgent(w http.ResponseWriter, r *http.Request) {
	rec, err := h.Questions.Get(r.PathValue("id"))
	writeAgent(w, http.StatusOK, rec, err)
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
	var refused *ask.Error
	if !errors.As(err, &refused) {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	status = http.StatusInternalServerError
	switch refused.Code {
	case ask.NotFound:
		status = http.StatusNotFound
	case ask.Invalid:
		status = http.StatusBadRequest
	case ask.NotRunning, ask.NoReport, "agent_running":
		status = http.StatusConflict
	case "not_supported":
		status = http.StatusNotImplemented
	case ask.Closed:
		status = http.StatusServiceUnavailable
	}
	writeError(w, status, string(refused.Code), refused.Err.Error())
}
