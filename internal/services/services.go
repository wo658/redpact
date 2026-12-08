// Package services starts what a test names with uses, from the project
// list its repository belongs to, and stops it when the test ends.
package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/environ"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/resource"
)

// Lists reads the project lists kept on this machine.
type Lists interface {
	ListNames() ([]string, error)
	LoadList(name string) ([]byte, error)
}

// Git finds repositories and keeps a worktree at a commit.
type Git interface {
	// Checkout returns the main worktree of the repository dir is in.
	Checkout(ctx context.Context, dir string) (repo, branch string, err error)
	Base(ctx context.Context, repo string) (string, error)
	Resolve(ctx context.Context, dir, rev string) (string, error)
	Detached(ctx context.Context, repo, path, commit string) error
	TrackedFile(ctx context.Context, repo, commit, path string) ([]byte, bool, error)
}

// Files reads and writes files.
type Files interface {
	ReadFile(path string) ([]byte, error)
	ReadScript(root, path string) ([]byte, error)
	WriteFile(path string, data []byte) error
}

// Compose reads the services a Compose file defines.
type Compose interface {
	Read(ctx context.Context, path, root string) (config.ComposeFile, error)
}

// ContainerSpec is a container to start.
type ContainerSpec struct {
	Snapshot *Snapshot
	Image    string
	Command  []string
	Env      map[string]string
	Ports    []int
	Mounts   []config.Mount
	Labels   map[string]string
	// Network, when set, is the network the container joins.
	Network string
}

// Snapshot prepares the initial data of a newly created service.
type Snapshot struct {
	Run    string `json:"-"`
	Volume string
	Script []byte
	Ready  []string
	// Cache identifies the service whose base archive can be shared.
	// Changed worktree inputs are prepared privately.
	Cache   string
	Private bool
}

// Container is a started container.
type Container struct {
	Reused bool
	ID     string
	// Name is its host name on its network.
	Name string
	// Ports maps each container port to the host port it is published on.
	Ports map[int]int
}

// Locks serialises work on a folder across processes: runs of the runtime,
// `redpact test` and `redpact setup check` share the app worktrees.
type Locks interface {
	// Lock waits for the lock at path and returns its release.
	Lock(path string) (func(), error)
}

// Containers starts and removes containers.
type Containers interface {
	Start(ctx context.Context, spec ContainerSpec) (Container, error)
	Exec(ctx context.Context, id string, cmd []string) (int, error)
	Running(ctx context.Context, id string) (bool, error)
	Logs(ctx context.Context, id string, lines int) string
	Remove(ctx context.Context, id string) error
}

// Process is a command running in the background.
type Process interface {
	// Exited is closed once the command has ended.
	Exited() <-chan struct{}
	ExitCode() int
	// Stop stops the command and everything it started, and waits for it.
	Stop()
}

// Shell runs commands on this machine. A nil env inherits the shell's own.
type Shell interface {
	Run(ctx context.Context, dir, line string, env []string, out io.Writer) (int, error)
	Start(dir, line string, env []string, out io.Writer) (Process, error)
}

// Network checks that a service accepts connections.
type Network interface {
	FreePort() (int, error)
	Dial(ctx context.Context, host string, port int) error
	// Get returns the status code of an HTTP GET.
	Get(ctx context.Context, url string) (int, error)
}

// Service starts services. It is safe for concurrent use.
type Service struct {
	Lists      Lists
	Git        Git
	Files      Files
	Compose    Compose
	Containers Containers
	Shell      Shell
	Network    Network
	Locks      Locks
	// AppsDir holds a worktree per app and commit that another
	// repository's tests run.
	AppsDir string
	// Labels are put on every container, so they can be found again.
	Labels map[string]string
	// PortHost is where published container ports are reached.
	PortHost string
	// ReadyTimeout bounds how long a container or process may take to get
	// ready; zero means DefaultReadyTimeout.
	ReadyTimeout time.Duration
	// Now and Poll pace readiness checks; zero values use the clock and
	// half a second.
	Now  func() time.Time
	Poll time.Duration
	// OnChange, when set, hears which project's instances changed. It is
	// called without the lock held.
	OnChange func(project string)
	// BaseDir holds the base branch's worktrees, whose instances are
	// marked base.
	BaseDir string

	live instances
}

