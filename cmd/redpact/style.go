package main

import (
	"context"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/store"
)

// reportStyle returns how work reports are written in dir: the
// repository's report settings over the machine's.
// Settings that cannot be read count as unset: the guide and next still
// say something useful, and status reports the broken file itself.
func reportStyle(home string, repo func(ctx context.Context, dir string) config.Report) func(ctx context.Context, dir string) config.Report {
	return func(ctx context.Context, dir string) config.Report {
		var machine config.Report
		if home != "" {
			if local, err := store.New(home).Local(); err == nil {
				machine = local.Report
			}
		}
		return repo(ctx, dir).Over(machine)
	}
}
