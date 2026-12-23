package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wo658/redpact/internal/checkout"
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
)

// BaseAppPort is the port a base branch app listens on in its container;
// the app gets it as PORT and {port}.
const BaseAppPort = 8080

// BaseAppFollowEvery is how often the runtime checks whether a base
// branch moved.
const BaseAppFollowEvery = 30 * time.Second

// ErrBaseAppNoRepo: the folder is in no Git repository.
var ErrBaseAppNoRepo = errors.New("not in a Git repository")

// The app runs in the background of its container; its process ID and
// output are kept in these files there, to tell whether it still runs and
// why it stopped.
const (
	baseAppPID = "/tmp/redpact-app.pid"
	baseAppLog = "/tmp/redpact-app.log"
)

// BaseAppRefs reads a repository's base branch; *Baseline is one.
type BaseAppRefs interface {
	Ref(ctx context.Context, root string) (Ref, error)
}

// BaseAppGit finds a folder's repository and keeps a worktree at a
// commit; git.CLI is one.
type BaseAppGit interface {
	Checkout(ctx context.Context, dir string) (repo, branch string, err error)
	Detached(ctx context.Context, repo, path, commit string) error
}

// BaseAppEngine runs the app's container; docker.Docker is one.
type BaseAppEngine interface {
	EnsureNetwork(ctx context.Context, name string, labels map[string]string) error
	EnsureVolume(ctx context.Context, name string, labels map[string]string) error
	StartIdle(ctx context.Context, spec docker.IdleSpec) (string, error)
	ExecShell(ctx context.Context, id, dir string, env []string, line string, out io.Writer) (int, error)
	Containers(ctx context.Context, labels map[string]string) ([]docker.Container, error)
	Remove(ctx context.Context, id string) error
}

// BaseAppDeps starts the services an app uses; *Services is one.
type BaseAppDeps interface {
	AppDeps(ctx context.Context, root string) (AppDeps, error)
	Start(ctx context.Context, req ServiceRequest) (Started, func(), error)
}

// BaseAppWants keeps which repositories want their base app running, so a
// new runtime starts them again; store.BaseApps is one.
type BaseAppWants interface {
	Want(repo string) error
	Unwant(repo string) error
	Wanted() ([]string, error)
}

// BaseAppFiles reads a file of a worktree.
type BaseAppFiles interface {
	ReadFile(path string) ([]byte, error)
}

// BaseAppHTTP asks an app over HTTP; PortChecker is one.
type BaseAppHTTP interface {
	Get(ctx context.Context, url string) (int, error)
}

// BaseApps keeps each wanted repository's app running in a container at
// the tip of its base branch, for people and agents to look at. When the
// base branch moves it prepares the new commit beside the running app and
// swaps them once the new one answers, so the app stays reachable at the
// same address; a commit that fails leaves the old app running.
type BaseApps struct {
	Refs   BaseAppRefs
	Git    BaseAppGit
	Files  BaseAppFiles
	Engine BaseAppEngine
	// Copy copies the worktree at root into the container id's workspace.
	Copy func(ctx context.Context, id, root string, include []string) error
	Deps BaseAppDeps
	// Locals, when set, gives an app its repository's local values.
	Locals Locals
	Wants  BaseAppWants
	Ports  BaseAppPorts
	HTTP   BaseAppHTTP
	Clock  evidence.Clock
	Events evidence.Publisher
	// Home is the data folder's ID, on every name and label.
	Home string
	// Dir holds one worktree per repository at the commit last prepared.
	Dir string
	// PortHost is where published ports are reached.
	PortHost string
	// ReadyTimeout bounds how long an app without its own ready.timeout
	// may take to answer; zero means config.DefaultReadyTimeout.
	ReadyTimeout time.Duration
	// Poll paces readiness checks; zero means half a second.
	Poll time.Duration
	// Log receives what went wrong in the background; nil discards it.
	Log io.Writer
	// Listen opens a port of 127.0.0.1; nil opens a real one.
	Listen func(port int) (net.Listener, error)
	// Go runs a preparation; nil runs it in a goroutine.
	Go func(func())

	mu sync.Mutex
	// ctx lives as long as the runtime; preparations run under it.
	ctx context.Context
	// closed: the runtime is stopping and opens no more addresses.
	closed bool
	apps   map[string]*baseApp
	busy   map[string]*sync.Mutex
}

