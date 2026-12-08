package api

import (
	"context"
	"net/http"
	"path/filepath"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/report"
)

// SessionServices lists the services a worktree's session keeps running,
// container port to published address; runner.SessionServices is one.
type SessionServices interface {
	List(ctx context.Context, root string) (map[string]map[int]string, error)
}

// StatusRequest asks what the runtime knows of a worktree for
// `redpact status`.
type StatusRequest struct {
	// Dir is the worktree's root, as the CLI found it reading the
	// worktree's settings.
	Dir string `json:"dir"`
	// Services lists the session's running services too: only settings
	// that keep a workspace past a run have them.
	Services bool `json:"services,omitempty"`
}

// StatusReport is what `redpact status` prints about a stored report, the
// report of schema/status-output.schema.json.
type StatusReport struct {
	State   report.State `json:"state"`
	Version int          `json:"version"`
	// ChangeRequests holds the open requests' bodies; never null.
	ChangeRequests []string `json:"changeRequests"`
	// Delivery is the delivery that still stands; nil when there is none.
	Delivery *evidence.Delivery `json:"delivery,omitempty"`
}

// StatusAnswer is what the runtime knows of a worktree for
// `redpact status`. The command prints Report and Services beside the
// settings it read itself, and writes its next from them.
type StatusAnswer struct {
	OK bool `json:"ok"`
	// Report is nil when no report is stored, or it cannot be read.
	Report *StatusReport `json:"report,omitempty"`
	// AskedByRedpact holds the bodies of the open requests the merge
	// manager added, so next does not put them in a person's mouth.
	AskedByRedpact []string                  `json:"askedByRedpact,omitempty"`
	Services       map[string]map[int]string `json:"services,omitempty"`
	// ServicesError says why the services could not be listed.
	ServicesError string   `json:"servicesError,omitempty"`
	Error         *Problem `json:"error,omitempty"`
}

// StatusOf is the answer about a stored report as of the code the worktree
// holds now; a report nobody wrote to is none.
func StatusOf(stored report.Report, now evidence.SourceState) StatusAnswer {
	if stored.IsZero() {
		return StatusAnswer{OK: true}
	}
	out := StatusAnswer{OK: true, Report: &StatusReport{State: report.StateOf(stored, now), Version: stored.Version, ChangeRequests: stored.OpenRequests()}}
	if d := report.Standing(stored, now); d.State != evidence.NotDelivered {
		out.Report.Delivery = &d
	}
	for _, c := range stored.ChangeRequests {
		if c.Open && c.By == report.ByRedpact {
			out.AskedByRedpact = append(out.AskedByRedpact, c.Body)
		}
	}
	return out
}

func (h *handler) status(w http.ResponseWriter, r *http.Request) {
	var req StatusRequest
	if !decode(w, r, &req) {
		return
	}
	if !filepath.IsAbs(req.Dir) {
		writeError(w, http.StatusBadRequest, "invalid_request", "dir must be an absolute path")
		return
	}
	out := StatusAnswer{OK: true}
	// Status is about the settings first, so a report that cannot be read,
	// or a worktree the runtime does not know, shows none.
	if stored, now, err := h.Reports.Stored(r.Context(), evidence.CheckoutID(req.Dir)); err == nil {
		out = StatusOf(stored, now)
	}
	if req.Services && h.Services != nil {
		services, err := h.Services.List(r.Context(), req.Dir)
		if err != nil {
			out.ServicesError = err.Error()
		}
		out.Services = services
	}
	writeJSON(w, http.StatusOK, out)
}

// Status asks what the runtime knows of a worktree for `redpact status`. A
// refusal is an answer, not an error: its Error says why.
func (c Client) Status(ctx context.Context, req StatusRequest) (StatusAnswer, error) {
	var out StatusAnswer
	err := c.answer(ctx, http.MethodPost, "/api/status", req, &out, func() bool { return out.OK || out.Error != nil })
	return out, err
}
