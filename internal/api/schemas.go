package api

import (
	"net/http"

	"github.com/wo658/redpact/schema"
)

// SchemaList names the JSON Schemas the runtime serves: those of the files
// people and agents write. Answers have none; they are the Go structs here.
type SchemaList struct {
	Schemas []string `json:"schemas"`
}

func (h *handler) listSchemas(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, SchemaList{Schemas: schema.Names()})
}

func (h *handler) getSchema(w http.ResponseWriter, r *http.Request) {
	data, err := schema.Read(r.PathValue("name"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/schema+json")
	_, _ = w.Write(data)
}
