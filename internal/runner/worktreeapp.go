package runner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sync"

	"github.com/wo658/redpact/internal/checkout"
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
)

// WorktreeApps runs a repository's app in a container from the files a
// worktree holds now, committed or not, for a person to try the change.
// Starting it again takes the files as they are then. The container belongs
// to the worktree's session: the sweep stops it once unused and removes it
// with the worktree.
type WorktreeApps struct {
	// Apps launches the container, as it does for a base branch.
	Apps *BaseApps
	// Lock holds a checkout's session, whose services the app shares,
	// while they start.
	Lock func(checkout string) (func(), error)
	Uses WorkspaceUses

	mu    sync.Mutex
	tries map[string]*appTry
}

// appTry is an app being started, or the last start that failed. A
// running app is known by its container alone, so it outlives the runtime.
type appTry struct {
	state  checkout.BaseAppState
	detail string
	cancel context.CancelFunc
}

// Get returns the app of the worktree at root.
func (s *WorktreeApps) Get(ctx context.Context, root string) (checkout.WorktreeApp, error) {
	out := checkout.WorktreeApp{State: checkout.BaseAppStateStopped}
	settings, err := s.Apps.readAppSettings(root, "")
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Declared = settings.App != nil && settings.Workspace != nil
	id := evidence.CheckoutID(root)
	s.mu.Lock()
	if try := s.tries[id]; try != nil {
		out.State, out.Detail = try.state, try.detail
		s.mu.Unlock()
		return out, nil
	}
	s.mu.Unlock()
	if !out.Declared {
		return out, nil
	}
	found, err := s.Apps.Engine.Containers(ctx, s.marks(id))
	if err != nil {
		return out, err
	}
	for _, c := range found {
		if c.State != "running" || c.Ports[BaseAppPort] == 0 {
			continue
		}
		// Its log can show local values, so there is none without them.
		locals, err := s.localsOf(ctx, root)
		if err != nil {
			return out, err
		}
		log, exited, err := s.Apps.exited(ctx, c.ID, locals)
		if err != nil {
			return out, err
		}
		if exited {
			out.State, out.Detail = checkout.BaseAppStateFailed, "the app exited:\n"+log
			return out, nil
		}
		out.State, out.URL = checkout.BaseAppStateRunning, "http://"+s.Apps.target(c.Ports[BaseAppPort])
		if !c.CreatedAt.IsZero() {
			out.StartedAt = &c.CreatedAt
		}
	}
	return out, nil
}

func (s *WorktreeApps) localsOf(ctx context.Context, root string) (map[string]string, error) {
	repo, err := s.Apps.repoOf(ctx, root)
	if err != nil {
		return nil, err
	}
	return s.Apps.localsOf(ctx, repo)
}

// Start runs the app from the worktree's files as they are now, in place
// of one that runs, and returns while it is being built.
func (s *WorktreeApps) Start(ctx context.Context, root string) (checkout.WorktreeApp, error) {
	id := evidence.CheckoutID(root)
	repo, err := s.Apps.repoOf(ctx, root)
	if err != nil {
		return checkout.WorktreeApp{}, err
	}
	s.mu.Lock()
	if try := s.tries[id]; try != nil && try.state == checkout.BaseAppStateStarting {
		s.mu.Unlock()
		return s.Get(ctx, root)
	}
	tctx, cancel := context.WithCancel(s.Apps.lifetime(ctx))
	try := &appTry{state: checkout.BaseAppStateStarting, cancel: cancel}
	if s.tries == nil {
		s.tries = map[string]*appTry{}
	}
	s.tries[id] = try
	s.mu.Unlock()
	s.publish(ctx, root)

	run := func() { s.run(tctx, try, id, root, repo) }
	if s.Apps.Go != nil {
		s.Apps.Go(run)
	} else {
		go run()
	}
	return s.Get(ctx, root)
}

// Stop stops the app of the worktree at root; the services it shares with
// the session keep running.
func (s *WorktreeApps) Stop(ctx context.Context, root string) (checkout.WorktreeApp, error) {
	id := evidence.CheckoutID(root)
	s.mu.Lock()
	if try := s.tries[id]; try != nil {
		try.cancel()
		delete(s.tries, id)
	}
	s.mu.Unlock()
	s.Apps.remove(ctx, s.marks(id))
	s.publish(ctx, root)
	return s.Get(ctx, root)
}

// marks tell a worktree's app from every other container.
func (s *WorktreeApps) marks(id string) map[string]string {
	return map[string]string{docker.LabelHome: s.Apps.Home, docker.LabelKind: docker.KindApp, docker.LabelCheckout: id}
}

func (s *WorktreeApps) run(ctx context.Context, try *appTry, id, root, repo string) {
	defer try.cancel()
	// A start asked for right after a stop waits until the stopped one has
	// removed what it made; both use one container name.
	lock := s.Apps.lock("app-" + id)
	lock.Lock()
	defer lock.Unlock()
	if ctx.Err() != nil {
		return
	}
	// The sweep must not take the app for one left unused.
	s.touch(id)
	_, stop, err := s.Apps.launch(ctx, appLaunch{
		dir: root, source: repo, repo: evidence.RepoID(repo),
		name: docker.AppContainer(s.Apps.Home, id), kind: docker.KindApp, marks: s.marks(id),
		labels: map[string]string{docker.LabelWorktree: root, docker.LabelKeep: string(config.KeepSession)},
		services: func(ctx context.Context, req ServiceRequest) (Started, func(), error) {
			unlock, err := s.Lock(id)
			if err != nil {
				return Started{}, nil, fmt.Errorf("the worktree's session: %w", err)
			}
			defer unlock()
			req.Keep = true
			return s.Apps.Deps.Start(ctx, req)
		},
	})
	s.touch(id)
	s.mu.Lock()
	current := s.tries[id] == try
	switch {
	case !current:
	case err != nil:
		try.state, try.detail = checkout.BaseAppStateFailed, err.Error()
	default:
		delete(s.tries, id)
	}
	s.mu.Unlock()
	if !current && stop != nil {
		stop()
	}
	if err != nil && current {
		s.Apps.logf("app of %s: %v", root, err)
	}
	s.publish(ctx, root)
}

// touch records a use; best effort, since one not recorded only stops the
// app sooner.
func (s *WorktreeApps) touch(id string) {
	_ = s.Uses.Touch(id)
}

func (s *WorktreeApps) publish(ctx context.Context, root string) {
	deps, _ := s.Apps.Deps.AppDeps(ctx, root)
	s.Apps.publish(deps.Project)
}
