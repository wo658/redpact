package doctor

import (
	"context"
	"path/filepath"
	"sync"
	"time"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/prereq"
)

// settingsPath is where a repository keeps its settings (decision 0004).
const settingsPath = ".redpact/settings.json"

// Machine runs the machine-wide checks; Service is one.
type Machine interface {
	Machine(ctx context.Context) prereq.Report
}

// Checkouts lists the known checkouts, most recently updated first.
type Checkouts interface {
	List() []evidence.Checkout
}

// Files tells whether a path exists.
type Files interface {
	Exists(path string) (bool, error)
}

// Watch keeps the environment state a web page polls. Every field but TTL
// is required; it is safe for concurrent use.
type Watch struct {
	Machine   Machine
	Checkouts Checkouts
	Files     Files
	Runtime   prereq.Runtime
	Now       func() time.Time
	// TTL is how long a state is answered again before it is checked anew.
	TTL time.Duration

	mu   sync.Mutex
	last *prereq.Environment
}

// State returns the environment, checked at most once per TTL unless fresh.
func (w *Watch) State(ctx context.Context, fresh bool) prereq.Environment {
	// Holding the lock while checking makes concurrent polls share one.
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.Now()
	if !fresh && w.last != nil && now.Sub(w.last.CheckedAt) < w.TTL {
		return *w.last
	}
	// The state is cached for others, so one caller giving up must not
	// cut it short; the probes have their own timeouts.
	report := w.Machine.Machine(context.WithoutCancel(ctx))
	env := prereq.NewEnvironment(report, w.Runtime, w.unset(), now)
	w.last = &env
	return env
}

// Reachable tells whether Docker answered at the last check, checking
// again once the TTL passed.
func (w *Watch) Reachable(ctx context.Context) bool {
	return w.State(ctx, false).Docker.Reachable
}

// unset lists the known repositories without settings, most recently used
// first. A repository whose folder is gone, or that cannot be read, is
// left out: there is nothing to set up, or no telling.
func (w *Watch) unset() []prereq.Unset {
	var out []prereq.Unset
	seen := map[string]bool{}
	for _, c := range w.Checkouts.List() {
		if c.Repo == "" || seen[c.RepoID] {
			continue
		}
		seen[c.RepoID] = true
		if there, err := w.Files.Exists(c.Repo); err != nil || !there {
			continue
		}
		set, err := w.Files.Exists(filepath.Join(c.Repo, settingsPath))
		if err != nil || set {
			continue
		}
		out = append(out, prereq.Unset{RepoID: c.RepoID, Name: filepath.Base(c.Repo), Path: c.Repo})
	}
	return out
}