// DefaultReadyTimeout bounds how long a container may take to get ready.
const DefaultReadyTimeout = 60 * time.Second

// BuildTimeout bounds an app's build.
const BuildTimeout = 30 * time.Minute

// Request asks for the services a test names.
type Request struct {
	// Root is the worktree the test runs in.
	Root string
	Uses []string
	// Env is the caller's environment, the base of every app's.
	Env []string
	// Locals are the repository's local values; secrets come from them.
	Locals map[string]string
	// Out receives progress and the services' own output.
	Out io.Writer
	// Network, when set, is the network the test runs on:
	// containers join it and are reached at their container name and
	// their own port.
	Network string
	// Run is the run's ID, put on what lives for the run.
	Run  string
	Keep bool
}

// Started is what a test gets from its running services.
type Started struct {
	// Env holds what every started service exports.
	Env map[string]string
	// Names lists what was started, in start order.
	Names []string
}

type running struct {
	name    string
	exports map[string]string
	stop    func()
	// ep is where it listens, and commit the code an app of another
	// repository runs; both feed the instance record.
	ep     config.Endpoint
	commit string
}

// Start starts every service the request names and what those use, in
// order, and returns a stop function that stops them in reverse. On error
// whatever started is already stopped.
func (s *Service) Start(ctx context.Context, req Request) (Started, func(), error) {
	uses := make([]config.Use, 0, len(req.Uses))
	for _, u := range req.Uses {
		parsed, err := config.ParseUse(u)
		if err != nil {
			return Started{}, nil, err
		}
		uses = append(uses, parsed)
	}
	list, self, err := s.project(ctx, req.Root)
	if err != nil {
		return Started{}, nil, err
	}
	resolved, err := config.Resolve(list, uses, self)
	if err != nil {
		return Started{}, nil, fmt.Errorf("project %q: %w", list.Name, err)
	}
	if req.Network != "" {
		// Checked before anything starts, so a run that cannot work
		// leaves nothing to stop.
		for _, r := range resolved {
			if onHost(r) {
				return Started{}, nil, fmt.Errorf("%s runs as a process on this machine, which is not supported with workspace yet: a test in a container cannot reach it", r.Service.Name)
			}
		}
	}
	out := req.Out
	if out == nil {
		out = io.Discard
	}
	var started []running
	var ids []int
	stopAll := func() {
		for i, r := range slices.Backward(started) {
			r.stop()
			s.live.remove(ids[i])
		}
		s.changed(list.Name)
	}
	s.live.forget(list.Name, req.Root)
	byName := map[string]map[string]string{}
	for _, r := range config.Order(resolved) {
		// An external service starts nothing, so it has no instance.
		id := -1
		if r.Service.Kind != config.KindExternal {
			id = s.live.add(list.Name, r.Service.Name, req.Root, s.inBase(req.Root), s.now())
			s.changed(list.Name)
		}
		run, err := s.start(ctx, list, self, r, req, byName, out)
		if err != nil {
			// A canceled run did not fail; its instance just goes.
			if ctx.Err() == nil {
				s.live.fail(id, err.Error())
			}
			s.live.remove(id)
			stopAll()
			return Started{}, nil, fmt.Errorf("%s: %w", r.Service.Name, err)
		}
		s.live.run(id, run.ep, run.commit)
		s.changed(list.Name)
		byName[run.name] = run.exports
		started = append(started, run)
		ids = append(ids, id)
	}
	res := Started{Env: map[string]string{}}
	for _, r := range started {
		for k, v := range r.exports {
			res.Env[k] = v
		}
		res.Names = append(res.Names, r.name)
	}
	return res, stopAll, nil
}

