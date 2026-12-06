package registry

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/app/memo"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/history"
)

// cachedGit answers the reads List repeats for every checkout through
// reads; the rest go to git as they are.
type cachedGit struct {
	Git
	reads *memo.Cache
}

func key(parts ...string) string {
	return strings.Join(parts, "\x00")
}

func (g cachedGit) Base(ctx context.Context, repo string) (string, error) {
	v, err := g.reads.Do(key("base", repo), func() (any, error) {
		return g.Git.Base(ctx, repo)
	})
	s, _ := v.(string)
	return s, err
}

type divergence struct{ ahead, behind int }

func (g cachedGit) Divergence(ctx context.Context, dir, base string) (int, int, error) {
	v, err := g.reads.Do(key("divergence", dir, base), func() (any, error) {
		ahead, behind, err := g.Git.Divergence(ctx, dir, base)
		return divergence{ahead, behind}, err
	})
	d, _ := v.(divergence)
	return d.ahead, d.behind, err
}

func (g cachedGit) Source(ctx context.Context, dir string) (evidence.SourceState, error) {
	v, err := g.reads.Do(key("source", dir), func() (any, error) {
		return g.Git.Source(ctx, dir)
	})
	s, _ := v.(evidence.SourceState)
	return s, err
}

func (g cachedGit) Resolve(ctx context.Context, dir, rev string) (string, error) {
	v, err := g.reads.Do(key("resolve", dir, rev), func() (any, error) {
		return g.Git.Resolve(ctx, dir, rev)
	})
	s, _ := v.(string)
	return s, err
}

// Worktrees hands each caller its own copy, since the answer is shared.
func (g cachedGit) Worktrees(ctx context.Context, repo string) ([]history.Worktree, error) {
	v, err := g.reads.Do(key("worktrees", repo), func() (any, error) {
		return g.Git.Worktrees(ctx, repo)
	})
	w, _ := v.([]history.Worktree)
	return append([]history.Worktree(nil), w...), err
}

// CacheReads makes List reuse what git answered for up to ttl, and share
// reads that overlap. Get, Note and Add still read git afresh: a run, a
// report and a merge are decided on what they return. Call it before the
// registry is used.
func (r *Registry) CacheReads(ttl time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reads = memo.New(r.clock.Now, ttl)
}

// Forget drops what List kept from git, so a change seen elsewhere shows
// in the next list.
func (r *Registry) Forget() {
	r.mu.Lock()
	c := r.reads
	r.mu.Unlock()
	if c != nil {
		c.Forget()
	}
}

// listGit is the git List reads through.
func (r *Registry) listGit() Git {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.reads == nil {
		return r.git
	}
	return cachedGit{Git: r.git, reads: r.reads}
}

// Heard drops what List kept when an event says a checkout changed, so a
// client that refreshes on it sees the change. It suits events.Bus.Before.
func (r *Registry) Heard(e evidence.Event) {
	switch e.Type {
	case evidence.RunQueued, evidence.RunStarted, evidence.RunFinished,
		evidence.ReportUpdated, evidence.MergeState, evidence.AgentFinished,
		evidence.CheckoutChanged:
		r.Forget()
	}
}

// Repos lists the repositories of the known checkouts by the path of their
// main worktree, from memory.
func (r *Registry) Repos() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, c := range r.byID {
		if c.Repo != "" && !slices.Contains(out, c.Repo) {
			out = append(out, c.Repo)
		}
	}
	slices.Sort(out)
	return out
}
