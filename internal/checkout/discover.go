package checkout

import (
	"context"
	"time"

	"github.com/wo658/redpact/internal/evidence"
)

// discoverTimeout bounds the git calls made to find worktrees.
const discoverTimeout = 10 * time.Second

// discover returns the worktrees of the known repositories that no run has
// named yet, so work shows up before its first test run. A repository is
// still learned from a run; its other worktrees are read from git each time
// and never cached, since they come and go without telling the runtime. Each
// has its path, repository and branch; where it stands against the base is
// left to current, which whoever shows it calls anyway. It runs git, so it
// must be called without r.mu held.
func (r *Registry) discover(g Git, known []evidence.Checkout) []evidence.Checkout {
	ctx, cancel := context.WithTimeout(context.Background(), discoverTimeout)
	defer cancel()
	have := map[string]bool{}
	for _, c := range known {
		have[c.ID] = true
	}
	var found []evidence.Checkout
	repos := map[string]bool{}
	for _, k := range known {
		if k.Repo == "" || repos[k.Repo] {
			continue
		}
		repos[k.Repo] = true
		worktrees, err := g.Worktrees(ctx, k.Repo)
		if err != nil {
			// A repository that cannot be read keeps what its runs said.
			continue
		}
		for _, w := range worktrees {
			id := evidence.CheckoutID(w.Path)
			if have[id] {
				continue
			}
			have[id] = true
			found = append(found, evidence.Checkout{
				ID: id, Path: w.Path, Repo: k.Repo, Branch: w.Branch,
				RepoID: k.RepoID, ProjectID: k.ProjectID, UpdatedAt: r.firstSeen(id),
			})
		}
	}
	return found
}

// firstSeen is when a discovered worktree was first listed; it stands in
// for the time of a run until the worktree has one.
func (r *Registry) firstSeen(id string) time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	at, ok := r.seen[id]
	if !ok {
		at = r.clock.Now().UTC()
		r.seen[id] = at
	}
	return at
}
