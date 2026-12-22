package report

import (
	"time"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
)

// View is a report as the runtime API and `redpact result` show it: the
// stored part, the facts read just now and the state both lead to.
type View struct {
	ID             string               `json:"id"`
	CheckoutID     string               `json:"checkoutId"`
	Version        int                  `json:"version"`
	State          evidence.ReportState `json:"state"`
	Summary        *SummaryView         `json:"summary" tstype:"SummaryView | null,required"`
	Facts          Facts                `json:"facts"`
	ChangeRequests []ChangeRequest      `json:"changeRequests"`
	// Versions are the versions whose code is on record, oldest first.
	Versions []VersionView `json:"versions"`
	// Resolutions are the merges into the branch that a merge agent wrote
	// code for since the current version, oldest first.
	Resolutions []Resolution `json:"resolutions"`
	// Delivery is the delivery that still stands for the code and version;
	// its state is none when there is no such delivery.
	Delivery    evidence.Delivery `json:"delivery"`
	SubmittedAt *time.Time        `json:"submittedAt" tstype:"string | null,required"`
	UpdatedAt   *time.Time        `json:"updatedAt" tstype:"string | null,required"`
}

// SummaryView is a summary and whether the code moved on since.
type SummaryView struct {
	Text string `json:"text"`
	// Format is html, markdown, or text for a summary stored before
	// formats were kept.
	Format Format    `json:"format"`
	At     time.Time `json:"at"`
	Stale  bool      `json:"stale"`
}

// Facts are what Redpact itself knows about the work.
type Facts struct {
	Branch string `json:"branch"`
	// Base is "" when the repository has no base branch.
	Base        string            `json:"base"`
	Head        string            `json:"head"`
	Ahead       int               `json:"ahead"`
	Behind      int               `json:"behind"`
	Commits     []Commit          `json:"commits"`
	Files       git.DiffStat      `json:"files"`
	Uncommitted bool              `json:"uncommitted"`
	Verdict     *evidence.Verdict `json:"verdict" tstype:"evidence.Verdict | null,required"`
	RunID       *string           `json:"runId" tstype:"string | null,required"`
	NewFailures []string          `json:"newFailures"`
	Conflicts   []string          `json:"conflicts"`
}

// Commit is one commit of the work; Message is its subject line.
type Commit struct {
	SHA     string          `json:"sha"`
	Message string          `json:"message"`
	Author  string          `json:"author"`
	At      time.Time       `json:"at"`
	Verdict *evidence.State `json:"verdict" tstype:"evidence.State | null,required"`
}

// NewView joins a stored report with the facts, as of the code the worktree
// holds now.
func NewView(id string, r Report, now evidence.SourceState, facts Facts) View {
	// Lists are arrays in JSON even when empty.
	if facts.Commits == nil {
		facts.Commits = []Commit{}
	}
	if facts.NewFailures == nil {
		facts.NewFailures = []string{}
	}
	if facts.Conflicts == nil {
		facts.Conflicts = []string{}
	}
	v := View{
		ID:             id,
		CheckoutID:     id,
		Version:        r.Version,
		State:          StateOf(r, now),
		Facts:          facts,
		ChangeRequests: append([]ChangeRequest{}, r.ChangeRequests...),
		Versions:       versions(r),
		Resolutions:    resolutions(r),
		Delivery:       Standing(r, now),
	}
	if r.Summary != nil {
		format := r.Summary.Format
		if format == "" {
			format = FormatText
		}
		v.Summary = &SummaryView{Text: r.Summary.Text, Format: format, At: r.Summary.At, Stale: !sameCommitted(r.Summary.Source, now)}
	}
	if !r.SubmittedAt.IsZero() {
		v.SubmittedAt = &r.SubmittedAt
	}
	if !r.UpdatedAt.IsZero() {
		v.UpdatedAt = &r.UpdatedAt
	}
	return v
}

// Ref is the short form checkouts and work items carry: nil until a summary
// was submitted.
func Ref(id string, r Report, now evidence.SourceState) *evidence.ReportRef {
	if r.Summary == nil {
		return nil
	}
	return &evidence.ReportRef{ID: id, State: StateOf(r, now), SubmittedAt: r.SubmittedAt, OpenRequests: len(r.OpenRequests())}
}
