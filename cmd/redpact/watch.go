package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/wo658/redpact/internal/app/events"
	"github.com/wo658/redpact/internal/app/registry"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/ident"
	"github.com/wo658/redpact/internal/infra/watch"
)

// watchSync is how often the watched repositories are matched with the
// known ones; a repository is learned from its first run.
const watchSync = 15 * time.Second

// watchGit tells the web when a checkout's git state moves outside a run,
// such as an agent's commit or a new worktree, so it need not keep asking.
// It runs until ctx ends. Without a watcher the web still asks from time
// to time, so a failure here only costs freshness.
func watchGit(ctx context.Context, checkouts *registry.Registry, bus *events.Bus, stderr io.Writer) {
	w, err := watch.New(func(c watch.Change) {
		bus.Publish(changeEvent(c, time.Now().UTC()))
	}, watch.Options{})
	if err != nil {
		fmt.Fprintf(stderr, "redpact: cannot watch git for changes: %v\n", err)
		return
	}
	defer w.Close()
	tick := time.NewTicker(watchSync)
	defer tick.Stop()
	warned := false
	for {
		w.Sync(checkouts.Repos())
		if w.Full() && !warned {
			warned = true
			fmt.Fprintln(stderr, "redpact: too many git folders to watch; some changes show only when the web asks again")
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
func changeEvent(c watch.Change, at time.Time) evidence.Event {
	e := evidence.Event{Type: evidence.CheckoutChanged, At: at}
	if c.Worktree != "" {
		e.CheckoutID = ident.Checkout(c.Worktree)
	}
	return e
}
