// Package workspace runs a worktree's tests in a container on volumes that
// outlive the run.
package workspace

import (
	"context"
	"fmt"

	"github.com/wo658/redpact/internal/evidence"
)

// Git computes and compares the trees of a worktree.
type Git interface {
	WorktreeTree(ctx context.Context, root, ref string) (string, error)
	TreeFiles(ctx context.Context, root, tree string) ([]string, error)
	DiffTrees(ctx context.Context, root, from, to string) ([]evidence.TreeChange, error)
	HasTree(ctx context.Context, root, tree string) bool
}

// Volume is a workspace volume that files are synced into.
type Volume interface {
	// Marker returns the tree the volume was last synced to, "" when none.
	Marker(ctx context.Context) (string, error)
	Delete(ctx context.Context, paths []string) error
	// Copy copies paths from the worktree at root into the volume.
	Copy(ctx context.Context, root string, paths []string) error
	SetMarker(ctx context.Context, tree string) error
}

// Sync brings the volume up to date with the worktree at root. checkout
// names the ref that keeps the synced tree.
//
// The marker moves only after every step succeeded. A run that fails
// halfway leaves the old marker, so the next one applies the same changes
// again; deleting and copying twice does no harm.
func Sync(ctx context.Context, git Git, vol Volume, root, checkout string, include []string) (evidence.SyncPlan, error) {
	now, err := git.WorktreeTree(ctx, root, "refs/redpact/synced/"+checkout)
	if err != nil {
		return evidence.SyncPlan{}, err
	}
	synced, err := vol.Marker(ctx)
	if err != nil {
		return evidence.SyncPlan{}, err
	}
	plan, err := planFor(ctx, git, root, synced, now, include)
	if err != nil {
		return evidence.SyncPlan{}, err
	}
	if len(plan.Delete) > 0 {
		if err := vol.Delete(ctx, plan.Delete); err != nil {
			return plan, fmt.Errorf("delete in the workspace: %w", err)
		}
	}
	if len(plan.Copy) > 0 {
		if err := vol.Copy(ctx, root, plan.Copy); err != nil {
			return plan, fmt.Errorf("copy into the workspace: %w", err)
		}
	}
	if err := vol.SetMarker(ctx, now); err != nil {
		return plan, err
	}
	return plan, nil
}

// planFor copies everything when the volume's tree is unknown: a new
// volume, or a tree Git has since dropped.
func planFor(ctx context.Context, git Git, root, synced, now string, include []string) (evidence.SyncPlan, error) {
	if synced != "" && git.HasTree(ctx, root, synced) {
		changes, err := git.DiffTrees(ctx, root, synced, now)
		if err != nil {
			return evidence.SyncPlan{}, err
		}
		return evidence.SyncDiff(changes, include)
	}
	files, err := git.TreeFiles(ctx, root, now)
	if err != nil {
		return evidence.SyncPlan{}, err
	}
	return evidence.SyncAll(files, include)
}