// baseApp is one wanted repository's app.
type baseApp struct {
	repo, branch, project string
	// front is the app's address, open from its first preparation until
	// it is stopped.
	front *front
	live  *baseLive
	next  *baseTry
}

// baseLive is an app that answers at target, its container's published
// host and port.
type baseLive struct {
	commit, target string
	started        time.Time
	stop           func()
}

// baseTry is a commit being prepared, or the last one that failed.
type baseTry struct {
	commit string
	state  checkout.BaseAppState
	detail string
	cancel context.CancelFunc
}

// Start wants the base app of the repository holding root and starts
// preparing it unless it runs at the base branch's tip already. A commit
// that failed is tried again.
func (s *BaseApps) Start(ctx context.Context, root string) (checkout.BaseApp, error) {
	repo, err := s.repoOf(ctx, root)
	if err != nil {
		return checkout.BaseApp{}, err
	}
	if err := s.Wants.Want(repo); err != nil {
		return checkout.BaseApp{}, err
	}
	s.follow(ctx, repo, true)
	return s.view(repo), nil
}

// Stop stops the base app of the repository holding root and forgets that
// it was wanted.
func (s *BaseApps) Stop(ctx context.Context, root string) (checkout.BaseApp, error) {
	repo, err := s.repoOf(ctx, root)
	if err != nil {
		return checkout.BaseApp{}, err
	}
	if err := s.Wants.Unwant(repo); err != nil {
		return checkout.BaseApp{}, err
	}
	s.mu.Lock()
	app := s.apps[repo]
	delete(s.apps, repo)
	s.mu.Unlock()
	project := ""
	if app != nil {
		project = app.project
		if app.next != nil && app.next.cancel != nil {
			app.next.cancel()
		}
		if app.live != nil {
			app.live.stop()
		}
		if app.front != nil {
			app.front.close()
		}
	}
	// What a crashed runtime or a canceled preparation left goes too.
	s.remove(ctx, map[string]string{docker.LabelBaseApp: evidence.RepoID(repo)})
	s.publish(project)
	return s.view(repo), nil
}

// Get returns the base app of the repository holding root.
func (s *BaseApps) Get(ctx context.Context, root string) (checkout.BaseApp, error) {
	repo, err := s.repoOf(ctx, root)
	if err != nil {
		return checkout.BaseApp{}, err
	}
	return s.view(repo), nil
}

// Follow prepares the base branch's new tip for every wanted repository
// whose base branch moved since its app was prepared.
func (s *BaseApps) Follow(ctx context.Context) {
	wanted, err := s.Wants.Wanted()
	if err != nil {
		s.logf("cannot read the wanted base apps: %v", err)
		return
	}
	for _, repo := range wanted {
		s.follow(ctx, repo, false)
	}
}

// FollowLoop calls Follow on every tick until ctx ends.
func (s *BaseApps) FollowLoop(ctx context.Context, tick <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick:
			s.Follow(ctx)
		}
	}
}