// project finds the list the worktree's repository belongs to, and that
// repository's name in it.
func (s *Service) project(ctx context.Context, root string) (config.ServiceList, string, error) {
	repo, _, err := s.Git.Checkout(ctx, root)
	if err != nil {
		return config.ServiceList{}, "", err
	}
	names, err := s.Lists.ListNames()
	if err != nil {
		return config.ServiceList{}, "", err
	}
	// A list that no longer parses may well be another project's; it
	// only matters when no list has this repository.
	var unreadable []error
	for _, name := range names {
		data, err := s.Lists.LoadList(name)
		if err == nil {
			var list config.ServiceList
			list, err = config.ParseServiceList(data)
			if err == nil {
				if self, ok := s.member(ctx, list, repo); ok {
					return list, self, nil
				}
				continue
			}
		}
		unreadable = append(unreadable, fmt.Errorf("project %q could not be read: %w; check it again with `redpact project check`", name, err))
	}
	msg := fmt.Errorf("%s belongs to no project on this machine; set one up as `redpact guide setup` describes", repo)
	return config.ServiceList{}, "", errors.Join(append([]error{msg}, unreadable...)...)
}

// member returns the name repo has in list, if it is one of its
// repositories.
func (s *Service) member(ctx context.Context, list config.ServiceList, repo string) (string, bool) {
	for _, repoName := range slices.Sorted(maps.Keys(list.Repos)) {
		location := list.Repos[repoName]
		if !filepath.IsAbs(location) {
			continue
		}
		member, _, err := s.Git.Checkout(ctx, location)
		if err == nil && member == repo {
			return repoName, true
		}
	}
	return "", false
}

func (s *Service) start(ctx context.Context, list config.ServiceList, self string, r config.Resolved, req Request, byName map[string]map[string]string, out io.Writer) (running, error) {
	svc := r.Service
	switch {
	case svc.Kind == config.KindExternal:
		exports, _ := config.Exports(svc, r.Variant, config.Endpoint{})
		variant := config.PickVariant(svc, r.Variant)
		for _, name := range svc.Variants[variant].Secrets {
			v, ok := req.Locals[name]
			if !ok {
				return running{}, fmt.Errorf("secret %s is not set; ask the user to keep it with `redpact env set %s` in this repository", name, name)
			}
			exports[name] = v
		}
		return running{name: svc.Name, exports: exports, stop: func() {}}, nil
	case svc.Kind == config.KindApp:
		return s.startApp(ctx, list, r, req, byName, out)
	case svc.Kind == config.KindInline && svc.Provider == "process":
		return s.startProcess(ctx, svc, req, out)
	}
	// A test of the Compose file's own repository uses its worktree's
	// file, so a branch that changes it is tested with the change.
	root := list.Repos[svc.Repo]
	if svc.Repo == self {
		root = req.Root
	}
	spec, ready, err := s.containerSpec(ctx, root, svc)
	if err != nil {
		return running{}, err
	}
	if svc.Snapshot != nil {
		if root == "" {
			root = req.Root
		}
		seed, err := s.snapshot(ctx, list, svc, root, spec, ready)
		if err != nil {
			return running{}, err
		}
		seed.Run = req.Run
		spec.Snapshot = seed
	}
	return s.startContainer(ctx, list, svc, spec, ready, req, out)
}

