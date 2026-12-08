package evidence

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
)

// SyncMarker is the file in the workspace that holds the tree it was last
// synced to.
const SyncMarker = ".redpact-synced"

// ChangeStatus is how a path differs between two trees, as
// `git diff --name-status --no-renames` prints it.
type ChangeStatus byte

const (
	ChangeAdded       ChangeStatus = 'A'
	ChangeModified    ChangeStatus = 'M'
	ChangeDeleted     ChangeStatus = 'D'
	ChangeTypeChanged ChangeStatus = 'T'
)

// TreeChange is one path that differs between the synced tree and the current
// one.
type TreeChange struct {
	Status ChangeStatus
	Path   string
}

// SyncPlan is what to do in the workspace, deletes first.
type SyncPlan struct {
	// SyncAll is true when every file of the tree is copied.
	Full   bool
	Delete []string
	Copy   []string
}

// ErrSyncPath means a path cannot be applied to the workspace.
var ErrSyncPath = errors.New("path cannot be synced")

// SyncDiff plans an incremental sync from the changes between the synced tree
// and the current one. Only deleted paths are deleted, so what the build
// wrote into the workspace stays. include are paths Git ignores that are
// copied every time.
func SyncDiff(changes []TreeChange, include []string) (SyncPlan, error) {
	var del, cp []string
	for _, c := range changes {
		if err := checkSyncPath(c.Path); err != nil {
			return SyncPlan{}, err
		}
		switch c.Status {
		case ChangeAdded, ChangeModified:
			cp = append(cp, c.Path)
		case ChangeDeleted:
			del = append(del, c.Path)
		case ChangeTypeChanged:
			// A file that became a link, or the other way, cannot be
			// overwritten in place by every tar.
			del = append(del, c.Path)
			cp = append(cp, c.Path)
		default:
			return SyncPlan{}, fmt.Errorf("%w: %s has status %q", ErrSyncPath, c.Path, string(c.Status))
		}
	}
	cp, err := withIncluded(cp, include)
	if err != nil {
		return SyncPlan{}, err
	}
	return SyncPlan{Delete: sorted(del), Copy: cp}, nil
}

// SyncAll plans copying every file of the tree. It deletes nothing: what is
// left of files the tree no longer has is only removed by a new volume.
func SyncAll(files, include []string) (SyncPlan, error) {
	for _, f := range files {
		if err := checkSyncPath(f); err != nil {
			return SyncPlan{}, err
		}
	}
	cp, err := withIncluded(slices.Clone(files), include)
	if err != nil {
		return SyncPlan{}, err
	}
	return SyncPlan{Full: true, Copy: cp}, nil
}

func withIncluded(cp, include []string) ([]string, error) {
	for _, p := range include {
		if err := checkSyncPath(p); err != nil {
			return nil, err
		}
	}
	return sorted(append(cp, include...)), nil
}

// checkSyncPath accepts a clean path inside the tree, other than the marker.
func checkSyncPath(p string) error {
	if p == "" || path.IsAbs(p) || path.Clean(p) != p || p == ".." || strings.HasPrefix(p, "../") {
		return fmt.Errorf("%w: %q is not a path inside the worktree", ErrSyncPath, p)
	}
	if p == SyncMarker {
		return fmt.Errorf("%w: %s is Redpact's own", ErrSyncPath, p)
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