// Resume starts what a new runtime keeps: it takes over the apps a
// runtime before it left running at their base branch's tip, removes
// every other base app container, and prepares the rest. Preparations
// live as long as ctx.
func (s *BaseApps) Resume(ctx context.Context) {
	s.mu.Lock()
	s.ctx = ctx
	s.mu.Unlock()
	wanted, err := s.Wants.Wanted()
	if err != nil {
		s.logf("cannot read the wanted base apps: %v", err)
	}
	apps, err := s.Engine.Containers(ctx, map[string]string{docker.LabelHome: s.Home, docker.LabelKind: docker.KindBaseApp})
	if err != nil {
		// Without Docker nothing was left running; say so only when an
		// app is wanted.
		if len(wanted) > 0 {
			s.logf("cannot list the base app containers: %v", err)
		}
		return
	}
	kept := map[string]bool{}
	for _, repo := range wanted {
		ref, err := s.Refs.Ref(ctx, repo)
		if err != nil || ref.Commit == "" {
			continue
		}
		id := evidence.RepoID(repo)
		for _, c := range apps {
			if c.Labels[docker.LabelBaseApp] != id || c.Labels[docker.LabelCommit] != ref.Commit || c.State != "running" {
				continue
			}
			target := s.target(c.Ports[BaseAppPort])
			if c.Ports[BaseAppPort] == 0 {
				continue
			}
			if _, err := s.HTTP.Get(ctx, "http://"+target); err != nil {
				continue
			}
			deps, _ := s.Deps.AppDeps(ctx, repo)
			commit := ref.Commit
			s.mu.Lock()
			address, err := s.openFront(repo, id)
			if err != nil {
				s.mu.Unlock()
				// Preparing it again below says why it has no address.
				break
			}
			address.point(target)
			app := s.app(repo)
			app.front = address
			app.branch, app.project = ref.Branch, deps.Project
			app.live = &baseLive{commit: commit, target: target, started: c.CreatedAt, stop: func() {
				s.remove(context.Background(), map[string]string{docker.LabelBaseApp: id, docker.LabelCommit: commit})
			}}
			s.mu.Unlock()
			kept[id+"/"+commit] = true
			break
		}
	}
	all, err := s.Engine.Containers(ctx, map[string]string{docker.LabelHome: s.Home})
	if err != nil {
		s.logf("cannot list the base app containers: %v", err)
		return
	}
	for _, c := range all {
		id := c.Labels[docker.LabelBaseApp]
		if id == "" || kept[id+"/"+c.Labels[docker.LabelCommit]] {
			continue
		}
		if err := s.Engine.Remove(ctx, c.ID); err != nil {
			s.logf("cannot remove base app container %s: %v", c.ID, err)
		}
	}
	s.Follow(ctx)
}

// follow starts preparing repo's base branch tip unless its app runs it
// already or it is being prepared. A tip that failed is tried again only
// when retry is set.
func (s *BaseApps) follow(ctx context.Context, repo string, retry bool) {
	ref, err := s.Refs.Ref(ctx, repo)
	var project string
	s.mu.Lock()
	known := s.apps[repo] != nil
	s.mu.Unlock()
	if !known {
		deps, _ := s.Deps.AppDeps(ctx, repo)
		project = deps.Project
	}

	s.mu.Lock()
	app := s.app(repo)
	if !known {
		app.project = project
	}
	project = app.project
	if err == nil && ref.Commit == "" {
		err = errors.New("the repository has no base branch")
	}
	if err != nil {
		if app.next != nil && app.next.state == checkout.BaseAppStateFailed && app.next.detail == err.Error() {
			s.mu.Unlock()
			return
		}
		if app.next != nil && app.next.cancel != nil {
			app.next.cancel()
		}
		app.next = &baseTry{state: checkout.BaseAppStateFailed, detail: err.Error()}
		s.mu.Unlock()
		s.publish(project)
		return
	}
	app.branch = ref.Branch
	if app.live != nil && app.live.commit == ref.Commit {
		app.next = nil
		s.mu.Unlock()
		return
	}
	if next := app.next; next != nil && next.commit == ref.Commit && (next.state == checkout.BaseAppStateStarting || !retry) {
		s.mu.Unlock()
		return
	}
	if app.next != nil && app.next.cancel != nil {
		app.next.cancel()
	}
	tctx, cancel := context.WithCancel(s.parent(ctx))
	try := &baseTry{commit: ref.Commit, state: checkout.BaseAppStateStarting, cancel: cancel}
	app.next = try
	s.mu.Unlock()
	s.publish(project)

	run := func() { s.run(tctx, app, try, ref) }
	if s.Go != nil {
		s.Go(run)
		return
	}
	go run()
}