// snapshot admits only inputs that match the committed base to the shared cache.
func (s *Service) snapshot(ctx context.Context, list config.ServiceList, svc config.Service, root string, spec ContainerSpec, ready []string) (*Snapshot, error) {
	if len(spec.Mounts) != 0 {
		return nil, errors.New("snapshot services cannot include host bind mounts; put seed data in the prepare script")
	}
	repo, _, err := s.Git.Checkout(ctx, root)
	if err != nil {
		return nil, err
	}
	base, err := s.Git.Base(ctx, repo)
	if err != nil {
		return nil, err
	}
	if base == "" {
		return nil, errors.New("snapshot requires a base branch")
	}
	commit, err := s.Git.Resolve(ctx, repo, base+"^{commit}")
	if err != nil {
		return nil, err
	}
	if commit == "" {
		return nil, fmt.Errorf("cannot resolve snapshot base %s", base)
	}
	seed := svc.Snapshot
	script, err := s.Files.ReadScript(root, seed.Prepare)
	if err != nil {
		return nil, fmt.Errorf("read snapshot prepare script: %w", err)
	}
	if len(script) == 0 {
		return nil, errors.New("snapshot prepare script is empty")
	}
	ns := evidence.RepoID(repo)
	out := &Snapshot{Volume: seed.Volume, Script: script, Ready: ready, Cache: filepath.Join(ns, list.Name, svc.Name), Private: true}
	baseScript, found, err := s.Git.TrackedFile(ctx, repo, commit, seed.Prepare)
	if err != nil {
		return nil, err
	}
	if !found || !bytes.Equal(baseScript, script) {
		return out, nil
	}
	if svc.Kind == config.KindCompose {
		dir := filepath.Join(filepath.Dir(s.AppsDir), "snapshot-sources", ns)
		unlock, err := s.Locks.Lock(dir + ".lock")
		if err != nil {
			return nil, err
		}
		defer unlock()
		if err := s.Git.Detached(ctx, repo, dir, commit); err != nil {
			return nil, err
		}
		baseSpec, baseReady, err := s.containerSpec(ctx, dir, svc)
		if err != nil || !reflect.DeepEqual(baseSpec, spec) || !slices.Equal(baseReady, ready) {
			return out, nil
		}
	}
	out.Private = false
	return out, nil
}

// onHost reports whether a service runs as a process on this machine
// rather than in a container: a process service or an app, the test's own
// included.
func onHost(r config.Resolved) bool {
	svc := r.Service
	return (svc.Kind == config.KindInline && svc.Provider == "process") || svc.Kind == config.KindApp
}

func (s *Service) containerSpec(ctx context.Context, root string, svc config.Service) (ContainerSpec, []string, error) {
	spec := ContainerSpec{Env: map[string]string{}}
	var ready []string
	if svc.Kind == config.KindCompose {
		file, err := s.Compose.Read(ctx, filepath.Join(root, svc.Path), root)
		if err != nil {
			return spec, nil, err
		}
		c, ok := file.Services[svc.ComposeService]
		if !ok {
			return spec, nil, fmt.Errorf("%s/%s has no service %q", svc.Repo, svc.Path, svc.ComposeService)
		}
		if err := config.CheckCompose(c); err != nil {
			return spec, nil, err
		}
		spec.Image, spec.Command, spec.Ports, spec.Mounts, ready = c.Image, c.Command, c.Ports, c.Mounts, c.Ready
		for k, v := range c.Env {
			spec.Env[k] = v
		}
	} else {
		spec.Image, spec.Ports = svc.Image, svc.Ports
		spec.Command = strings.Fields(svc.Command)
		if svc.Ready != "" {
			ready = []string{"sh", "-c", svc.Ready}
		}
	}
	for k, v := range svc.Env {
		spec.Env[k] = v
	}
	return spec, ready, nil
}

func (s *Service) startContainer(ctx context.Context, list config.ServiceList, svc config.Service, spec ContainerSpec, ready []string, req Request, out io.Writer) (running, error) {
	spec.Labels = map[string]string{
		resource.LabelKind:     resource.KindService,
		resource.LabelProject:  list.Name,
		resource.LabelService:  svc.Name,
		resource.LabelWorktree: req.Root,
		resource.LabelCheckout: evidence.CheckoutID(req.Root),
	}
	maps.Copy(spec.Labels, s.Labels)
	spec.Network = req.Network
	if req.Keep {
		spec.Labels[resource.LabelKeep] = string(config.KeepSession)
		data, err := json.Marshal(spec)
		if err != nil {
			return running{}, err
		}
		spec.Labels[resource.LabelSpec] = fmt.Sprintf("%x", sha256.Sum256(data))
	} else if req.Run != "" {
		spec.Labels[resource.LabelRun] = req.Run
	}
	fmt.Fprintf(out, "redpact: starting %s (%s)\n", svc.Name, spec.Image)
	c, err := s.Containers.Start(ctx, spec)
	if err != nil {
		return running{}, err
	}
	id := c.ID
	stop := func() { _ = s.Containers.Remove(context.WithoutCancel(ctx), id) }
	fail := func(err error) (running, error) {
		logs := s.Containers.Logs(context.WithoutCancel(ctx), id, 20)
		if !c.Reused {
			stop()
		}
		if logs != "" {
			return running{}, fmt.Errorf("%w; its last log lines:\n%s", err, logs)
		}
		return running{}, err
	}
	// Readiness is checked from this machine, on the published ports; a
	// test on the network reaches the container by name on its own ports.
	ep := config.Endpoint{Host: s.PortHost, Ports: c.Ports}
	if err := s.waitContainer(ctx, id, ready, ep); err != nil {
		return fail(err)
	}
	reach := ep
	if req.Network != "" {
		reach = config.Endpoint{Host: c.Name, Ports: map[int]int{}}
		for _, p := range spec.Ports {
			reach.Ports[p] = p
		}
	}
	exports, err := config.Exports(svc, "", reach)
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(out, "redpact: %s is ready\n", svc.Name)
	if req.Keep {
		stop = func() {}
	}
	return running{name: svc.Name, exports: exports, stop: stop, ep: ep}, nil
}

