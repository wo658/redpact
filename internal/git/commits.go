package git

import (
	"bytes"
	"slices"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/evidence"
)

// FileStat is one file a branch changed, with its line counts.
type FileStat struct {
	Path       string `json:"path"`
	Insertions int    `json:"insertions"`
	Deletions  int    `json:"deletions"`
}

// DiffStat sums what differs between two points, such as the merge base
// and a worktree.
type DiffStat struct {
	Changed    int `json:"changed"`
	Insertions int `json:"insertions"`
	Deletions  int `json:"deletions"`
}

// Commit is one commit; Message is its subject line.
type Commit struct {
	SHA     string    `json:"sha"`
	Parents []string  `json:"parents"`
	Message string    `json:"message"`
	Author  string    `json:"author"`
	At      time.Time `json:"at"`
	// Verdict stays null until runs are matched to commits.
	Verdict *evidence.State `json:"verdict" tstype:"evidence.State | null,required"`
}

// Branch is a local or remote-tracking branch.
type Branch struct {
	Name string `json:"name"`
	SHA  string `json:"sha"`
	// CheckoutID is set when Redpact knows a checkout on the branch.
	CheckoutID *string `json:"checkoutId" tstype:"string | null,required"`
	Remote     bool    `json:"remote"`
}

// Worktree is one of a repository's worktrees.
type Worktree struct {
	// Path is the worktree's absolute, symlink-resolved folder.
	Path string
	// Branch is the checked-out branch, or "" when HEAD is detached.
	Branch string
}

// Graph is the commit graph of a whole repository.
type Graph struct {
	RepoID    string   `json:"repoId"`
	Repo      string   `json:"repo"`
	Base      string   `json:"base"`
	Commits   []Commit `json:"commits"`
	Branches  []Branch `json:"branches"`
	Truncated bool     `json:"truncated"`
}

// Status is how a change touched a file.
type Status string

// Statuses.
const (
	StatusAdded    Status = "added"
	StatusModified Status = "modified"
	StatusDeleted  Status = "deleted"
)

// FileChange is a file's lines before and after a change; nil lines mean the
// file is missing on that side, binary or too large.
type FileChange struct {
	Path   string   `json:"path"`
	Status Status   `json:"status"`
	Old    []string `json:"old" tstype:"string[] | null"`
	New    []string `json:"new" tstype:"string[] | null"`
	// OldImage and NewImage name the file's bytes on a side that is a
	// picture; such a side has no lines.
	OldImage *Image `json:"oldImage,omitempty"`
	NewImage *Image `json:"newImage,omitempty"`
}

// Image is a picture stored in the repository.
type Image struct {
	// Blob is the Git object ID its bytes are read by.
	Blob string `json:"blob"`
	Size int64  `json:"size"`
}

// Changes is a capped list of file changes.
type Changes struct {
	// For tree comparisons, Stats covers the listed files and Total includes omitted files.
	Stats     []FileStat   `json:"stats,omitempty"`
	Total     *DiffStat    `json:"total,omitempty"`
	Files     []FileChange `json:"files"`
	Truncated bool         `json:"truncated"`
	// ChangedAt is when the newest changed file in a worktree was last
	// written; zero for a commit's changes or when no changed file is left.
	ChangedAt time.Time `json:"changedAt,omitzero"`
}

// Tree is a capped list of file paths at a commit.
type Tree struct {
	Paths     []string `json:"paths"`
	Truncated bool     `json:"truncated"`
}

// File is one file's lines at a commit.
type File struct {
	Path  string   `json:"path"`
	Lines []string `json:"lines"`
}

// ValidSHA reports whether s is a full, lowercase 40-hex commit ID.
func ValidSHA(s string) bool {
	if len(s) != 40 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// ValidPath reports whether p is a relative, slash-separated path with no
// empty, "." or ".." segment.
func ValidPath(p string) bool {
	if p == "" || strings.ContainsAny(p, "\\\x00") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// BaseFacts is what Git says about a repository's branches.
type BaseFacts struct {
	// OriginHead is the branch refs/remotes/origin/HEAD points at, without
	// "origin/", or "".
	OriginHead string
	// Local lists the local branch names.
	Local []string
	// Current is the main worktree's branch, or "" when detached.
	Current string
	// Chosen is the branch the person picked for the repository, or "".
	Chosen string
}

// Base picks the branch work is merged into.
//
// A branch the person chose comes first, even one that is gone: it is
// never swapped for a guess, so a run compares with nothing rather than
// with a branch they did not pick. Then the branch origin/HEAD names,
// since that is what the hosting side calls the default; then main, master
// and finally whatever the main worktree has checked out.
func Base(f BaseFacts) string {
	if f.Chosen != "" {
		return f.Chosen
	}
	if f.OriginHead != "" {
		if slices.Contains(f.Local, f.OriginHead) {
			return f.OriginHead
		}
		return "origin/" + f.OriginHead
	}
	for _, name := range []string{"main", "master"} {
		if slices.Contains(f.Local, name) {
			return name
		}
	}
	return f.Current
}

// Lines splits a file into lines, or returns nil when it is binary or larger
// than MaxFileBytes. An empty file has no lines but is not nil.
func Lines(data []byte) []string {
	if len(data) > MaxFileBytes || bytes.IndexByte(data[:min(len(data), binarySniff)], 0) >= 0 {
		return nil
	}
	if len(data) == 0 {
		return []string{}
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// ChangeStatus maps a Git status letter to a Status.
// A type change, such as a file becoming a symlink, counts as modified.
func ChangeStatus(letter byte) (Status, bool) {
	switch letter {
	case 'A':
		return StatusAdded, true
	case 'M', 'T':
		return StatusModified, true
	case 'D':
		return StatusDeleted, true
	}
	return "", false
}

// Landed reports whether a branch's own work reached its base: it moved
// since start, the commit it was made at, and its tip is on the base (ahead
// is 0). This is how git shows a merge whoever made it, through Redpact or
// not. A branch still at start has no work of its own; when start or ahead
// is not known, nothing is claimed.
func Landed(start, tip string, ahead *int) bool {
	return start != "" && tip != "" && tip != start && ahead != nil && *ahead == 0
}