// parent is what preparations asked for by ctx run under; s.mu is held.
func (s *BaseApps) parent(ctx context.Context) context.Context {
	if s.ctx != nil {
		return s.ctx
	}
	return context.WithoutCancel(ctx)
}

// lifetime is parent for a caller without the lock.
func (s *BaseApps) lifetime(ctx context.Context) context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.parent(ctx)
}

// run prepares try and, once its app answers, puts it in place of the
// running one.
func (s *BaseApps) run(ctx context.Context, app *baseApp, try *baseTry, ref Ref) {
	defer try.cancel()
	// The address comes first, so a port that cannot be opened is known
	// before a long build.
	err := s.address(app)
	var live *baseLive
	if err == nil {
		live, err = s.prepare(ctx, ref)
	}
	s.mu.Lock()
	if s.closed || s.apps[app.repo] != app || app.next != try {
		// Stopped, or a newer tip took its place, or the runtime ends.
		s.mu.Unlock()
		if live != nil {
			live.stop()
		}
		return
	}
	if err != nil {
		try.state, try.detail, try.cancel = checkout.BaseAppStateFailed, err.Error(), nil
		s.mu.Unlock()
		s.logf("base app of %s at %s: %v", app.repo, short(ref.Commit), err)
		s.publish(app.project)
		return
	}
	old := app.live
	app.live, app.next = live, nil
	app.front.point(live.target)
	s.mu.Unlock()
	if old != nil {
		old.stop()
	}
	s.publish(app.project)
}

// address opens app's address unless it is open or app was stopped.
func (s *BaseApps) address(app *baseApp) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if app.front != nil || s.apps[app.repo] != app {
		return nil
	}
	opened, err := s.openFront(app.repo, evidence.RepoID(app.repo))
	if err != nil {
		return err
	}
	app.front = opened
	return nil
}

// prepare checks the commit out and launches its app. On error nothing it
// started is left.
func (s *BaseApps) prepare(ctx context.Context, ref Ref) (*baseLive, error) {
	id := evidence.RepoID(ref.Repo)
	lock := s.lock(id)
	lock.Lock()
	defer lock.Unlock()

	dir := filepath.Join(s.Dir, "app-"+id)
	if err := s.Git.Detached(ctx, ref.Repo, dir, ref.Commit); err != nil {
		return nil, fmt.Errorf("cannot check %s out: %w", short(ref.Commit), err)
	}
	marks := map[string]string{docker.LabelBaseApp: id, docker.LabelCommit: ref.Commit}
	target, stop, err := s.launch(ctx, appLaunch{
		dir: dir, source: ref.Repo, repo: id, at: " at " + short(ref.Commit),
		name: docker.BaseAppContainer(s.Home, id, ref.Commit), kind: docker.KindBaseApp, marks: marks,
		services: func(ctx context.Context, req ServiceRequest) (Started, func(), error) {
			req.Labels = maps.Clone(marks)
			return s.Deps.Start(ctx, req)
		},
	})
	if err != nil {
		return nil, err
	}
	return &baseLive{commit: ref.Commit, target: target, started: s.Clock.Now(), stop: stop}, nil
}

// appLaunch is one app to run in a container of its own.
type appLaunch struct {
	// dir holds the files it runs from. source is its repository, whose
	// local values it gets, and repo that repository's ID.
	dir, source, repo string
	// at says which settings an error is about, such as " at 1a2b3c4".
	at string
	// name and kind are the container's; marks tell everything it starts
	// from other apps, and labels are more for the container alone.
	name, kind    string
	marks, labels map[string]string
	// services starts what the app uses.
	services func(ctx context.Context, req ServiceRequest) (Started, func(), error)
}

// readAppSettings reads the settings of the files in dir.
func (s *BaseApps) readAppSettings(dir, at string) (config.Settings, error) {
	data, err := s.Files.ReadFile(filepath.Join(dir, config.SettingsFile))
	if err != nil {
		return config.Settings{}, fmt.Errorf("cannot read the settings%s: %w", at, err)
	}
	settings, _, err := config.Parse(data)
	if err != nil {
		return config.Settings{}, fmt.Errorf("the settings%s: %w", at, err)
	}
	return settings, nil
}