func (s *Service) waitContainer(ctx context.Context, id string, ready []string, ep config.Endpoint) error {
	return s.until(ctx, s.readyTimeout(), func(ctx context.Context) (bool, error) {
		up, err := s.Containers.Running(ctx, id)
		if err != nil {
			return false, err
		}
		if !up {
			return false, errors.New("the container exited")
		}
		if len(ready) > 0 {
			if code, err := s.Containers.Exec(ctx, id, ready); err != nil || code != 0 {
				return false, nil
			}
		}
		for _, port := range ep.Ports {
			if s.Network.Dial(ctx, ep.Host, port) != nil {
				return false, nil
			}
		}
		return true, nil
	})
}

func (s *Service) readyTimeout() time.Duration {
	if s.ReadyTimeout > 0 {
		return s.ReadyTimeout
	}
	return DefaultReadyTimeout
}

// until calls check until it reports done, fails, or the timeout passes. A
// check that blocks is canceled at the timeout.
func (s *Service) until(parent context.Context, timeout time.Duration, check func(context.Context) (bool, error)) error {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	notReady := fmt.Errorf("not ready after %s", timeout)
	now := s.Now
	if now == nil {
		now = time.Now
	}
	poll := s.Poll
	if poll <= 0 {
		poll = 500 * time.Millisecond
	}
	deadline := now().Add(timeout)
	for {
		done, err := check(ctx)
		switch {
		case parent.Err() != nil:
			return parent.Err()
		case ctx.Err() != nil:
			return notReady
		case err != nil:
			return err
		case done:
			return nil
		case !now().Before(deadline):
			return notReady
		}
		select {
		case <-parent.Done():
			return parent.Err()
		case <-ctx.Done():
			return notReady
		case <-time.After(poll):
		}
	}
}

func (s *Service) startProcess(ctx context.Context, svc config.Service, req Request, out io.Writer) (running, error) {
	port, err := s.Network.FreePort()
	if err != nil {
		return running{}, err
	}
	ep := config.Endpoint{Host: "127.0.0.1", Port: port}
	env := environ.Apply(environ.Filter(req.Env, nil), svc.Env)
	env = environ.Apply(env, map[string]string{"PORT": strconv.Itoa(port)})
	fmt.Fprintf(out, "redpact: starting %s on port %d\n", svc.Name, port)
	p, err := s.Shell.Start(req.Root, svc.Command, env, prefixed(out, svc.Name))
	if err != nil {
		return running{}, err
	}
	if err := s.waitProcess(ctx, p, ep, "", s.readyTimeout()); err != nil {
		p.Stop()
		return running{}, err
	}
	exports, err := config.Exports(svc, "", ep)
	if err != nil {
		p.Stop()
		return running{}, err
	}
	return running{name: svc.Name, exports: exports, stop: p.Stop, ep: ep}, nil
}

