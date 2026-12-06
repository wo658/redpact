// Package mirror decides how to bring a workspace volume up to date with a
// worktree: which paths to delete and which to copy (decision 0028).
package mirror

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
)

// Marker is the file in the workspace that holds the tree it was last
// synced to.
const Marker = ".redpact-synced"

// Status is how a path differs between two trees, as
// `git diff --name-status --no-renames` prints it.
type Status byte

const (
	Added       Status = 'A'
	Modified    Status = 'M'
	Deleted     Status = 'D'
	TypeChanged Status = 'T'
)

// Change is one path that differs between the synced tree and the current
// one.
type Change struct {
	Status Status
	Path   string
}

// Plan is what to do in the workspace, deletes first.
type Plan struct {
	// Full is true when every file of the tree is copied.
	Full   bool
	Delete []string
	Copy   []string
}

// ErrPath means a path cannot be applied to the workspace.
var ErrPath = errors.New("path cannot be synced")

// Diff plans an incremental sync from the changes between the synced tree
// and the current one. Only deleted paths are deleted, so what the build
// wrote into the workspace stays. include are paths Git ignores that are
// copied every time.
func Diff(changes []Change, include []string) (Plan, error) {
	var del, cp []string
	for _, c := range changes {
		if err := check(c.Path); err != nil {
			return Plan{}, err
		}
		switch c.Status {
		case Added, Modified:
			cp = append(cp, c.Path)
		case Deleted:
			del = append(del, c.Path)
		case TypeChanged:
			// A file that became a link, or the other way, cannot be
			// overwritten in place by every tar.
			del = append(del, c.Path)
			cp = append(cp, c.Path)
		default:
			return Plan{}, fmt.Errorf("%w: %s has status %q", ErrPath, c.Path, string(c.Status))
		}
	}
	cp, err := withIncluded(cp, include)
	if err != nil {
		return Plan{}, err
	}
	return Plan{Delete: sorted(del), Copy: cp}, nil
}

// Full plans copying every file of the tree. It deletes nothing: what is
// left of files the tree no longer has is only removed by a new volume.
func Full(files, include []string) (Plan, error) {
	for _, f := range files {
		if err := check(f); err != nil {
			return Plan{}, err
		}
	}
	cp, err := withIncluded(slices.Clone(files), include)
	if err != nil {
		return Plan{}, err
	}
	return Plan{Full: true, Copy: cp}, nil
}

func withIncluded(cp, include []string) ([]string, error) {
	for _, p := range include {
		if err := check(p); err != nil {
			return nil, err
		}
	}
	return sorted(append(cp, include...)), nil
}

// check accepts a clean path inside the tree, other than the marker.
func check(p string) error {
	if p == "" || path.IsAbs(p) || path.Clean(p) != p || p == ".." || strings.HasPrefix(p, "../") {
		return fmt.Errorf("%w: %q is not a path inside the worktree", ErrPath, p)
	}
	if p == Marker {
		return fmt.Errorf("%w: %s is Redpact's own", ErrPath, p)
	}
	return nil
}

func sorted(paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	slices.Sort(paths)
	return slices.Compact(paths)
}