// localsOf returns the local values of the repository repo.
func (s *BaseApps) localsOf(ctx context.Context, repo string) (map[string]string, error) {
	if s.Locals == nil {
		return nil, nil
	}
	locals, err := s.Locals.Values(ctx, repo)
	if err != nil {
		return nil, fmt.Errorf("cannot read this repository's local values: %w", err)
	}
	return locals, nil
}

// launch starts an app's services and a container from its workspace
// image, builds and starts the app there and waits until it answers. It
// returns the app's host and port and what stops it. On error nothing it started
// is left.
func (s *BaseApps) launch(ctx context.Context, l appLaunch) (string, func(), error) {
	settings, err := s.readAppSettings(l.dir, l.at)
	if err != nil {
		return "", nil, err
	}
	app, ws := settings.App, settings.Workspace
	switch {
	case app == nil:
		return "", nil, fmt.Errorf("the settings%s have no app", l.at)
	case ws == nil:
		return "", nil, fmt.Errorf("the settings%s have no workspace, so the app has no image to run in", l.at)
	}
	deps, err := s.Deps.AppDeps(ctx, l.dir)
	if err != nil {
		return "", nil, err
	}

	locals, err := s.localsOf(ctx, l.source)
	if err != nil {
		return "", nil, err
	}

	var stopDeps func()
	stop := func() {
		if stopDeps != nil {
			stopDeps()
		}
		s.remove(context.WithoutCancel(ctx), l.marks)
	}
	fail := func(err error) (string, func(), error) {
		stop()
		return "", nil, err
	}
	network := docker.Network(s.Home)
	if err := s.Engine.EnsureNetwork(ctx, network, map[string]string{docker.LabelHome: s.Home, docker.LabelKind: docker.KindNetwork}); err != nil {
		return "", nil, err
	}
	// As for a test, what the services export wins over local values, and
	// the env of the settings and the project entry over both.
	given := map[string]string{}
	maps.Copy(given, locals)
	if len(deps.Uses) > 0 {
		started, stopped, err := l.services(ctx, ServiceRequest{Root: l.dir, Uses: deps.Uses, Locals: locals, Network: network, Out: io.Discard})
		if err != nil {
			return fail(fmt.Errorf("cannot start the services the app uses: %w", err))
		}
		stopDeps = stopped
		maps.Copy(given, started.Env)
	}

	labels := map[string]string{docker.LabelHome: s.Home, docker.LabelKind: l.kind}
	maps.Copy(labels, l.marks)
	maps.Copy(labels, l.labels)
	spec := docker.IdleSpec{Name: l.name, Image: ws.Image, Network: network,
		Volumes: map[string]string{}, Labels: labels, Docker: ws.Docker, Ports: []int{BaseAppPort}}
	for _, p := range ws.Cache {
		name := docker.CacheVolume(s.Home, l.repo, p)
		if err := s.Engine.EnsureVolume(ctx, name, map[string]string{docker.LabelHome: s.Home, docker.LabelKind: docker.KindCache, docker.LabelRepo: l.repo}); err != nil {
			return fail(err)
		}
		spec.Volumes[name] = p
	}
	// A container of this name is one an earlier try left.
	earlier := maps.Clone(l.marks)
	earlier[docker.LabelKind] = l.kind
	s.remove(ctx, earlier)
	cid, err := s.Engine.StartIdle(ctx, spec)
	if err != nil {
		if cid != "" {
			_ = s.Engine.Remove(context.WithoutCancel(ctx), cid)
		}
		return fail(fmt.Errorf("cannot start the container (%s): %w", ws.Image, err))
	}
	// The image need not have the folder a run's volume would make.
	if code, err := s.Engine.ExecShell(ctx, cid, "/", nil, "mkdir -p "+config.WorkspaceDir, io.Discard); err != nil || code != 0 {
		return fail(fmt.Errorf("cannot make %s in the container (exit %d): %v", config.WorkspaceDir, code, err))
	}
	if err := s.Copy(ctx, cid, l.dir, ws.Include); err != nil {
		return fail(fmt.Errorf("cannot copy the files%s into the container: %w", l.at, err))
	}

	workdir := path.Join(config.WorkspaceDir, app.Dir)
	if app.Build != "" {
		env, err := appEnv(nil, given, app.Env, deps.Env, config.Endpoint{Host: "0.0.0.0"})
		if err != nil {
			return fail(err)
		}
		out := newTail(locals)
		bctx, cancel := context.WithTimeout(ctx, BuildTimeout)
		code, err := s.Engine.ExecShell(bctx, cid, workdir, env, app.Build, out)
		cancel()
		switch {
		case err != nil:
			return fail(fmt.Errorf("the build: %w", err))
		case code != 0:
			return fail(fmt.Errorf("the build exited with code %d:\n%s", code, out.String()))
		}
	}
	env, err := appEnv(nil, given, app.Env, deps.Env, config.Endpoint{Host: "0.0.0.0", Port: BaseAppPort})
	if err != nil {
		return fail(err)
	}
	if code, err := s.Engine.ExecShell(ctx, cid, workdir, env, launchInBackground(app.Command), io.Discard); err != nil || code != 0 {
		return fail(fmt.Errorf("cannot start the app (exit %d): %v", code, err))
	}

	found, err := s.Engine.Containers(ctx, labels)
	if err != nil {
		return fail(err)
	}
	port := 0
	for _, c := range found {
		if c.ID == cid {
			port = c.Ports[BaseAppPort]
		}
	}
	if port == 0 {
		return fail(fmt.Errorf("docker published no port for %d", BaseAppPort))
	}
	target := s.target(port)
	if err := s.waitReady(ctx, cid, "http://"+target, app, locals); err != nil {
		return fail(err)
	}
	return target, stop, nil
}

