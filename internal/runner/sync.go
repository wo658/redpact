package runner

import (
	"context"
	"errors"
	"fmt"

	"github.com/wo658/redpact/internal/evidence"
)

// WorkspaceGit computes and compares the trees of a worktree.
type WorkspaceGit interface {
	WorktreeTree(ctx context.Context, root, ref string) (string, error)
	TreeFiles(ctx context.Context, root, tree string) ([]string, error)
	DiffTrees(ctx context.Context, root, from, to string) ([]evidence.TreeChange, error)
	HasTree(ctx context.Context, root, tree string) bool
}

// WorkspaceVolume is a workspace volume that files are synced into.
type WorkspaceVolume interface {
	// Marker returns the synced tree, syncInProgress, or "" on a new volume.
	Marker(ctx context.Context) (string, error)
	Delete(ctx context.Context, paths []string) error
	// Copy copies paths from the worktree at root into the volume.
	Copy(ctx context.Context, root string, paths []string) error
	SetMarker(ctx context.Context, tree string) error
}

const syncInProgress = "syncing"

var errInterruptedSync = errors.New("workspace sync was interrupted")

// Sync brings the volume up to date with the worktree at root. checkout
// names the ref that keeps the synced tree.
func Sync(ctx context.Context, git WorkspaceGit, vol WorkspaceVolume, root, checkout string, include []string) (evidence.SyncPlan, error) {
	now, err := git.WorktreeTree(ctx, root, "refs/redpact/synced/"+checkout)
	if err != nil {
		return evidence.SyncPlan{}, err
	}
	synced, err := vol.Marker(ctx)
	if err != nil {
		return evidence.SyncPlan{}, err
	}
	if synced == syncInProgress {
		return evidence.SyncPlan{}, errInterruptedSync
	}
	plan, err := planFor(ctx, git, root, synced, now, include)
	if err != nil {
		return evidence.SyncPlan{}, err
	}
	// If the host reverts a change after a partial copy, the next diff
	// cannot see the leftover file. Invalidate the tree before any writes.
	if len(plan.Delete) > 0 || len(plan.Copy) > 0 {
		if err := vol.SetMarker(ctx, syncInProgress); err != nil {
			return plan, err
		}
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
func planFor(ctx context.Context, git WorkspaceGit, root, synced, now string, include []string) (evidence.SyncPlan, error) {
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

// CopyInto copies the worktree at root into the workspace of the container
// id, as a run's sync does.
func CopyInto(git WorkspaceGit, volume func(id string) WorkspaceVolume) func(ctx context.Context, id, root string, include []string) error {
	return func(ctx context.Context, id, root string, include []string) error {
		_, err := Sync(ctx, git, volume(id), root, evidence.CheckoutID(root), include)
		return err
	}
}
