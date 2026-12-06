package report

import (
	"errors"
	"time"
)

// MaxDiffFiles caps the files a version diff lists; its totals count all.
const MaxDiffFiles = 500

// Errors of StepTo.
var (
	// ErrUnknownVersion: the report holds no record of the version, because
	// it was not submitted yet or was stored before versions were kept.
	ErrUnknownVersion = errors.New("the report has no record of that version")
	// ErrFirstVersion: version 1 has no earlier version to compare with; its
	// changes are the report's facts.
	ErrFirstVersion = errors.New("version 1 has no earlier version to compare with")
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

// Step is what the stored report tells about going from one version to the
// next.
type Step struct {
	From, To Submission
	// Answered are the change requests To's summary closed.
	Answered []ChangeRequest
}

// StepTo returns the step from version n-1 to version n.
func StepTo(r Report, n int) (Step, error) {
	to, ok := submission(r, n)
	if !ok {
		return Step{}, ErrUnknownVersion
	}
	if n == 1 {
		return Step{}, ErrFirstVersion
	}
	from, ok := submission(r, n-1)
	if !ok {
		return Step{}, ErrUnknownVersion
	}
	s := Step{From: from, To: to, Answered: []ChangeRequest{}}
	for _, c := range r.ChangeRequests {
		if c.AnsweredBy != nil && *c.AnsweredBy == n {
			s.Answered = append(s.Answered, c)
		}
	}
	return s, nil
}

func submission(r Report, n int) (Submission, bool) {
	for _, s := range r.Submissions {
		if s.Version == n {
			return s, true
		}
	}
	return Submission{}, false
}

// VersionPoint is one end of a version diff.
type VersionPoint struct {
	Version     int       `json:"version"`
	Head        string    `json:"head"`
	Base        string    `json:"base"`
	SubmittedAt time.Time `json:"submittedAt"`
}

// FileStat is one file that differs between two versions. A binary file
// counts no lines.
type FileStat struct {
	Path       string `json:"path"`
	Insertions int    `json:"insertions"`
	Deletions  int    `json:"deletions"`
	Binary     bool   `json:"binary"`
}

// Range is what Git tells about the commits between two versions' heads.
type Range struct {
	// Commits are on the later head but not the earlier, newest first.
	Commits   []Commit
	Truncated bool
	// Rewritten is true when the earlier head is not an ancestor of the
	// later one: the branch was rebased or reset.
	Rewritten bool
	Files     []FileStat
}

// BaseMove is how far the base branch moved since a version was submitted.
type BaseMove struct {
	Name string `json:"name"`
	// From is the base's commit when the version came in, To its commit now.
	From string `json:"from"`
	To   string `json:"to"`
	// Commits counts the commits the base gained since.
	Commits int `json:"commits"`
}

// VersionDiff is what changed between version n-1 and version n, for a
// person who reads a newer version (decision 0014).
type VersionDiff struct {
	ReportID         string       `json:"reportId"`
	Version          int          `json:"version"`
	From             VersionPoint `json:"from"`
	To               VersionPoint `json:"to"`
	Rewritten        bool         `json:"rewritten"`
	Commits          []Commit     `json:"commits"`
	CommitsTruncated bool         `json:"commitsTruncated"`
	Files            []FileStat   `json:"files"`
	FilesTruncated   bool         `json:"filesTruncated"`
	Totals           Files        `json:"totals"`
	// Base is nil when the repository has no base branch or the version
	// did not record where the base was.
	Base *BaseMove `json:"base"`
	// ChangeRequests are the requests version n answered.
	ChangeRequests []ChangeRequest `json:"changeRequests"`
}

// NewDiff joins a step with what Git tells about it.
func NewDiff(id string, s Step, rg Range, base *BaseMove) VersionDiff {
	d := VersionDiff{
		ReportID:         id,
		Version:          s.To.Version,
		From:             point(s.From),
		To:               point(s.To),
		Rewritten:        rg.Rewritten,
		Commits:          append([]Commit{}, rg.Commits...),
		CommitsTruncated: rg.Truncated,
		Files:            append([]FileStat{}, rg.Files...),
		Base:             base,
		ChangeRequests:   append([]ChangeRequest{}, s.Answered...),
	}
	for _, f := range d.Files {
		d.Totals.Changed++
		d.Totals.Insertions += f.Insertions
		d.Totals.Deletions += f.Deletions
	}
	if len(d.Files) > MaxDiffFiles {
		d.Files, d.FilesTruncated = d.Files[:MaxDiffFiles], true
	}
	return d
}

func point(s Submission) VersionPoint {
	return VersionPoint{Version: s.Version, Head: s.Head, Base: s.Base, SubmittedAt: s.At}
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