// waitReady waits until the app answers on its ready path, or on any path
// with any status when it names none. locals are hidden in the log of an
// app that exits.
func (s *BaseApps) waitReady(ctx context.Context, cid, url string, app *config.App, locals map[string]string) error {
	timeout := app.ReadyTimeout
	if timeout <= 0 {
		timeout = s.ReadyTimeout
	}
	if timeout <= 0 {
		timeout = config.DefaultReadyTimeout
	}
	poll := s.Poll
	if poll <= 0 {
		poll = 500 * time.Millisecond
	}
	check := url + app.ReadyPath
	if app.ReadyPath == "" {
		check = url + "/"
	}
	deadline := time.Now().Add(timeout)
	for {
		log, exited, err := s.exited(ctx, cid, locals)
		if err != nil {
			return err
		}
		if exited {
			return fmt.Errorf("the app exited before it was ready:\n%s", log)
		}
		status, err := s.HTTP.Get(ctx, check)
		if err == nil && (app.ReadyPath == "" || status < 400) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the app did not answer at %s within %s", check, timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(poll):
		}
	}
}

// exited reports whether the app of the container cid ended, with its last
// log lines, locals hidden in them, when it did.
func (s *BaseApps) exited(ctx context.Context, cid string, locals map[string]string) (string, bool, error) {
	code, err := s.Engine.ExecShell(ctx, cid, "/", nil, `kill -0 "$(cat `+baseAppPID+`)"`, io.Discard)
	if err != nil || code == 0 {
		return "", false, err
	}
	// The whole log is read, since its last lines alone could start inside
	// a value and show the rest.
	log := newTail(locals)
	_, _ = s.Engine.ExecShell(ctx, cid, "/", nil, "cat "+baseAppLog, log)
	return strings.TrimSpace(log.String()), true, nil
}

// launchInBackground is the shell line that starts command and returns,
// leaving it running in the container with its output and process ID in
// files.
func launchInBackground(command string) string {
	quoted := "'" + strings.ReplaceAll(command, "'", `'\''`) + "'"
	return "nohup sh -c " + quoted + " > " + baseAppLog + " 2>&1 < /dev/null & echo $! > " + baseAppPID
}

