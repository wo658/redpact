package report

import (
	"time"
)

// Submission is the code one version's summary was written on.
type Submission struct {
	Version int `json:"version"`
	// Head is the worktree's commit; uncommitted changes are not part of it.
	Head string `json:"head"`
	// Base is the commit the base branch was at; "" when there is none or
	// it is not known.
	Base string    `json:"base,omitempty"`
	At   time.Time `json:"at"`
	// Summary is the text submitted with the version; "" for versions
	// stored before the texts were kept.
	Summary string `json:"summary,omitempty"`
}

// versions lists the submissions on record.
func versions(r Report) []VersionView {
	out := []VersionView{}
	for _, s := range r.Submissions {
		v := VersionView{Version: s.Version, Head: s.Head, SubmittedAt: s.At, Summary: s.Summary}
		// Reports stored before the texts were kept still hold the current one.
		if v.Summary == "" && s.Version == r.Version && r.Summary != nil {
			v.Summary = r.Summary.Text
		}
		out = append(out, v)
	}
	return out
}

// VersionView is one version in a report view.
type VersionView struct {
	Version     int       `json:"version"`
	Head        string    `json:"head"`
	SubmittedAt time.Time `json:"submittedAt"`
	// Summary is the version's text; "" when it is not on record.
	Summary string `json:"summary"`
}
