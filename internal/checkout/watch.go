package checkout

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
)

// watchSync is how often the watched repositories are matched with the
// known ones; a repository is learned from its first run.
const watchSync = 15 * time.Second

// WatchGit tells the web when a checkout's git state moves outside a run,
// such as an agent's commit or a new worktree, so it need not keep asking.
// It runs until ctx ends. Without a watcher the web still asks from time
// to time, so a failure here only costs freshness.
func (r *Registry) WatchGit(ctx context.Context, bus evidence.Publisher, warn io.Writer) {
	w, err := git.NewWatcher(func(c git.StateChange) {
		bus.Publish(changeEvent(c, r.clock.Now().UTC()))
	}, git.WatchOptions{})
	if err != nil {
		fmt.Fprintf(warn, "redpact: cannot watch git for changes: %v\n", err)
		return
	}
	defer w.Close()
	tick := time.NewTicker(watchSync)
	defer tick.Stop()
	warned := false
	for {
		w.Sync(r.Repos())
		if w.Full() && !warned {
			warned = true
			fmt.Fprintln(warn, "redpact: too many git folders to watch; some changes show only when the web asks again")
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// changeEvent is the event for a change: of one checkout, or of every
// checkout of a repository when no worktree is named.
func changeEvent(c git.StateChange, at time.Time) evidence.Event {
	e := evidence.Event{Type: evidence.CheckoutChanged, At: at}
	if c.Worktree != "" {
		e.CheckoutID = evidence.CheckoutID(c.Worktree)
	}
	return e
}