// view is repo's app as the API shows it.
func (s *BaseApps) view(repo string) checkout.BaseApp {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := checkout.BaseApp{RepoID: evidence.RepoID(repo), Repo: repo, State: checkout.BaseAppStateStopped}
	app := s.apps[repo]
	if app == nil {
		return out
	}
	out.Branch = app.branch
	switch {
	case app.live != nil:
		started := app.live.started
		out.State, out.Commit = checkout.BaseAppStateRunning, app.live.commit
		if app.front != nil {
			out.URL = baseAppURL(app.front.port)
		}
		if !started.IsZero() {
			out.StartedAt = &started
		}
		if app.next != nil {
			out.Update = &checkout.BaseAppUpdate{Commit: app.next.commit, State: app.next.state, Detail: app.next.detail}
		}
	case app.next != nil:
		out.State, out.Commit, out.Detail = app.next.state, app.next.commit, app.next.detail
	default:
		out.State = checkout.BaseAppStateStarting
	}
	return out
}

// app returns repo's record, made if there is none; s.mu is held.
func (s *BaseApps) app(repo string) *baseApp {
	if s.apps == nil {
		s.apps = map[string]*baseApp{}
	}
	app, ok := s.apps[repo]
	if !ok {
		app = &baseApp{repo: repo}
		s.apps[repo] = app
	}
	return app
}

// lock is the lock of a repository's worktree: one preparation uses it
// at a time.
func (s *BaseApps) lock(id string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy == nil {
		s.busy = map[string]*sync.Mutex{}
	}
	l, ok := s.busy[id]
	if !ok {
		l = &sync.Mutex{}
		s.busy[id] = l
	}
	return l
}

func (s *BaseApps) repoOf(ctx context.Context, root string) (string, error) {
	repo, _, err := s.Git.Checkout(ctx, root)
	if err != nil || repo == "" {
		return "", fmt.Errorf("%w: %s", ErrBaseAppNoRepo, root)
	}
	return repo, nil
}

// remove removes the containers of this data folder carrying labels.
func (s *BaseApps) remove(ctx context.Context, labels map[string]string) {
	all := map[string]string{docker.LabelHome: s.Home}
	maps.Copy(all, labels)
	found, err := s.Engine.Containers(ctx, all)
	if err != nil {
		s.logf("cannot list base app containers: %v", err)
		return
	}
	for _, c := range found {
		if err := s.Engine.Remove(ctx, c.ID); err != nil {
			s.logf("cannot remove base app container %s: %v", c.ID, err)
		}
	}
}

// target is where a published port is reached.
func (s *BaseApps) target(port int) string {
	host := s.PortHost
	if host == "" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}

func (s *BaseApps) publish(project string) {
	if s.Events == nil {
		return
	}
	s.Events.Publish(evidence.Event{Type: evidence.StackChanged, At: s.Clock.Now(), ProjectID: project})
}

func (s *BaseApps) logf(format string, args ...any) {
	if s.Log != nil {
		fmt.Fprintf(s.Log, "redpact: "+format+"\n", args...)
	}
}

// tail keeps the last lines written to it, with local values hidden before
// anything is cut.
type tail struct {
	buf  []byte
	mask *evidence.Masker
}

const tailLines = 20

func newTail(locals map[string]string) *tail {
	return &tail{mask: evidence.NewMasker(slices.Collect(maps.Values(locals)))}
}

func (t *tail) Write(p []byte) (int, error) {
	t.buf = append(t.buf, t.mask.Write(p)...)
	if len(t.buf) > 64<<10 {
		t.buf = t.buf[len(t.buf)-32<<10:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.buf = append(t.buf, t.mask.Flush()...)
	lines := strings.Split(strings.TrimRight(string(t.buf), "\n"), "\n")
	if len(lines) > tailLines {
		lines = lines[len(lines)-tailLines:]
	}
	return strings.Join(lines, "\n")
}
