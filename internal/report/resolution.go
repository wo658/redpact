package report

import (
	"slices"
	"time"

	"github.com/wo658/redpact/internal/evidence"
)

// Resolution is a merge of the target into the work's own branch that a
// merge agent wrote code for, for a person to read before the work lands.
type Resolution struct {
	// Version is the report's version the person had asked to deliver.
	Version int `json:"version"`
	// Into is the branch that was merged in: a local one, or origin's as
	// origin/<name>.
	Into string `json:"into"`
	// Commit is the merge commit, whose first parent is the work.
	Commit string `json:"commit"`
	// Conflicts are the paths that conflicted; none when only tests the
	// merge broke were fixed.
	Conflicts []string  `json:"conflicts"`
	At        time.Time `json:"at"`
}

// BroughtIn moves the summary along when Redpact merged the target into the
// branch: the work it describes is the same, so it is not out of date. A
// summary that was written on other code than from stays as stale as it was.
func BroughtIn(r Report, from string, now evidence.SourceState) Report {
	if r.Summary == nil || r.Summary.Source.Commit != from {
		return r
	}
	moved := *r.Summary
	moved.Source = Committed(now)
	r.Summary = &moved
	return r
}

// Resolved stores a delivery that ended with a merge agent's code on the
// work's branch. The report waits for review again.
func Resolved(r Report, d evidence.Delivery, into string, at time.Time) Report {
	r = Landed(r, d, at)
	r.Resolutions = append(slices.Clone(r.Resolutions), Resolution{Version: r.Version, Into: into, Commit: d.Commit, Conflicts: slices.Clone(d.Whole().Conflicts), At: at})
	return r
}

// resolutions are those of the current version, oldest first: a new summary
// covers the merges before it.
func resolutions(r Report) []Resolution {
	out := []Resolution{}
	for _, one := range r.Resolutions {
		if one.Version == r.Version {
			out = append(out, one)
		}
	}
	return out
}
