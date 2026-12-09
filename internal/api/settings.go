package api

import (
	"net/http"

	"github.com/wo658/redpact/internal/config"
)

// machineSettings lists the machine's config.json for the Settings page,
// naming its secrets only.
func (h *handler) machineSettings(w http.ResponseWriter, _ *http.Request) {
	local, err := h.Settings.Local()
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "config_invalid", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, config.ListMachine(local))
}
