package api

import "net/http"

// machineSettings lists the machine's config.json for the Settings page.
func (h *handler) machineSettings(w http.ResponseWriter, _ *http.Request) {
	m, err := h.Machine()
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "config_invalid", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, m)
}

// localValues names a repository's local values; their values never leave
// the runtime.
func (h *handler) localValues(w http.ResponseWriter, r *http.Request) {
	names, err := h.LocalNames(r.PathValue("repo"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if names == nil {
		names = []string{}
	}
	writeJSON(w, http.StatusOK, struct {
		Names []string `json:"names"`
	}{names})
}
