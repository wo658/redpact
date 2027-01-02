package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/runner"
)

// SessionServices lists the services a worktree's session keeps, starts
// the stopped ones again and stops the running ones; runner.SessionServices is one.
type SessionServices interface {
	List(ctx context.Context, root string) (runner.KeptServices, error)
	Start(ctx context.Context, root string) (runner.KeptServices, error)
	Stop(ctx context.Context, root string) (runner.KeptServices, error)
}

// statusKnown is what the runtime keeps of a worktree for status.
type statusKnown struct {
	// Report is nil when no report is stored, or it cannot be read.
	Report   *StatusReport
	Services ServicesView
	// ServicesError says why the services could not be listed.
	ServicesError string
}

// StatusCodes are the error codes a status answers with. A status the
// runtime could take is answered with 200, its refusal in the body.
var StatusCodes = []string{string(runner.NoWorktree), string(runner.GitMissing), string(runner.NotSetup), string(runner.SettingsInvalid), "internal"}

// storedStatus is what status tells of a stored report as of the code the
// worktree holds now; a report nobody wrote to is none.
func storedStatus(stored report.Report, now evidence.SourceState) statusKnown {
	if stored.IsZero() {
		return statusKnown{}
	}
	out := statusKnown{Report: &StatusReport{State: report.StateOf(stored, now), Version: stored.Version, ChangeRequests: stored.OpenRequests()}}
	if d := report.Standing(stored, now); d.State != evidence.DeliveryStateNone {
		out.Report.Delivery = &d
	}
	return out
}

// statusOf is the answer for a worktree's settings as read (loaded, err)
// and what the runtime keeps of it.
func statusOf(loaded runner.Loaded, err error, known statusKnown) StatusOutput {
	if err == nil {
		return StatusOutput{
			OK:       true,
			Worktree: loaded.Root,
			Settings: &StatusSettings{Found: true, Valid: true, Tests: nonNil(loaded.TestNames()), Warnings: nonNil(loaded.Warnings)},
			Report:   known.Report,

			ServicesView: known.Services,
		}
	}
	var rerr *runner.Error
	if !errors.As(err, &rerr) {
		return StatusOutput{Error: &Problem{Code: "internal", Message: err.Error()}}
	}
	out := StatusOutput{
		Worktree: loaded.Root,
		Report:   known.Report,
		Error:    &Problem{Code: string(rerr.Code), Message: rerr.Err.Error()},
	}
	if loaded.Root != "" {
		out.Settings = &StatusSettings{Found: rerr.Code != runner.NotSetup, Tests: []string{}, Warnings: []string{}}
	}
	return out
}

func (h *handler) status(w http.ResponseWriter, r *http.Request) {
	c, ok := h.checkoutAt(w, r)
	if !ok {
		return
	}
	loaded, err := h.Worktrees.Settings(r.Context(), c.Path)
	known := h.known(r.Context(), loaded, err)
	answer := StatusAnswer{StatusOutput: statusOf(loaded, err, known)}
	if known.ServicesError != "" {
		answer.Warning = "cannot list session services: " + known.ServicesError
	}
	writeJSON(w, http.StatusOK, answer)
}

// known reads what the runtime keeps of a worktree. Only a set-up
// worktree (valid or invalid settings) shows its report, and only settings
// that keep a workspace past a run, or have an app, have session services.
func (h *handler) known(ctx context.Context, loaded runner.Loaded, settingsErr error) statusKnown {
	var rerr *runner.Error
	setUp := settingsErr == nil || (errors.As(settingsErr, &rerr) && rerr.Code == runner.SettingsInvalid)
	if loaded.Root == "" || !setUp {
		return statusKnown{}
	}
	var out statusKnown
	// Status is about the settings first, so a report that cannot be read,
	// or a worktree the runtime does not know, shows none.
	if stored, now, err := h.Reports.Stored(ctx, evidence.CheckoutID(loaded.Root)); err == nil {
		out = storedStatus(stored, now)
	}
	ws := loaded.Settings.Workspace
	if settingsErr != nil || ws == nil || ws.Keep == config.KeepRun && loaded.Settings.App == nil || h.Services == nil {
		return out
	}
	services, err := h.Services.List(ctx, loaded.Root)
	if err != nil {
		out.ServicesError = err.Error()
	}
	out.Services = servicesView(services)
	return out
}

func servicesView(kept runner.KeptServices) ServicesView {
	return ServicesView{Services: kept.Running, StoppedServices: kept.Stopped}
}

// sessionRefusals are the codes a start or a stop of a session's services
// answers with.
var sessionRefusals = refusals{other: http.StatusInternalServerError, codes: map[string]int{
	string(runner.SessionBusy):         http.StatusConflict,
	string(runner.SessionEngineFailed): http.StatusServiceUnavailable,
}}

func sessionRefused(err error) (int, *Problem) {
	return coded(sessionRefusals, err, func(e *runner.SessionError) (string, error) { return string(e.Code), e.Err })
}

// sessionServices starts or stops, as call does, the services of the
// checkout the path names, without a run.
func (h *handler) sessionServices(call func(SessionServices, context.Context, string) (runner.KeptServices, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, ok := h.checkoutAt(w, r)
		if !ok {
			return
		}
		if h.Services == nil {
			writeError(w, http.StatusServiceUnavailable, "internal", "this runtime cannot start or stop session services")
			return
		}
		// It goes on in the runtime whether or not the client waits.
		kept, err := call(h.Services, context.WithoutCancel(r.Context()), c.Path)
		if err != nil {
			status, problem := sessionRefused(err)
			writeError(w, status, problem.Code, problem.Message)
			return
		}
		writeJSON(w, http.StatusOK, servicesView(kept))
	}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// Status asks about the worktree holding dir for `redpact status`, through
// its checkout as the web UI does. A refusal is an answer, not an error:
// its Error says why.
func (c Client) Status(ctx context.Context, dir string) (StatusAnswer, error) {
	co, refused, err := c.checkoutOf(ctx, dir)
	if err != nil || refused != nil {
		return StatusAnswer{StatusOutput: StatusOutput{Error: refused}}, err
	}
	return ask[StatusAnswer](ctx, c, http.MethodGet, checkoutPath(co.ID)+"/status", nil)
}
