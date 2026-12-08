package api

import (
	"maps"
	"net/http"
	"slices"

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

// localValues names a repository's local values; their values never leave
// the runtime.
func (h *handler) localValues(w http.ResponseWriter, r *http.Request) {
	values, err := h.Settings.LoadEnv(r.PathValue("repo"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Names []string `json:"names"`
	}{append([]string{}, slices.Sorted(maps.Keys(values))...)})
}
