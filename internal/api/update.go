package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/wo658/redpact/internal/setup"
)

// Updates checks once a day for a newer published build and installs it
// when the person asks.
type Updates interface {
	View() setup.View
	Apply(ctx context.Context) (setup.View, error)
}

func (h *handler) updateView(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.Updates.View())
}

// applyUpdate replaces the binary; the runtime restarts on it once its runs
// end, so the answer comes before the restart.
func (h *handler) applyUpdate(w http.ResponseWriter, r *http.Request) {
	view, err := h.Updates.Apply(r.Context())
	switch {
	case errors.Is(err, setup.ErrFromSource):
		writeError(w, http.StatusConflict, "from_source", err.Error())
	case errors.Is(err, setup.ErrUpdating):
		writeError(w, http.StatusConflict, "updating", err.Error())
	case err != nil:
		writeError(w, http.StatusBadGateway, "update_failed", err.Error())
	default:
		writeJSON(w, http.StatusAccepted, view)
	}
}
