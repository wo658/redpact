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

// SessionServices lists the services a worktree's session keeps running,
// container port to published address; runner.SessionServices is one.
type SessionServices interface {
	List(ctx context.Context, root string) (map[string]map[int]string, error)
}

// StatusOutput is what `redpact status` prints, as it is.
type StatusOutput struct {
	OK       bool                      `json:"ok"`
	Worktree string                    `json:"worktree,omitempty"`
	Settings *StatusSettings           `json:"settings,omitempty"`
	Services map[string]map[int]string `json:"services,omitempty"`
	// Report is set once a report is stored for the worktree.
	Report *StatusReport `json:"report,omitempty"`
	Error  *Problem      `json:"error,omitempty"`
	Next   *Next         `json:"next,omitempty"`
}

// StatusAnswer is what the runtime answers a checkout's status with: the
// output `redpact status` prints, and a warning it writes to stderr.
type StatusAnswer struct {
	StatusOutput
	// Warning says what the output could not tell, such as why the
	// session's services could not be listed.
	Warning string `json:"warning,omitempty"`
}

// StatusSettings is what status says of the worktree's settings file.
type StatusSettings struct {
	Found    bool     `json:"found"`
	Valid    bool     `json:"valid"`
	Tests    []string `json:"tests"`
	Warnings []string `json:"warnings"`
}

// StatusReport is what `redpact status` prints about a stored report.
type StatusReport struct {
	State   evidence.ReportState `json:"state"`
	Version int                  `json:"version"`
	// ChangeRequests holds the open requests' bodies; never null.
	ChangeRequests []string `json:"changeRequests"`
	// Delivery is the delivery that still stands; nil when there is none.
	Delivery *evidence.Delivery `json:"delivery,omitempty"`
}

// statusKnown is what the runtime keeps of a worktree for status.
type statusKnown struct {
	// Report is nil when no report is stored, or it cannot be read.
	Report   *StatusReport
	Services map[string]map[int]string
	// ServicesError says why the services could not be listed.
	ServicesError string
}

// StatusCodes are the error codes a status answers with.
var StatusCodes = []string{string(runner.NoWorktree), string(runner.GitMissing), string(runner.NotSetup), string(runner.SettingsInvalid), "internal"}

// statusRefusals has no statuses: a status the runtime could take is
// answered with 200, its refusal in the body.
var statusRefusals = refusals{codes: map[string]refusal{
	string(runner.NoWorktree):      {},
	string(runner.GitMissing):      {},
	string(runner.NotSetup):        {},
	string(runner.SettingsInvalid): {},
}}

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
// and what the runtime keeps of it. A delivery comes first in next, then
// open change requests.
func statusOf(loaded runner.Loaded, err error, known statusKnown) StatusOutput {
	if err == nil {
		next := &Next{Command: TestCommand, Guide: GuideWorkflow}
		if stored := known.Report; stored != nil {
			asked := len(stored.ChangeRequests) > 0
			var d evidence.Delivery
			if stored.Delivery != nil {
				d = *stored.Delivery
			}
			switch merge := deliveryNext(stored.State, d, asked); {
			case merge != nil:
				next = merge
			case asked:
				next = runTests
			}
		}
		return StatusOutput{
			OK:       true,
			Worktree: loaded.Root,
			Settings: &StatusSettings{Found: true, Valid: true, Tests: nonNil(loaded.TestNames()), Warnings: nonNil(loaded.Warnings)},
			Services: known.Services,
			Report:   known.Report,
			Next:     next,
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
		Next:     statusRefusals.guide(),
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
// that keep a workspace past a run have session services.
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
	if settingsErr != nil || ws == nil || ws.Keep == config.KeepRun || h.Services == nil {
		return out
	}
	services, err := h.Services.List(ctx, loaded.Root)
	if err != nil {
		out.ServicesError = err.Error()
	}
	out.Services = services
	return out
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
		return StatusAnswer{StatusOutput: StatusOutput{Error: refused, Next: statusRefusals.next(refused)}}, err
	}
	return ask[StatusAnswer](ctx, c, http.MethodGet, checkoutPath(co.ID)+"/status", nil)
}
