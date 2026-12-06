package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/wo658/redpact/internal/app/setup"
)

// Setup checks and writes a worktree's proposed settings (decisions 0010
// and 0021); internal/app/setup satisfies it.
type Setup interface {
	Check(ctx context.Context, req setup.CheckRequest) (setup.CheckResult, error)
	Apply(ctx context.Context, req setup.ApplyRequest) (setup.ApplyResult, error)
}

type setupCheckOut struct {
	State    string          `json:"state"`
	Tests    []setupCheckRow `json:"tests"`
	Warnings []string        `json:"warnings"`
}

type setupCheckRow struct {
	Name     string `json:"name"`
	Dir      string `json:"dir,omitempty"`
	Command  string `json:"command"`
	Result   string `json:"result"`
	ExitCode int    `json:"exitCode"`
	Detail   string `json:"detail,omitempty"`
	LogTail  string `json:"logTail"`
}

type setupApplyOut struct {
	Path   string `json:"path"`
	Action string `json:"action"`
}

func (h *handler) askSetup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Message string `json:"message"`
		Session string `json:"session"`
	}
	if !decode(w, r, &req) {
		return
	}
	// The agent answers whether or not the client waits.
	rec, err := h.Questions.Setup(context.WithoutCancel(r.Context()), r.PathValue("id"), req.Session, req.Message)
	writeAgent(w, http.StatusAccepted, rec, err)
}

// setupDir reads a request's proposed settings and finds the worktree they
// are for; it answers the request itself when either is missing.
func (h *handler) setupDir(w http.ResponseWriter, r *http.Request, req any, settings *string) (string, bool) {
	if !decode(w, r, req) {
		return "", false
	}
	c, ok := h.Checkouts.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "unknown checkout")
		return "", false
	}
	if strings.TrimSpace(*settings) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "settings is required")
		return "", false
	}
	return c.Path, true
}

func (h *handler) checkSetup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Settings string `json:"settings"`
	}
	dir, ok := h.setupDir(w, r, &req, &req.Settings)
	if !ok {
		return
	}
	// A check runs every proposed test; it ends with them, not with the
	// request.
	res, err := h.Setup.Check(context.WithoutCancel(r.Context()), setup.CheckRequest{Dir: dir, Content: []byte(req.Settings), Env: h.Environ})
	if err != nil {
		writeSetupError(w, err)
		return
	}
	out := setupCheckOut{State: string(res.State), Tests: []setupCheckRow{}, Warnings: []string{}}
	out.Warnings = append(out.Warnings, res.Warnings...)
	for _, t := range res.Tests {
		out.Tests = append(out.Tests, setupCheckRow{
			Name: t.Name, Dir: t.Dir, Command: t.Command, Result: string(t.Status),
			ExitCode: t.ExitCode, Detail: t.Detail, LogTail: t.LogTail,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) applySetup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Settings     string `json:"settings"`
		AcceptFailed bool   `json:"acceptFailed"`
		Replace      bool   `json:"replace"`
	}
	dir, ok := h.setupDir(w, r, &req, &req.Settings)
	if !ok {
		return
	}
	res, err := h.Setup.Apply(r.Context(), setup.ApplyRequest{Dir: dir, Content: []byte(req.Settings), AcceptFailed: req.AcceptFailed, Replace: req.Replace})
	if err != nil {
		writeSetupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, setupApplyOut{Path: res.Path, Action: string(res.Action)})
}

// writeSetupError maps setup's refusals to 0021's statuses.
func writeSetupError(w http.ResponseWriter, err error) {
	var refused *setup.Error
	if !errors.As(err, &refused) {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	status := http.StatusBadRequest
	switch refused.Code {
	case setup.NotChecked, setup.CheckFailed, setup.SettingsExist:
		status = http.StatusConflict
	case setup.NoWorktree:
		status = http.StatusNotFound
	}
	writeError(w, status, string(refused.Code), refused.Err.Error())
}
