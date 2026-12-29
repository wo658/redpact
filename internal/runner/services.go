package runner

import (
	"bytes"
	"cmp"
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
	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/proc"
)

// Lists reads the project lists kept on this machine.
type Lists interface {
	ListNames() ([]string, error)
	LoadList(name string) ([]byte, error)
}

// ServicesGit finds repositories and keeps a worktree at a commit.
type ServicesGit interface {
	// Checkout returns the main worktree of the repository dir is in.
	Checkout(ctx context.Context, dir string) (repo, branch string, err error)
	Base(ctx context.Context, repo string) (string, error)
	Resolve(ctx context.Context, dir, rev string) (string, error)
	Detached(ctx context.Context, repo, path, commit string) error
	// Source reads the code the worktree at dir holds.
	Source(ctx context.Context, dir string) (evidence.SourceState, error)
	TrackedFile(ctx context.Context, repo, commit, path string) ([]byte, bool, error)
}

// ServiceFiles reads and writes files.
type ServiceFiles interface {
	ReadFile(path string) ([]byte, error)
	ReadScript(root, path string) ([]byte, error)
	WriteFile(path string, data []byte) error
}

// Compose reads the services a Compose file defines.
type Compose interface {
	Read(ctx context.Context, path, root string) (config.ComposeFile, error)
}

// Locks serialises work on a folder across processes: runs of the runtime,
// `redpact test` and `redpact setup check` share the app worktrees.
type Locks interface {
	// Lock waits for the lock at path and returns its release.
	Lock(path string) (func(), error)
}

// ServiceContainers starts and removes containers.
type ServiceContainers interface {
	Start(ctx context.Context, spec docker.Spec) (docker.Started, error)
	Exec(ctx context.Context, id string, cmd []string) (int, error)
	Running(ctx context.Context, id string) (bool, error)
	Logs(ctx context.Context, id string, lines int) string
	Remove(ctx context.Context, id string) error
}

// Shell runs commands on this machine. A nil env inherits the shell's own.
type Shell interface {
	Run(ctx context.Context, dir, line string, env []string, out io.Writer) (int, error)
	Start(dir, line string, env []string, out io.Writer) (proc.Process, error)
}

// Network checks that a service accepts connections.
type Network interface {
	FreePort() (int, error)
	Dial(ctx context.Context, host string, port int) error
	// Get returns the status code of an HTTP GET.
	Get(ctx context.Context, url string) (int, error)
}

