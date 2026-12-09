package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"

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
	Next   string        `json:"next,omitempty"`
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
	Report *StatusReport
	// AskedByRedpact holds the bodies of the open requests the merge
	// manager added, so next does not put them in a person's mouth.
	AskedByRedpact []string
	Services       map[string]map[int]string
	// ServicesError says why the services could not be listed.
	ServicesError string
}

// StatusCodes are the error codes a status answers with.
var StatusCodes = []string{string(runner.NoWorktree), string(runner.GitMissing), string(runner.NotSetup), string(runner.SettingsInvalid), "internal"}

var statusNext = map[runner.Code]string{
	runner.NoWorktree:      "Run redpact inside a git worktree.",
	runner.GitMissing:      GitMissingNext,
	runner.NotSetup:        "Redpact is not set up here. Tell the user; set it up only if they ask, as `redpact guide setup` describes.",
	runner.SettingsInvalid: "Fix .redpact/settings.json as error.message says, then run `redpact status` again.",
}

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
	for _, c := range stored.ChangeRequests {
		if c.Open && c.By == report.ByRedpact {
			out.AskedByRedpact = append(out.AskedByRedpact, c.Body)
		}
	}
	return out
}

// statusOf is the answer for a worktree's settings as read (loaded, err),
// what the runtime keeps of it, and how its reports are written. A
// delivery comes first in next, then open change requests.
func statusOf(loaded runner.Loaded, err error, known statusKnown, style config.Report) StatusOutput {
	var asked, merge string
	if stored := known.Report; stored != nil {
		people, redpact := askedBy(stored, known.AskedByRedpact)
		asked = changeRequestsNext(people, redpact)
		if stored.Delivery != nil {
			merge = mergeNext(stored.State, *stored.Delivery, people, redpact)
		}
		if merge != "" {
			// The delivery's text names the open requests itself.
			asked = merge
		}
	}
	if err == nil {
		next := "Run `redpact test` to run the tests your changes touch."
		switch {
		case merge != "":
			next = merge
		case asked != "":
			next = asked + " Make them, then run `redpact test --full` and submit a new summary with " + SummaryHint + "."
		}
		return StatusOutput{
			OK:       true,
			Worktree: loaded.Root,
			Settings: &StatusSettings{Found: true, Valid: true, Tests: nonNil(loaded.TestNames()), Warnings: nonNil(loaded.Warnings)},
			Services: known.Services,
			Report:   known.Report,
			Next:     WithStyle(next, style),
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
		Next:     join(asked, statusNext[rerr.Code]),
	}
	if loaded.Root != "" {
		out.Settings = &StatusSettings{Found: rerr.Code != runner.NotSetup, Tests: []string{}, Warnings: []string{}}
	}
	return out
}

func (h *handler) status(w http.ResponseWriter, r *http.Request) {
	c, ok := h.Checkouts.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "unknown checkout")
		return
	}
	loaded, err := h.Worktrees.Settings(r.Context(), c.Path)
	known := h.known(r.Context(), loaded, err)
	answer := StatusAnswer{StatusOutput: statusOf(loaded, err, known, h.reportStyle(loaded.Settings))}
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
	co, problem, err := c.checkoutOf(ctx, dir)
	if err != nil {
		return StatusAnswer{}, err
	}
	if problem != nil {
		return StatusAnswer{StatusOutput: StatusOutput{Error: problem, Next: statusNext[runner.Code(problem.Code)]}}, nil
	}
	var out StatusAnswer
	err = c.answer(ctx, http.MethodGet, "/api/v1/checkouts/"+url.PathEscape(co.ID)+"/status", nil, &out, func() bool { return out.OK || out.Error != nil })
	return out, err
}
