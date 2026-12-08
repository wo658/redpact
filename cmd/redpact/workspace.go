package main

import (
	"context"

	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/store"
)

// workspaceRunner opens the containers that tests of a worktree with a
// workspace run in, one run per checkout at a time.
func workspaceRunner(home string) *runner.Opener {
	return &runner.Opener{
		Engine:  docker.Engine{},
		Git:     git.CLI{},
		Scratch: runner.HostScratch{},
		Repo: func(ctx context.Context, root string) (string, error) {
			repo, _, err := git.CLI{}.Checkout(ctx, root)
			return repo, err
		},
		Home: evidence.RepoID(home),
		// The sweep keeps a volume a run used in the last 7 days.
		// Best effort: a use not recorded only lets the volume go sooner.
		OnUse: func(checkout string) { _ = workspaceUses(home).Touch(checkout) },
		Lock: func(checkout string) (func(), error) {
			return (store.FS{}).Lock(sessionLockPath(home, checkout))
		},
	}
}
