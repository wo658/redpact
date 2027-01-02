package checkout

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/wo658/redpact/internal/evidence"
)

// ErrNotRepository means a folder to add is not inside a git worktree.
var ErrNotRepository = errors.New("not a git repository")

// Added keeps the worktrees added by path. Checkouts are otherwise learned
// from runs, so an added one that has no run yet would be lost on restart.
type Added interface {
	LoadAdded() ([]string, error)
	SaveAdded(paths []string) error
}

// UseAdded sets where added worktrees are kept. Call it before Load.
func (r *Registry) UseAdded(a Added) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.added = a
}

// Add registers the worktree that holds dir, an absolute path, so it shows
// before its first run. The answer says where the checkout is and what its
// last run left; every command asks it first, so it does not read the code,
// the report or the delivery as Get does.
func (r *Registry) Add(ctx context.Context, dir string) (evidence.Checkout, error) {
	if !filepath.IsAbs(dir) {
		return evidence.Checkout{}, fmt.Errorf("%w: %q is not an absolute path", ErrNotRepository, dir)
	}
	root, err := r.git.Root(ctx, dir)
	if err != nil {
		// Both wrapped: a git that cannot run keeps its code.
		return evidence.Checkout{}, fmt.Errorf("%w: %w", ErrNotRepository, err)
	}
	c := r.describeAt(ctx, evidence.CheckoutID(root), root)
	if c.Repo == "" {
		return evidence.Checkout{}, fmt.Errorf("%w: cannot read %s", ErrNotRepository, root)
	}
	if err := r.keep(root); err != nil {
		return evidence.Checkout{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	known, ok := r.byID[c.ID]
	if !ok {
		c.UpdatedAt = r.clock.Now().UTC()
		r.byID[c.ID] = c
		return c, nil
	}
	locate(&known, c)
	r.byID[c.ID] = known
	return known, nil
}

// keep adds root to the kept worktrees once.
func (r *Registry) keep(root string) error {
	r.mu.Lock()
	added := r.added
	r.mu.Unlock()
	if added == nil {
		return nil
	}
	paths, err := added.LoadAdded()
	if err != nil {
		return err
	}
	if slices.Contains(paths, root) {
		return nil
	}
	return added.SaveAdded(append(paths, root))
}

// restoreAdded puts the kept worktrees that no run named into built.
func (r *Registry) restoreAdded(ctx context.Context, built map[string]evidence.Checkout) {
	r.mu.Lock()
	added := r.added
	r.mu.Unlock()
	if added == nil {
		return
	}
	paths, err := added.LoadAdded()
	if err != nil {
		return
	}
	for _, p := range paths {
		id := evidence.CheckoutID(p)
		if _, ok := built[id]; ok {
			continue
		}
		c := r.describeAt(ctx, id, p)
		if c.Repo == "" {
			// A worktree that is gone stays kept, in case it comes back.
			continue
		}
		c.UpdatedAt = r.clock.Now().UTC()
		built[id] = c
	}
}

// ErrNotAdded means a checkout to remove was not added by path.
var ErrNotAdded = errors.New("not added by path")

// ErrHasRuns means a checkout to remove is known from its runs.
var ErrHasRuns = errors.New("known from its runs")

// Remove forgets a worktree added by path. One that a run named is refused:
// checkouts are rebuilt from runs, so it would come back on restart.
func (r *Registry) Remove(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.byID[id]
	if !ok || r.added == nil {
		return ErrNotAdded
	}
	paths, err := r.added.LoadAdded()
	if err != nil {
		return err
	}
	if !slices.Contains(paths, c.Path) {
		return ErrNotAdded
	}
	if c.LastRunID != nil {
		return ErrHasRuns
	}
	if err := r.added.SaveAdded(slices.DeleteFunc(paths, func(p string) bool { return p == c.Path })); err != nil {
		return err
	}
	delete(r.byID, id)
	return nil
}