// Services starts services. It is safe for concurrent use.
type Services struct {
	Lists      Lists
	Git        ServicesGit
	Files      ServiceFiles
	Compose    Compose
	Containers ServiceContainers
	Shell      Shell
	Network    Network
	Locks      Locks
	// AppsDir holds a worktree per app and commit that another
	// repository's tests run.
	AppsDir string
	// Labels are put on every container, so they can be found again.
	Labels map[string]string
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

// ServiceRequest asks for the services of one test.
type ServiceRequest struct {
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
	// Labels are put on every container started.
	Labels map[string]string
}

// Started is what a test gets from its running services.
type Started struct {
	// Env holds what every started service exports.
	Env map[string]string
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
func (s *Services) Start(ctx context.Context, req ServiceRequest) (Started, func(), error) {
	list, self, resolved, err := s.resolve(ctx, req.Root, req.Uses)
	if err != nil {
		return Started{}, nil, err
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
		if r.Service.Kind != config.ServiceKindExternal {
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
	}
	return res, stopAll, nil
}

// Describe says what the services a test in the worktree at root gets for
// uses are: how the project defines them and what they start from that the
// worktree's own code does not hold.
func (s *Services) Describe(ctx context.Context, root string, uses []string) (string, error) {
	list, self, resolved, err := s.resolve(ctx, root, uses)
	if err != nil {
		return "", err
	}
	defs := make([]definition, 0, len(resolved))
	for _, r := range resolved {
		d := definition{Service: r.Service, Variant: r.Variant}
		var err error
		switch {
		case r.Service.Kind == config.ServiceKindApp:
			err = s.describeApp(ctx, &d, list, r, root)
		case r.Service.Kind == config.ServiceKindCompose || r.Service.Snapshot != nil:
			err = s.describeContainer(ctx, &d, cmp.Or(serviceRoot(list, self, r.Service, root), root), root)
		}
		if err != nil {
			return "", err
		}
		defs = append(defs, d)
	}
	data, err := json.Marshal(defs)
	return string(data), err
}

// definition is what a service is, as Describe tells it.
type definition struct {
	Service config.Service
	Variant string
	// Commit is the code of another repository's app, App how it starts when
	// its commit does not say.
	Commit string
	App    *config.App
	// Spec is a container as Compose resolves it, values Git ignores included.
	Spec  docker.Spec
	Ready []string
	// Prepare is the script that fills a snapshot.
	Prepare string
	// Tree is the code of another repository the container mounts files of.
	Tree string
}

func (s *Services) describeApp(ctx context.Context, d *definition, list config.ServiceList, r config.Resolved, root string) error {
	repo := list.Repos[r.Service.Repo]
	if r.Self {
		d.App = s.appSettings(root, repo)
		return nil
	}
	dir, err := s.appDir(ctx, list, r, root)
	if err != nil {
		return err
	}
	d.Commit = filepath.Base(dir)
	_, tracked, err := s.Git.TrackedFile(ctx, repo, d.Commit, config.SettingsFile)
	if err != nil {
		return err
	}
	if !tracked {
		d.App = s.appSettings(repo, repo)
	}
	return nil
}

// describeContainer describes a service whose files are in from, for a test
// in the worktree at root.
func (s *Services) describeContainer(ctx context.Context, d *definition, from, root string) error {
	var err error
	d.Spec, d.Ready, err = s.containerSpec(ctx, from, d.Service)
	if err != nil {
		return err
	}
	if d.Service.Snapshot != nil {
		script, err := s.Files.ReadScript(from, d.Service.Snapshot.Prepare)
		if err != nil {
			return err
		}
		d.Prepare = string(script)
	}
	if from != root && len(d.Spec.Mounts) > 0 {
		source, err := s.Git.Source(ctx, from)
		if err != nil {
			return err
		}
		d.Tree = source.Tree
	}
	// Another worktree with the same code mounts the same files.
	d.Spec.Mounts = slices.Clone(d.Spec.Mounts)
	for i, m := range d.Spec.Mounts {
		if rel, err := filepath.Rel(from, m.Source); err == nil {
			d.Spec.Mounts[i].Source = rel
		}
	}
	return nil
}

// appSettings returns how the app of the worktree at root is started, nil
// when its settings cannot be read: starting it then says why.
func (s *Services) appSettings(root, repo string) *config.App {
	data, _, err := ReadSettings(s.Files, root, inRepo(repo))
	if err != nil {
		return nil
	}
	settings, _, err := config.Parse(data)
	if err != nil {
		return nil
	}
	return settings.App
}

// resolve finds the project of the worktree at root, its repository's name
// there and the services uses names in it.
func (s *Services) resolve(ctx context.Context, root string, names []string) (config.ServiceList, string, []config.Resolved, error) {
	uses := make([]config.Use, 0, len(names))
	for _, u := range names {
		parsed, err := config.ParseUse(u)
		if err != nil {
			return config.ServiceList{}, "", nil, err
		}
		uses = append(uses, parsed)
	}
	list, self, err := s.project(ctx, root)
	if err != nil {
		return config.ServiceList{}, "", nil, err
	}
	resolved, err := config.Resolve(list, uses, self)
	if err != nil {
		return config.ServiceList{}, "", nil, fmt.Errorf("project %q: %w", list.Name, err)
	}
	return list, self, resolved, nil
}

// AppDeps is what a repository's app entry in its project asks for.
type AppDeps struct {
	Project string
	// Uses are the services the app needs, as a test names them.
	Uses []string
	// Env is the entry's own env, set on top of the app's.
	Env map[string]string
}

// AppDeps returns the app entry of the repository the worktree at root
// belongs to. A repository in no project, or with no app entry, needs
// nothing.
func (s *Services) AppDeps(ctx context.Context, root string) (AppDeps, error) {
	list, self, err := s.project(ctx, root)
	if errors.Is(err, errNoProject) {
		return AppDeps{}, nil
	}
	if err != nil {
		return AppDeps{}, err
	}
	out := AppDeps{Project: list.Name}
	for _, name := range slices.Sorted(maps.Keys(list.Services)) {
		svc := list.Services[name]
		if svc.Kind != config.ServiceKindApp || svc.Repo != self {
			continue
		}
		for _, u := range svc.Uses {
			out.Uses = append(out.Uses, u.String())
		}
		out.Env = svc.Env
		break
	}
	return out, nil
}

// errNoProject is why a repository no list holds has no services.
var errNoProject = errors.New("belongs to no project on this machine")

// project finds the list the worktree's repository belongs to, and that
// repository's name in it.
func (s *Services) project(ctx context.Context, root string) (config.ServiceList, string, error) {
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
	msg := fmt.Errorf("%s %w", repo, errNoProject)
	return config.ServiceList{}, "", errors.Join(append([]error{msg}, unreadable...)...)
}

// member returns the name repo has in list, if it is one of its
// repositories.
func (s *Services) member(ctx context.Context, list config.ServiceList, repo string) (string, bool) {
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

func (s *Services) start(ctx context.Context, list config.ServiceList, self string, r config.Resolved, req ServiceRequest, byName map[string]map[string]string, out io.Writer) (running, error) {
	svc := r.Service
	switch {
	case svc.Kind == config.ServiceKindExternal:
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
	case svc.Kind == config.ServiceKindApp:
		return s.startApp(ctx, list, r, req, byName, out)
	case svc.Kind == config.ServiceKindInline && svc.Provider == "process":
		return s.startProcess(ctx, svc, req, out)
	}
	root := serviceRoot(list, self, svc, req.Root)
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
func (s *Services) snapshot(ctx context.Context, list config.ServiceList, svc config.Service, root string, spec docker.Spec, ready []string) (*docker.Snapshot, error) {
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
	out := &docker.Snapshot{Volume: seed.Volume, Script: script, Ready: ready, Cache: filepath.Join(ns, list.Name, svc.Name), Private: true}
	baseScript, found, err := s.Git.TrackedFile(ctx, repo, commit, seed.Prepare)
	if err != nil {
		return nil, err
	}
	if !found || !bytes.Equal(baseScript, script) {
		return out, nil
	}
	if svc.Kind == config.ServiceKindCompose {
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
	return (svc.Kind == config.ServiceKindInline && svc.Provider == "process") || svc.Kind == config.ServiceKindApp
}

func (s *Services) containerSpec(ctx context.Context, root string, svc config.Service) (docker.Spec, []string, error) {
	spec := docker.Spec{Env: map[string]string{}}
	var ready []string
	if svc.Kind == config.ServiceKindCompose {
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

func (s *Services) startContainer(ctx context.Context, list config.ServiceList, svc config.Service, spec docker.Spec, ready []string, req ServiceRequest, out io.Writer) (running, error) {
	spec.Labels = map[string]string{
		docker.LabelKind:     docker.KindService,
		docker.LabelProject:  list.Name,
		docker.LabelService:  svc.Name,
		docker.LabelWorktree: req.Root,
		docker.LabelCheckout: evidence.CheckoutID(req.Root),
	}
	maps.Copy(spec.Labels, s.Labels)
	maps.Copy(spec.Labels, req.Labels)
	spec.Network = req.Network
	if req.Keep {
		spec.Labels[docker.LabelKeep] = string(config.KeepSession)
		data, err := json.Marshal(spec)
		if err != nil {
			return running{}, err
		}
		spec.Labels[docker.LabelSpec] = fmt.Sprintf("%x", sha256.Sum256(data))
	} else if req.Run != "" {
		spec.Labels[docker.LabelRun] = req.Run
	}
	c, err := s.Containers.Start(ctx, spec)
	if err != nil {
		return running{}, err
	}
	// Said after Start, which alone knows whether a session's container was
	// already running.
	verb := "starting"
	if c.Reused {
		verb = "reusing"
	}
	fmt.Fprintf(out, "redpact: %s %s (%s)\n", verb, svc.Name, spec.Image)
	id := c.ID
	stop := func() { _ = s.Containers.Remove(context.WithoutCancel(ctx), id) }
	fail := func(err error) (running, error) {
		err = s.withLogs(ctx, id, err)
		if !c.Reused {
			stop()
		}
		return running{}, err
	}
	// Readiness is checked from this machine, on the published ports; a
	// test on the network reaches the container by name on its own ports.
	ep := config.Endpoint{Host: c.Host, Ports: c.Ports}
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

// withLogs adds a container's last log lines to why it failed.
func (s *Services) withLogs(ctx context.Context, id string, err error) error {
	logs := s.Containers.Logs(context.WithoutCancel(ctx), id, 20)
	if logs == "" {
		return err
	}
	return fmt.Errorf("%w; its last log lines:\n%s", err, logs)
}

// readyChecks finds the readiness command a run in the worktree at root
// would check each named service with. One without a command, or that the
// project no longer runs in a container, is left to its ports.
func (s *Services) readyChecks(ctx context.Context, root string, names []string) (map[string][]string, error) {
	checks := map[string][]string{}
	if len(names) == 0 {
		return checks, nil
	}
	list, self, err := s.project(ctx, root)
	if errors.Is(err, errNoProject) {
		return checks, nil
	}
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		svc, ok := list.Services[name]
		if !ok || svc.Kind == config.ServiceKindExternal || onHost(config.Resolved{Service: svc}) {
			continue
		}
		_, ready, err := s.containerSpec(ctx, serviceRoot(list, self, svc, root), svc)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		checks[name] = ready
	}
	return checks, nil
}

// serviceRoot is the folder a service's Compose file is read in. A test of
// the file's own repository uses its worktree's, so a branch that changes
// it is tested with the change.
func serviceRoot(list config.ServiceList, self string, svc config.Service, root string) string {
	if svc.Repo == self {
		return root
	}
	return list.Repos[svc.Repo]
}

func (s *Services) waitContainer(ctx context.Context, id string, ready []string, ep config.Endpoint) error {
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

func (s *Services) readyTimeout() time.Duration {
	if s.ReadyTimeout > 0 {
		return s.ReadyTimeout
	}
	return DefaultReadyTimeout
}

// until calls check until it reports done, fails, or the timeout passes. A
// check that blocks is canceled at the timeout.
func (s *Services) until(parent context.Context, timeout time.Duration, check func(context.Context) (bool, error)) error {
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

func (s *Services) startProcess(ctx context.Context, svc config.Service, req ServiceRequest, out io.Writer) (running, error) {
	port, err := s.Network.FreePort()
	if err != nil {
		return running{}, err
	}
	ep := config.Endpoint{Host: "127.0.0.1", Port: port}
	env := evidence.ApplyEnv(evidence.FilterEnv(req.Env, nil), svc.Env)
	env = evidence.ApplyEnv(env, map[string]string{"PORT": strconv.Itoa(port)})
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

func (s *Services) waitProcess(ctx context.Context, p proc.Process, ep config.Endpoint, path string, timeout time.Duration) error {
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

func (s *Services) startApp(ctx context.Context, list config.ServiceList, r config.Resolved, req ServiceRequest, byName map[string]map[string]string, out io.Writer) (running, error) {
	svc := r.Service
	dir, err := s.appDir(ctx, list, r, req.Root)
	if err != nil {
		return running{}, err
	}
	mark := ""
	if !r.Self {
		// One run at a time, in any process, checks out and builds a
		// commit's worktree.
		unlock, err := s.Locks.Lock(dir + ".lock")
		if err != nil {
			return running{}, err
		}
		defer unlock()
		mark = s.builtMark(dir)
		if mark == "" {
			if err := s.Git.Detached(ctx, list.Repos[svc.Repo], dir, filepath.Base(dir)); err != nil {
				return running{}, err
			}
		}
	}
	data, from, err := ReadSettings(s.Files, dir, inRepo(list.Repos[svc.Repo]))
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
	want := filepath.Base(dir)
	if from != filepath.Join(dir, config.SettingsFile) {
		// Settings kept out of Git can change how one commit is built.
		want += "\n" + app.Dir + "\n" + app.Build
	}
	built := !r.Self && mark == want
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
			if err := s.Files.WriteFile(dir+".built", []byte(want)); err != nil {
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

// builtMark says what an earlier run built in a commit's worktree: the
// commit, then the build when the commit does not decide it. It is empty when
// the worktree is not there or was not finished.
func (s *Services) builtMark(dir string) string {
	mark, err := s.Files.ReadFile(dir + ".built")
	commit, _, _ := strings.Cut(string(mark), "\n")
	if err != nil || commit != filepath.Base(dir) {
		return ""
	}
	if _, err := s.Files.ReadFile(filepath.Join(dir, ".git")); err != nil {
		return ""
	}
	return string(mark)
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
	return evidence.ApplyEnv(evidence.FilterEnv(base, nil), add), nil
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
func (s *Services) appDir(ctx context.Context, list config.ServiceList, r config.Resolved, root string) (string, error) {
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
func (s *Services) build(ctx context.Context, r config.Resolved, workdir, line string, env []string, out io.Writer) error {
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