func (s *Service) waitProcess(ctx context.Context, p Process, ep config.Endpoint, path string, timeout time.Duration) error {
	return s.until(ctx, timeout, func(ctx context.Context) (bool, error) {
		select {
		case <-p.Exited():
			return false, fmt.Errorf("exited with code %d before it was ready", p.ExitCode())
		default:
		}
		var up bool
		if path == "" {
			up = s.Network.Dial(ctx, ep.Host, ep.Port) == nil
		} else {
			code, err := s.Network.Get(ctx, fmt.Sprintf("http://%s:%d%s", ep.Host, ep.Port, path))
			up = err == nil && code < 400
		}
		if !up {
			return false, nil
		}
		// Something else may hold the port while the app fails to bind it.
		select {
		case <-p.Exited():
			return false, fmt.Errorf("exited with code %d; another program may hold port %d", p.ExitCode(), ep.Port)
		default:
			return true, nil
		}
	})
}

func (s *Service) startApp(ctx context.Context, list config.ServiceList, r config.Resolved, req Request, byName map[string]map[string]string, out io.Writer) (running, error) {
	svc := r.Service
	dir, err := s.appDir(ctx, list, r, req.Root)
	if err != nil {
		return running{}, err
	}
	built := false
	if !r.Self {
		// One run at a time, in any process, checks out and builds a
		// commit's worktree.
		unlock, err := s.Locks.Lock(dir + ".lock")
		if err != nil {
			return running{}, err
		}
		defer unlock()
		built = s.ready(dir)
		if !built {
			if err := s.Git.Detached(ctx, list.Repos[svc.Repo], dir, filepath.Base(dir)); err != nil {
				return running{}, err
			}
		}
	}
	data, err := s.Files.ReadFile(filepath.Join(dir, ".redpact", "settings.json"))
	if err != nil {
		return running{}, fmt.Errorf("cannot read %s's settings: %w", svc.Repo, err)
	}
	settings, _, err := config.Parse(data)
	if err != nil {
		return running{}, fmt.Errorf("%s's settings: %w", svc.Repo, err)
	}
	if settings.App == nil {
		return running{}, fmt.Errorf("%s's settings have no app; add how to build and start it under app", svc.Repo)
	}
	app := settings.App
	deps := map[string]string{}
	for _, dep := range closure(list, svc.Name) {
		for k, v := range byName[dep] {
			deps[k] = v
		}
	}
	workdir := filepath.Join(dir, app.Dir)
	if !built {
		if app.Build != "" {
			// The build gets no port: one taken now could be gone by the
			// time a long build ends.
			env, err := appEnv(req.Env, deps, app.Env, svc.Env, config.Endpoint{Host: "127.0.0.1"})
			if err != nil {
				return running{}, err
			}
			if err := s.build(ctx, r, workdir, app.Build, env, out); err != nil {
				return running{}, err
			}
		}
		if !r.Self {
			if err := s.Files.WriteFile(dir+".built", []byte(filepath.Base(dir))); err != nil {
				return running{}, err
			}
		}
	}
	port, err := s.Network.FreePort()
	if err != nil {
		return running{}, err
	}
	ep := config.Endpoint{Host: "127.0.0.1", Port: port}
	env, err := appEnv(req.Env, deps, app.Env, svc.Env, ep)
	if err != nil {
		return running{}, err
	}
	fmt.Fprintf(out, "redpact: starting %s (%s) on port %d\n", svc.Name, appSource(r), port)
	p, err := s.Shell.Start(workdir, app.Command, env, prefixed(out, svc.Name))
	if err != nil {
		return running{}, err
	}
	if err := s.waitProcess(ctx, p, ep, app.ReadyPath, app.ReadyTimeout); err != nil {
		p.Stop()
		return running{}, err
	}
	exports, err := config.Exports(svc, "", ep)
	if err != nil {
		p.Stop()
		return running{}, err
	}
	fmt.Fprintf(out, "redpact: %s is ready\n", svc.Name)
	run := running{name: svc.Name, exports: exports, stop: p.Stop, ep: ep}
	if !r.Self {
		run.commit = filepath.Base(dir)
	}
	return run, nil
}

// ready reports whether a commit's worktree is there and was checked out,
// and built if the app builds, by an earlier run.
func (s *Service) ready(dir string) bool {
	mark, err := s.Files.ReadFile(dir + ".built")
	if err != nil || string(mark) != filepath.Base(dir) {
		return false
	}
	_, err = s.Files.ReadFile(filepath.Join(dir, ".git"))
	return err == nil
}

