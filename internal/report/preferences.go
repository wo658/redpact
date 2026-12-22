package report

import (
	"context"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/store"
)

// Preferences are the person's choices for reports and deliveries: a
// repository's settings over the machine's config.json in Home. Settings
// that cannot be read count as unset: the guide and next still say
// something useful, and status reports the broken file itself.
type Preferences struct {
	// Home is the data folder; empty means no machine settings.
	Home string
	// Settings reads the settings of the worktree containing a folder.
	Settings func(ctx context.Context, dir string) (runner.Loaded, error)
}

// Style returns how work reports are written in dir, defaults filled in.
func (p Preferences) Style(ctx context.Context, dir string) config.Report {
	return p.repo(ctx, dir).Report.Over(p.machine().Report)
}

// DeliveryHow returns the way of delivering a worktree's settings offer
// first.
func (p Preferences) DeliveryHow(ctx context.Context, dir string) string {
	return string(p.repo(ctx, dir).Delivery.Over(p.machine().Delivery).How)
}

// ReviewConflicts reports whether a worktree's settings want a person to
// read what a merge agent wrote before it lands.
func (p Preferences) ReviewConflicts(ctx context.Context, dir string) bool {
	return p.repo(ctx, dir).Delivery.Over(p.machine().Delivery).Conflicts == config.ConflictsReview
}

func (p Preferences) repo(ctx context.Context, dir string) config.Settings {
	loaded, err := p.Settings(ctx, dir)
	if err != nil {
		return config.Settings{}
	}
	return loaded.Settings
}

func (p Preferences) machine() config.Local {
	if p.Home == "" {
		return config.Local{}
	}
	local, err := store.New(p.Home).Local()
	if err != nil {
		return config.Local{}
	}
	return local
}
