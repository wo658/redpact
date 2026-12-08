package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/report"
)

// Deliveries lands work through the merge manager. Asking for a delivery is
// the person's decision on the report's
// version.
type Deliveries interface {
	Request(ctx context.Context, checkoutID string, ask report.Ask) (evidence.Delivery, error)
	Fix(ctx context.Context, checkoutID string) (evidence.Delivery, error)
	Options(ctx context.Context, checkoutID string) (report.Options, error)
}

func (h *handler) requestDelivery(w http.ResponseWriter, r *http.Request) {
	var req struct {
		// Version is the report version the person read; a pointer tells
		// a missing one from version 0.
		Version *int   `json:"version"`
		How     string `json:"how"`
		Into    string `json:"into"`
		// Remote is origin's URL as the person was shown it; pr only.
		Remote string `json:"remote"`
		// AutoResolve is true when left out: a conflict goes to the merge
		// agent unless the client asks to stop on it.
		AutoResolve *bool `json:"autoResolve"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Version == nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "version is required: the report version you read")
		return
	}
	autoResolve := req.AutoResolve == nil || *req.AutoResolve
	// Once accepted, a delivery goes on whether or not the client waits.
	ask := report.Ask{Version: *req.Version, How: req.How, Into: req.Into, Remote: req.Remote, AutoResolve: autoResolve}
	d, err := h.Deliveries.Request(context.WithoutCancel(r.Context()), r.PathValue("id"), ask)
	writeDelivery(w, d, err)
}

// deliveryOptions says which ways of delivering the web UI can offer.
func (h *handler) deliveryOptions(w http.ResponseWriter, r *http.Request) {
	o, err := h.Deliveries.Options(r.Context(), r.PathValue("id"))
	if err != nil {
		writeDeliveryError(w, err)
		return
	}
	type pr struct {
		Available bool   `json:"available"`
		Reason    string `json:"reason"`
		Remote    string `json:"remote"`
	}
	writeJSON(w, http.StatusOK, struct {
		How string `json:"how"`
		PR  pr     `json:"pr"`
	}{How: o.How, PR: pr{Available: o.PR.Available, Reason: o.PR.Reason, Remote: o.PR.Remote}})
}

// fixDelivery takes no settings, so its body is not read.
func (h *handler) fixDelivery(w http.ResponseWriter, r *http.Request) {
	d, err := h.Deliveries.Fix(context.WithoutCancel(r.Context()), r.PathValue("id"))
	writeDelivery(w, d, err)
}

// writeDelivery answers an accepted delivery, which is worked on after the
// answer, or maps the merge manager's refusal.
func writeDelivery(w http.ResponseWriter, d evidence.Delivery, err error) {
	if err == nil {
		writeJSON(w, http.StatusAccepted, d)
		return
	}
	writeDeliveryError(w, err)
}

// writeDeliveryError maps the merge manager's refusal.
func writeDeliveryError(w http.ResponseWriter, err error) {
	var refused *report.MergeError
	if !errors.As(err, &refused) {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	status := http.StatusInternalServerError
	switch refused.Code {
	case report.MergeNotFound:
		status = http.StatusNotFound
	case report.MergeInvalid:
		status = http.StatusBadRequest
	case report.MergeCode(agent.NotSupported):
		status = http.StatusNotImplemented
	case report.NotReviewable, report.VersionMismatch, report.Delivering, report.NoConflict, report.PRUnavailable, report.RemoteChanged, report.MergeCode(agent.Busy):
		status = http.StatusConflict
	case report.MergeClosed:
		status = http.StatusServiceUnavailable
	}
	writeError(w, status, string(refused.Code), refused.Err.Error())
}