// appEnv is an app's environment: the caller's allowed variables, what its
// services export, its own env with the endpoint filled in, and the list
// entry's env. Without a port, as for a build, PORT and the env values that
// need it are left out.
func appEnv(base []string, deps, appSet, entry map[string]string, ep config.Endpoint) ([]string, error) {
	add := map[string]string{}
	maps.Copy(add, deps)
	if ep.Port != 0 {
		add["PORT"] = strconv.Itoa(ep.Port)
	}
	for k, v := range appSet {
		expanded, err := config.Expand(v, ep)
		if err != nil {
			if ep.Port == 0 {
				continue
			}
			return nil, fmt.Errorf("app.env.%s: %w", k, err)
		}
		add[k] = expanded
	}
	maps.Copy(add, entry)
	return environ.Apply(environ.Filter(base, nil), add), nil
}

func appSource(r config.Resolved) string {
	switch {
	case r.Self:
		return "this worktree"
	case r.Service.Source.Kind == config.SourcePin:
		return r.Service.Repo + " at " + r.Service.Source.Rev
	default:
		return r.Service.Repo + "'s base branch"
	}
}

// appDir returns the folder an app runs from: the test's own worktree for
// its own app, otherwise a worktree Redpact keeps per commit, named by it.
func (s *Service) appDir(ctx context.Context, list config.ServiceList, r config.Resolved, root string) (string, error) {
	if r.Self {
		return root, nil
	}
	repo := list.Repos[r.Service.Repo]
	rev := r.Service.Source.Rev
	if r.Service.Source.Kind != config.SourcePin {
		var err error
		rev, err = s.Git.Base(ctx, repo)
		if err != nil {
			return "", err
		}
		if rev == "" {
			return "", fmt.Errorf("%s has no base branch", r.Service.Repo)
		}
	}
	commit, err := s.Git.Resolve(ctx, repo, rev)
	if err != nil {
		return "", err
	}
	if commit == "" {
		return "", fmt.Errorf("%s has no revision %q", r.Service.Repo, rev)
	}
	return filepath.Join(s.AppsDir, list.Name, r.Service.Repo, commit), nil
}

// build runs an app's build.
func (s *Service) build(ctx context.Context, r config.Resolved, workdir, line string, env []string, out io.Writer) error {
	fmt.Fprintf(out, "redpact: building %s (%s)\n", r.Service.Name, appSource(r))
	bctx, cancel := context.WithTimeout(ctx, BuildTimeout)
	defer cancel()
	code, err := s.Shell.Run(bctx, workdir, line, env, prefixed(out, r.Service.Name))
	switch {
	case err != nil:
		return fmt.Errorf("build: %w", err)
	case code != 0:
		return fmt.Errorf("build failed (exit %d)", code)
	}
	return nil
}

// closure lists every service an app uses, directly or through other apps.
func closure(list config.ServiceList, name string) []string {
	var out []string
	seen := map[string]bool{}
	var visit func(string)
	visit = func(n string) {
		for _, u := range list.Services[n].Uses {
			if !seen[u.Name] {
				seen[u.Name] = true
				out = append(out, u.Name)
				visit(u.Name)
			}
		}
	}
	visit(name)
	return out
}

// prefixed writes each line a service prints with its name in front, so
// its output can be told from the test's.
func prefixed(w io.Writer, name string) io.Writer {
	return &prefixWriter{w: w, prefix: []byte("[" + name + "] "), start: true}
}

type prefixWriter struct {
	mu     sync.Mutex
	w      io.Writer
	prefix []byte
	start  bool
}

func (p *prefixWriter) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var buf []byte
	for _, c := range b {
		if p.start {
			buf = append(buf, p.prefix...)
			p.start = false
		}
		buf = append(buf, c)
		if c == '\n' {
			p.start = true
		}
	}
	if _, err := p.w.Write(buf); err != nil {
		return 0, err
	}
	return len(b), nil
}
