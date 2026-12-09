package report

import (
	"context"

	"github.com/wo658/redpact/internal/evidence"
)

// MergeCheckGit tells whether a worktree's current work reached its base;
// git.CLI is one.
type MergeCheckGit interface {
	WorkMerged(ctx context.Context, root, deliveredHead, deliveredInto string) (bool, error)
}

// MergeCheck tells whether a worktree's work landed, so the sweep can let
// its resources go.
type MergeCheck struct {
	Files Files
	Git   MergeCheckGit
}

// Merged reports whether the current work of the worktree at root reached
// its base.
func (m MergeCheck) Merged(ctx context.Context, root string) (bool, error) {
	r, _, err := m.Files.LoadReport(evidence.CheckoutID(root))
	if err != nil {
		return false, err
	}
	// GitHub may have squashed the branch. Its merged delivery proves the
	// exact head landed even without local ancestry.
	var head, into string
	if d := r.Delivery; d != nil && d.State == evidence.DeliveryStateMerged && d.Version == r.Version {
		head, into = d.Head, d.Into
	}
	return m.Git.WorkMerged(ctx, root, head, into)
}
