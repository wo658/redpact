// Package history holds the rules and shapes for reading a repository's
// Git history through the runtime API.
package history

import (
	"bytes"
	"slices"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/domain/verdict"
)

// Limits on the run history kept per checkout.
const (
	// MaxCommits caps a commit graph or list, newest first.
	MaxCommits = 500
	// MaxFiles caps file lists.
	MaxFiles = 1000
	// MaxFileBytes is the largest file whose lines are returned.
	MaxFileBytes = 1 << 20
	// binarySniff is how much of a file Git checks for a NUL byte.
	binarySniff = 8000
)

// Repo is a repository Redpact knows through one of its checkouts.
type Repo struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	// Name is the main worktree's folder name.
	Name string `json:"name"`
	// Path is the main worktree's path.
	Path string `json:"path"`
	// Base is the branch work is merged into, or "" when it has none.
	Base string `json:"base"`
}

// Project is the repositories that share one service list. A repository in no
// list is a project of its own.
type Project struct {
	// ID is the list's name, or the repository's ID for a repository in no
	// list.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Listed is true for a project kept in a service list.
	Listed bool `json:"listed"`
	// StackRepoID is the project's first repository with a known checkout,
	// or its first repository; the web reads it until it reads Repos.
	StackRepoID string        `json:"stackRepoId"`
	RepoIDs     []string      `json:"repoIds"`
	Repos       []ProjectRepo `json:"repos"`
}

// ProjectRepo is one repository of a project.
type ProjectRepo struct {
	ID string `json:"id"`
	// Name is the repository's name in the list, or its folder's name.
	Name string `json:"name"`
	Path string `json:"path"`
	// Known is true when Redpact has seen a checkout of it; only a known
	// repository can be read through the repository API.
	Known bool `json:"known"`
}

// Stack is a project's services and the
// instances of them that are running now.
type Stack struct {
	ProjectID string         `json:"projectId"`
	Services  []StackService `json:"services"`
}

// StackService is one service of a project's list.
type StackService struct {
	Name string `json:"name"`
	// Kind is inline, compose, external or app.
	Kind     string `json:"kind"`
	Provider string `json:"provider,omitempty"`
	// Repo is the repository a Compose file or an app belongs to.
	Repo  string `json:"repo,omitempty"`
	Image string `json:"image,omitempty"`
	// Path and ComposeService locate a Compose service.
	Path           string `json:"path,omitempty"`
	ComposeService string `json:"composeService,omitempty"`
	// Source is which code of its repository an app runs for other
	// repositories' tests: base or pin:<rev>.
	Source string `json:"source,omitempty"`
	// State is ready, starting or down; Detail says why when not ready.
	State     string     `json:"state"`
	Detail    string     `json:"detail"`
	Variants  []string   `json:"variants"`
	Uses      []string   `json:"uses"`
	Instances []Instance `json:"instances"`
}

// Instance is one running copy of a service, started for a test run.
type Instance struct {
	Service string `json:"service"`
	// CheckoutID is the checkout whose run started it.
	CheckoutID string `json:"checkoutId"`
	Worktree   string `json:"worktree"`
	// Base is true for the base branch's worktree Redpact keeps to compare
	// failures; CheckoutID then names no known checkout.
	Base bool `json:"base,omitempty"`
	// State is starting, running or failed.
	State string `json:"state"`
	Host  string `json:"host,omitempty"`
	// Ports maps a container port, or 0 for an app, to its host port.
	Ports map[int]int `json:"ports,omitempty"`
	// Commit is the code an app runs, for another repository's app.
	Commit    string    `json:"commit,omitempty"`
	Detail    string    `json:"detail,omitempty"`
	StartedAt time.Time `json:"startedAt"`
}

// Commit is one commit; Message is its subject line.
type Commit struct {
	SHA     string    `json:"sha"`
	Parents []string  `json:"parents"`
	Message string    `json:"message"`
	Author  string    `json:"author"`
	At      time.Time `json:"at"`
	// Verdict stays null until runs are matched to commits.
	Verdict *verdict.State `json:"verdict"`
}

// Branch is a local or remote-tracking branch.
type Branch struct {
	Name string `json:"name"`
	SHA  string `json:"sha"`
	// CheckoutID is set when Redpact knows a checkout on the branch.
	CheckoutID *string `json:"checkoutId"`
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
	Added    Status = "added"
	Modified Status = "modified"
	Deleted  Status = "deleted"
)

// FileChange is a file's lines before and after a change; nil lines mean the
// file is missing on that side, binary or too large.
type FileChange struct {
	Path   string   `json:"path"`
	Status Status   `json:"status"`
	Old    []string `json:"old"`
	New    []string `json:"new"`
}

// Changes is a capped list of file changes.
type Changes struct {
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
}

// Base picks the branch work is merged into.
//
// The branch origin/HEAD names comes first, since that is what the hosting
// side calls the default; then main, master and finally whatever the main
// worktree has checked out.
func Base(f BaseFacts) string {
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
		return Added, true
	case 'M', 'T':
		return Modified, true
	case 'D':
		return Deleted, true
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
