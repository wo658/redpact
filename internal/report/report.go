// Package report holds the work report: what an agent says
// about a checkout's work, the changes a person asked for, and the rule
// that turns both into a state. Merging the work is the person's decision:
// there is no approval apart from it.
//
// Service stores what agents and people say and joins it with the facts
// Redpact knows into the report the API and the CLI show. Merger delivers
// the work a person asked for: it lands it on a local branch, testing the
// merged code when that branch moved, or pushes it and opens a pull request
// through the gh CLI signed in as the user, one delivery per repository at a
// time in a worktree of its own. Asker lets a person review the work or set
// the checkout up with a read-only agent, and reads back what any agent
// Redpact started said and did.
package report

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/evidence"
)

// MaxCommits caps the commits a report lists.
const MaxCommits = 50

// Errors of the transitions.
var (
	// ErrEmpty: a summary or a change request has no text.
	ErrEmpty = errors.New("the text is empty")
	// ErrVersionMismatch: a merge names another version than the current
	// one: a newer summary came in after the person read it.
	ErrVersionMismatch = errors.New("the report is at another version")
	// ErrNotReviewable: only a report waiting for review, or work without
	// one, is merged.
	ErrNotReviewable = errors.New("the work is not waiting for review")
	// ErrUncommitted: a summary is written on committed code only.
	ErrUncommitted = errors.New("commit the changes first; a report covers committed work only")
)

// Report is the stored part of a checkout's report. The zero value is a
// checkout nobody reported on yet.
type Report struct {
	// Snapshot preserves the submitted comparison once the base includes the branch.
	Snapshot  *Facts `json:"snapshot,omitempty"`
	RepoID    string `json:"repoId,omitempty"`
	ProjectID string `json:"projectId,omitempty"`
	// Version counts the submitted summaries.
	Version        int             `json:"version"`
	Summary        *Summary        `json:"summary,omitempty"`
	ChangeRequests []ChangeRequest `json:"changeRequests,omitempty"`
	// Delivery is what the merge manager did with the work; nil until a
	// delivery was asked for.
	Delivery *evidence.Delivery `json:"delivery,omitempty"`
	// Submissions are the code each version was written on, oldest first.
	// Reports stored before they were kept start later than version 1.
	Submissions []Submission `json:"submissions,omitempty"`
	// SubmittedAt is when the current version's summary came in.
	SubmittedAt time.Time `json:"submittedAt,omitzero"`
	UpdatedAt   time.Time `json:"updatedAt,omitzero"`
	// Resolutions are the merges a merge agent wrote code for, oldest first.
	Resolutions []Resolution `json:"resolutions,omitempty"`
}

// Summary is the agent's account of its work and the code it was written
// on.
type Summary struct {
	Text string `json:"text"`
	// Format is html or markdown; empty for summaries stored before formats
	// were kept.
	Format Format               `json:"format,omitempty"`
	At     time.Time            `json:"at"`
	Source evidence.SourceState `json:"source"`
}

// ChangeRequest is a person asking for changes; the next summary closes it.
type ChangeRequest struct {
	ID   int       `json:"id"`
	Body string    `json:"body"`
	At   time.Time `json:"at"`
	Open bool      `json:"open"`
	// By is ByRedpact when the merge manager asked, after a conflict; empty
	// when a person did.
	By string `json:"by,omitempty"`
	// Version is the report's version when the request was made: 0 before
	// any summary, and for requests stored before versions were kept.
	Version int `json:"version"`
	// AnsweredBy is the version whose summary closed the request; nil while
	// it is open, when the merge closed it, or when it is not known.
	AnsweredBy *int `json:"answeredBy" tstype:"number | null,required"`
}

// StateOf decides a report's state from what is stored and the code the
// worktree holds now. A zero now means the worktree could not be read, which
// proves nothing about the code a delivery was asked for.
func StateOf(r Report, now evidence.SourceState) evidence.ReportState {
	switch d := Standing(r, now); {
	case d.InProgress():
		return evidence.ReportStateMerging
	case d.State == evidence.DeliveryStateMerged:
		return evidence.ReportStateMerged
	case d.State == evidence.DeliveryStatePROpen:
		return evidence.ReportStatePROpen
	case d.State == evidence.DeliveryStateConflict || d.State == evidence.DeliveryStateFailed:
		return evidence.ReportStateMergeFailed
	}
	if r.Summary == nil || len(r.OpenRequests()) > 0 {
		return evidence.ReportStateDraft
	}
	return evidence.ReportStateReview
}

// IsZero says whether nothing was ever stored for the report: no summary,
// change request or delivery.
func (r Report) IsZero() bool {
	return r.Version == 0 && r.Summary == nil && len(r.ChangeRequests) == 0 && r.Delivery == nil && len(r.Submissions) == 0
}

// OpenRequests returns the bodies of the open change requests, oldest
// first; never nil.
func (r Report) OpenRequests() []string {
	open := []string{}
	for _, c := range r.ChangeRequests {
		if c.Open {
			open = append(open, c.Body)
		}
	}
	return open
}

// Committed is the committed part of the worktree's code: a report is about
// commits, so changes not committed after it neither change nor deliver it.
// The tree of a worktree with such changes is not the commit's, so only the
// commit is kept.
func Committed(now evidence.SourceState) evidence.SourceState {
	if now.Changes == "" {
		return now
	}
	return evidence.SourceState{Commit: now.Commit}
}

// sameCommitted reports whether two states hold the same committed code.
// Both sides are reduced, since a record made before summaries had to be
// committed may carry changes that were never committed.
func sameCommitted(a, b evidence.SourceState) bool {
	return Committed(a).Same(Committed(b))
}

// Submit stores a new summary in format, written on source, while the base
// branch is at base: the next version, with the open change requests closed.
func Submit(r Report, text string, format Format, source evidence.SourceState, base string, at time.Time) (Report, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return r, ErrEmpty
	}
	if format != FormatHTML && format != FormatMarkdown {
		return r, ErrFormat
	}
	if source.Changes != "" {
		return r, ErrUncommitted
	}
	r.Version++
	r.Summary = &Summary{Text: text, Format: format, At: at, Source: source}
	r.Submissions = append(slices.Clone(r.Submissions), Submission{Version: r.Version, Head: source.Commit, Base: base, At: at, Summary: text})
	// The caller's report keeps its own list.
	r.ChangeRequests = slices.Clone(r.ChangeRequests)
	for i, c := range r.ChangeRequests {
		if !c.Open {
			continue
		}
		answer := r.Version
		r.ChangeRequests[i].Open = false
		r.ChangeRequests[i].AnsweredBy = &answer
	}
	r.SubmittedAt, r.UpdatedAt = at, at
	return r, nil
}

// RequestChanges adds a change request. It also stops a delivery that has
// not landed: the work it was asked for is no longer what the person wants.
func RequestChanges(r Report, body string, at time.Time) (Report, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return r, ErrEmpty
	}
	next := 1
	for _, c := range r.ChangeRequests {
		next = max(next, c.ID+1)
	}
	r.ChangeRequests = append(slices.Clone(r.ChangeRequests), ChangeRequest{ID: next, Body: body, At: at, Open: true, Version: r.Version})
	r.UpdatedAt = at
	return r, nil
}
