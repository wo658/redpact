package runner

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/checkout"
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
)

const baseAppSettings = `{"tests": {"u": {"mode": "in-process", "command": "x"}},
  "workspace": {"image": "node:24", "cache": ["/root/.npm"]},
  "app": {"build": "npm ci", "command": "npm start", "dir": "web", "env": {"API_URL": "http://{host}:{port}/api"}, "ready": {"path": "/health"}}}`

type fakeBaseRefs struct {
	mu   sync.Mutex
	refs map[string]Ref
}

func (r *fakeBaseRefs) Ref(_ context.Context, root string) (Ref, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.refs[root], nil
}

func (r *fakeBaseRefs) move(repo, commit string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ref := r.refs[repo]
	ref.Commit = commit
	r.refs[repo] = ref
}

type fakeBaseGit struct {
	mu       sync.Mutex
	detached []string
}

func (g *fakeBaseGit) Checkout(_ context.Context, dir string) (string, string, error) {
	if strings.HasPrefix(dir, "/wt/") || dir == "/src/app" {
		return "/src/app", "work", nil
	}
	return "", "", errors.New("not a git repository")
}

func (g *fakeBaseGit) Detached(_ context.Context, _, dir, commit string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.detached = append(g.detached, dir+"@"+commit)
	return nil
}

type fakeBaseEngine struct {
	mu         sync.Mutex
	next       int
	containers map[string]docker.Container
	specs      []docker.IdleSpec
	execs      []string
	envs       map[string][]string
	removed    []string
	// buildCode is what the build exits with; dies makes the app exit
	// before it is ready.
	buildCode int
	dies      bool
	// buildOut and appLog replace what the build and the app print.
	buildOut, appLog string
	// down makes the engine unreachable; stuck names containers it cannot
	// remove.
	down  bool
	stuck map[string]bool
	// addr is the engine that answers, and host where its ports are reached.
	addr, host string
	// onBuild, when set, runs while the app is being built.
	onBuild func(ctx context.Context)
}

var errEngineDown = errors.New("cannot connect to the Docker daemon")

func (e *fakeBaseEngine) setDown(down bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.down = down
}

// moveTo makes another engine answer, one without the containers of this one.
func (e *fakeBaseEngine) moveTo(addr, host string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.addr, e.host = addr, host
	clear(e.containers)
}

func (e *fakeBaseEngine) Address(context.Context) (string, error) {
	if err := e.reach(); err != nil {
		return "", err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.addr, nil
}

// reach fails while the engine is down.
func (e *fakeBaseEngine) reach() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.down {
		return errEngineDown
	}
	return nil
}

func (e *fakeBaseEngine) EnsureNetwork(context.Context, string, map[string]string) error {
	return e.reach()
}
func (e *fakeBaseEngine) EnsureVolume(context.Context, string, map[string]string) error {
	return e.reach()
}

func (e *fakeBaseEngine) StartIdle(_ context.Context, spec docker.IdleSpec) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.next++
	id := fmt.Sprintf("app%d", e.next)
	e.specs = append(e.specs, spec)
	ports := map[int]int{}
	for _, p := range spec.Ports {
		ports[p] = 50000 + e.next
	}
	e.containers[id] = docker.Container{ID: id, Labels: maps.Clone(spec.Labels), State: "running", Host: cmp.Or(e.host, "localhost"), Ports: ports}
	return id, nil
}

func (e *fakeBaseEngine) ExecShell(ctx context.Context, id, dir string, env []string, line string, out io.Writer) (int, error) {
	if line == "npm ci" && e.onBuild != nil {
		e.onBuild(ctx)
		if ctx.Err() != nil {
			return -1, ctx.Err()
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	switch {
	case strings.Contains(line, "kill -0"):
		if e.dies {
			return 1, nil
		}
		return 0, nil
	case strings.HasPrefix(line, "mkdir "):
		if dir != "/" {
			return -1, errors.New("no such folder")
		}
		return 0, nil
	case line == "cat "+baseAppLog:
		_, _ = io.WriteString(out, cmp.Or(e.appLog, "Error: Cannot find module 'next'\n"))
		return 0, nil
	}
	e.execs = append(e.execs, id+": "+line+" in "+dir)
	if e.envs == nil {
		e.envs = map[string][]string{}
	}
	e.envs[line] = env
	if line == "npm ci" {
		_, _ = io.WriteString(out, cmp.Or(e.buildOut, "npm ERR! missing lockfile\n"))
		return e.buildCode, nil
	}
	return 0, nil
}

func (e *fakeBaseEngine) Containers(_ context.Context, labels map[string]string) ([]docker.Container, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.down {
		return nil, errEngineDown
	}
	var out []docker.Container
	for _, id := range slices.Sorted(maps.Keys(e.containers)) {
		c := e.containers[id]
		match := true
		for k, v := range labels {
			if c.Labels[k] != v {
				match = false
			}
		}
		if match {
			out = append(out, c)
		}
	}
	return out, nil
}

func (e *fakeBaseEngine) Remove(_ context.Context, id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stuck[id] {
		return errors.New("removal of the container is in progress")
	}
	delete(e.containers, id)
	e.removed = append(e.removed, id)
	return nil
}

func (e *fakeBaseEngine) StartContainer(_ context.Context, id string) error {
	return e.setState(id, "running")
}

func (e *fakeBaseEngine) StopContainer(_ context.Context, id string) error {
	return e.setState(id, "exited")
}

func (e *fakeBaseEngine) setState(id, state string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	c, ok := e.containers[id]
	if !ok {
		return errors.New("no such container")
	}
	c.State = state
	e.containers[id] = c
	return nil
}

// states maps every container to its state.
func (e *fakeBaseEngine) states() map[string]string {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := map[string]string{}
	for id, c := range e.containers {
		out[id] = c.State
	}
	return out
}

func (e *fakeBaseEngine) running() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Sorted(maps.Keys(e.containers))
}

type fakeBaseDeps struct {
	deps     AppDeps
	requests []ServiceRequest
	stopped  int
	// engine gets a container per request, as Services would start one; a
	// session's is used again.
	engine *fakeBaseEngine
	// onStart, when set, runs while the services start.
	onStart func(ctx context.Context)
}

func (d *fakeBaseDeps) AppDeps(context.Context, string) (AppDeps, error) { return d.deps, nil }

func (d *fakeBaseDeps) Start(ctx context.Context, req ServiceRequest) (Started, func(), error) {
	d.requests = append(d.requests, req)
	d.engine.mu.Lock()
	id := fmt.Sprintf("db%d", len(d.requests))
	labels := map[string]string{}
	maps.Copy(labels, req.Labels)
	labels[docker.LabelHome] = "h1"
	if req.Keep {
		labels[docker.LabelKind], labels[docker.LabelService], labels[docker.LabelKeep] = docker.KindService, "db", string(config.KeepSession)
		labels[docker.LabelCheckout] = evidence.CheckoutID(req.Root)
		for kept, c := range d.engine.containers {
			if maps.Equal(c.Labels, labels) {
				id = kept
			}
		}
	}
	d.engine.containers[id] = docker.Container{ID: id, Labels: labels, State: "running"}
	d.engine.mu.Unlock()
	if d.onStart != nil {
		d.onStart(ctx)
	}
	return Started{Env: map[string]string{"DB_URL": "mysql://redpact-db:3306/app"}}, func() { d.stopped++ }, nil
}

type fakeWants struct {
	mu    sync.Mutex
	repos []string
}

func (w *fakeWants) Want(repo string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !slices.Contains(w.repos, repo) {
		w.repos = append(w.repos, repo)
	}
	return nil
}

func (w *fakeWants) Unwant(repo string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.repos = slices.DeleteFunc(w.repos, func(r string) bool { return r == repo })
	return nil
}

func (w *fakeWants) Wanted() ([]string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.repos), nil
}

type fakeBaseHTTP struct {
	mu   sync.Mutex
	gets []string
}

func (h *fakeBaseHTTP) Get(_ context.Context, url string) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.gets = append(h.gets, url)
	return 200, nil
}

type baseFixture struct {
	apps   *BaseApps
	refs   *fakeBaseRefs
	git    *fakeBaseGit
	files  *fakeServiceFiles
	engine *fakeBaseEngine
	deps   *fakeBaseDeps
	wants  *fakeWants
	ports  *fakePorts
	http   *fakeBaseHTTP
	copies *[]string
	events *fakePublisher
}

var baseDir = "/base/app-" + evidence.RepoID("/src/app")

func newBaseFixture() baseFixture {
	engine := &fakeBaseEngine{containers: map[string]docker.Container{}}
	f := baseFixture{
		refs:   &fakeBaseRefs{refs: map[string]Ref{"/src/app": {Repo: "/src/app", Branch: "main", Commit: "c1"}}},
		git:    &fakeBaseGit{},
		files:  &fakeServiceFiles{m: map[string]string{baseDir + "/.redpact/settings.json": baseAppSettings}},
		engine: engine,
		deps:   &fakeBaseDeps{engine: engine, deps: AppDeps{Project: "shop", Uses: []string{"db"}, Env: map[string]string{"MODE": "base"}}},
		wants:  &fakeWants{},
		ports:  &fakePorts{saved: map[string]int{evidence.RepoID("/src/app"): 23555}, busy: map[int]bool{}, open: map[int]bool{}},
		http:   &fakeBaseHTTP{},
		copies: &[]string{},
		events: &fakePublisher{},
	}
	f.apps = &BaseApps{
		Refs: f.refs, Git: f.git, Files: f.files, Engine: engine, Deps: f.deps, Wants: f.wants, HTTP: f.http,
		Ports: f.ports, Listen: f.ports.listen,
		Copy: func(_ context.Context, id, root string, include []string) error {
			*f.copies = append(*f.copies, id+" from "+root)
			return nil
		},
		Clock: fixedClock(time.Unix(100, 0).UTC()), Events: f.events,
		Home: "h1", Dir: "/base", Poll: time.Millisecond,
		Go: func(run func()) { run() },
	}
	return f
}

func TestBaseAppStartsTheBaseBranchApp(t *testing.T) {
	f := newBaseFixture()
	ctx := context.Background()
	got, err := f.apps.Start(ctx, "/wt/feature")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Unix(100, 0).UTC()
	want := checkout.BaseApp{RepoID: evidence.RepoID("/src/app"), Repo: "/src/app", Branch: "main",
		State: checkout.BaseAppStateRunning, Commit: "c1", URL: "http://127.0.0.1:23555", StartedAt: &at}
	if !equalBaseApp(got, want) {
		t.Fatalf("Start = %+v\nwant %+v", got, want)
	}
	if again, _ := f.apps.Get(ctx, "/wt/other"); !equalBaseApp(again, want) {
		t.Errorf("Get = %+v", again)
	}
	if wanted, _ := f.wants.Wanted(); !slices.Equal(wanted, []string{"/src/app"}) {
		t.Errorf("wanted = %v", wanted)
	}
	if !slices.Equal(f.git.detached, []string{baseDir + "@c1"}) {
		t.Errorf("detached = %v", f.git.detached)
	}
	spec := f.engine.specs[0]
	labels := map[string]string{docker.LabelHome: "h1", docker.LabelKind: docker.KindBaseApp,
		docker.LabelBaseApp: evidence.RepoID("/src/app"), docker.LabelCommit: "c1"}
	if spec.Image != "node:24" || spec.Network != docker.Network("h1") || !slices.Equal(spec.Ports, []int{BaseAppPort}) ||
		!maps.Equal(spec.Labels, labels) || spec.Name != docker.BaseAppContainer("h1", evidence.RepoID("/src/app"), "c1") {
		t.Errorf("container = %+v", spec)
	}
	if len(spec.Volumes) != 1 || !slices.Contains(slices.Collect(maps.Values(spec.Volumes)), "/root/.npm") {
		t.Errorf("volumes = %v", spec.Volumes)
	}
	if !slices.Equal(*f.copies, []string{"app1 from " + baseDir}) {
		t.Errorf("copies = %v", *f.copies)
	}
	// The app's services run beside it, marked as the base app's.
	req := f.deps.requests[0]
	if req.Root != baseDir || !slices.Equal(req.Uses, []string{"db"}) || req.Network != docker.Network("h1") ||
		req.Labels[docker.LabelBaseApp] != evidence.RepoID("/src/app") || req.Labels[docker.LabelCommit] != "c1" {
		t.Errorf("services request = %+v", req)
	}
	workdir := path.Join("/workspace", "web")
	if len(f.engine.execs) != 2 || f.engine.execs[0] != "app1: npm ci in "+workdir || !strings.Contains(f.engine.execs[1], "npm start") {
		t.Fatalf("execs = %v", f.engine.execs)
	}
	build := envOf(f.engine.envs["npm ci"])
	if _, ok := build["PORT"]; ok || build["DB_URL"] != "mysql://redpact-db:3306/app" || build["MODE"] != "base" {
		t.Errorf("build env = %v", build)
	}
	start := envOf(f.engine.envs[strings.TrimSuffix(strings.TrimPrefix(f.engine.execs[1], "app1: "), " in "+workdir)])
	if start["PORT"] != "8080" || start["API_URL"] != "http://0.0.0.0:8080/api" || start["DB_URL"] == "" {
		t.Errorf("start env = %v", start)
	}
	if !slices.Contains(f.http.gets, "http://localhost:50001/health") {
		t.Errorf("gets = %v", f.http.gets)
	}
	if n := len(f.events.list); n == 0 || f.events.list[n-1].Type != evidence.StackChanged || f.events.list[n-1].ProjectID != "shop" {
		t.Errorf("events = %v", f.events.list)
	}
}

func TestBaseAppFails(t *testing.T) {
	tests := []struct {
		name     string
		settings string
		setup    func(f baseFixture)
		detail   string
	}{
		{name: "settings without an app", settings: `{"tests": {"u": {"mode": "in-process", "command": "x"}}, "workspace": {"image": "node:24"}}`, detail: "the settings at c1 have no app"},
		{name: "settings without a workspace", settings: `{"tests": {"u": {"mode": "in-process", "command": "x"}}, "app": {"command": "npm start"}}`, detail: "the settings at c1 have no workspace"},
		{name: "a build that fails", setup: func(f baseFixture) { f.engine.buildCode = 2 }, detail: "the build exited with code 2:\nnpm ERR! missing lockfile"},
		{name: "an app that exits", setup: func(f baseFixture) { f.engine.dies = true }, detail: "the app exited before it was ready:\nError: Cannot find module 'next'"},
		{name: "local values that cannot be read", setup: func(f baseFixture) { f.apps.Locals = &fakeLocals{err: errors.New("bad env.json")} }, detail: "cannot read this repository's local values: bad env.json"},
		{name: "no base branch", setup: func(f baseFixture) { f.refs.refs["/src/app"] = Ref{} }, detail: "the repository has no base branch"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newBaseFixture()
			if tt.settings != "" {
				f.files.m[baseDir+"/.redpact/settings.json"] = tt.settings
			}
			if tt.setup != nil {
				tt.setup(f)
			}
			got, err := f.apps.Start(context.Background(), "/wt/feature")
			if err != nil {
				t.Fatal(err)
			}
			if got.State != checkout.BaseAppStateFailed || !strings.HasPrefix(got.Detail, tt.detail) || got.URL != "" {
				t.Fatalf("Start = %+v, want failed with %q", got, tt.detail)
			}
			if left := f.engine.running(); len(left) != 0 {
				t.Errorf("containers left = %v", left)
			}
			if f.deps.stopped != len(f.deps.requests) {
				t.Errorf("services stopped %d of %d", f.deps.stopped, len(f.deps.requests))
			}
		})
	}
}

func TestBaseAppGetsLocalValues(t *testing.T) {
	f := newBaseFixture()
	locals := &fakeLocals{values: map[string]string{
		"API_KEY": "k-123", "DB_URL": "local", "API_URL": "local", "MODE": "local", "PORT": "1"}}
	f.apps.Locals = locals
	got, err := f.apps.Start(context.Background(), "/wt/feature")
	if err != nil || got.State != checkout.BaseAppStateRunning {
		t.Fatalf("Start = %+v, %v", got, err)
	}
	// They are the repository's, not those of the folder it is checked out in.
	if locals.root != "/src/app" {
		t.Errorf("local values asked for %q", locals.root)
	}
	// The services take their secrets from them.
	if req := f.deps.requests[0]; !maps.Equal(req.Locals, locals.values) {
		t.Errorf("services got %v", req.Locals)
	}
	if len(f.engine.envs) != 2 {
		t.Fatalf("envs = %v, want the build's and the command's", f.engine.envs)
	}
	// As for a test, what the services export and the settings' env win.
	for line, list := range f.engine.envs {
		env := envOf(list)
		if env["API_KEY"] != "k-123" || env["DB_URL"] != "mysql://redpact-db:3306/app" || env["MODE"] != "base" {
			t.Errorf("%s: env = %v", line, env)
		}
		if line != "npm ci" && (env["PORT"] != "8080" || env["API_URL"] != "http://0.0.0.0:8080/api") {
			t.Errorf("%s: env = %v", line, env)
		}
	}
}

func TestBaseAppHidesLocalValues(t *testing.T) {
	// The value has two lines, and the kept end of the output starts at
	// its second.
	long := "line-one\nline-two" + strings.Repeat("\nx", tailLines-1) + "\n"
	tests := []struct {
		name   string
		setup  func(f baseFixture)
		detail string
	}{
		{name: "the build's output", detail: "the build exited with code 2:\nkey=*** end",
			setup: func(f baseFixture) { f.engine.buildCode, f.engine.buildOut = 2, "key=secret-123 end\n" }},
		{name: "the app's log", detail: "the app exited before it was ready:\nkey=*** end",
			setup: func(f baseFixture) { f.engine.dies, f.engine.appLog = true, "key=secret-123 end\n" }},
		{name: "a value the end of the build's output cuts", detail: "the build exited with code 2:\n***",
			setup: func(f baseFixture) { f.engine.buildCode, f.engine.buildOut = 2, long }},
		{name: "a value the end of the app's log cuts", detail: "the app exited before it was ready:\n***",
			setup: func(f baseFixture) { f.engine.dies, f.engine.appLog = true, long }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newBaseFixture()
			var log strings.Builder
			f.apps.Log = &log
			f.apps.Locals = &fakeLocals{values: map[string]string{"API_KEY": "secret-123", "PEM": "line-one\nline-two"}}
			tt.setup(f)
			got, err := f.apps.Start(context.Background(), "/wt/feature")
			if err != nil {
				t.Fatal(err)
			}
			if got.State != checkout.BaseAppStateFailed || !strings.HasPrefix(got.Detail, tt.detail) {
				t.Errorf("Start = %+v, want failed with %q", got, tt.detail)
			}
			for _, out := range []string{got.Detail, log.String()} {
				if strings.Contains(out, "secret-123") || strings.Contains(out, "line-two") {
					t.Errorf("a local value shows in %q", out)
				}
			}
		})
	}
}

func TestBaseAppFollowsTheBaseBranch(t *testing.T) {
	f := newBaseFixture()
	ctx := context.Background()
	if _, err := f.apps.Start(ctx, "/wt/feature"); err != nil {
		t.Fatal(err)
	}

	f.refs.move("/src/app", "c2")
	f.apps.Follow(ctx)
	got, _ := f.apps.Get(ctx, "/wt/feature")
	if got.State != checkout.BaseAppStateRunning || got.Commit != "c2" || got.URL != "http://127.0.0.1:23555" || got.Update != nil {
		t.Fatalf("after the base moved: %+v", got)
	}
	if left := f.engine.running(); !slices.Equal(left, []string{"app2", "db2"}) {
		t.Errorf("containers = %v, want only c2's", left)
	}

	// A commit that does not build leaves the running app as it is.
	f.refs.move("/src/app", "c3")
	f.engine.buildCode = 1
	f.apps.Follow(ctx)
	got, _ = f.apps.Get(ctx, "/wt/feature")
	if got.State != checkout.BaseAppStateRunning || got.Commit != "c2" || got.Update == nil ||
		got.Update.Commit != "c3" || got.Update.State != checkout.BaseAppStateFailed {
		t.Fatalf("after a failed build: %+v", got)
	}
	// It is not tried again until asked, or the base moves on.
	f.apps.Follow(ctx)
	if len(f.engine.specs) != 3 {
		t.Errorf("containers started = %d, want 3", len(f.engine.specs))
	}
	f.engine.buildCode = 0
	got, _ = f.apps.Start(ctx, "/wt/feature")
	if got.Commit != "c3" || got.Update != nil {
		t.Fatalf("after asking again: %+v", got)
	}
}

func TestBaseAppStops(t *testing.T) {
	f := newBaseFixture()
	ctx := context.Background()
	if _, err := f.apps.Start(ctx, "/wt/feature"); err != nil {
		t.Fatal(err)
	}
	got, err := f.apps.Stop(ctx, "/wt/feature")
	if err != nil {
		t.Fatal(err)
	}
	if got.State != checkout.BaseAppStateStopped || got.URL != "" || got.Repo != "/src/app" {
		t.Fatalf("Stop = %+v", got)
	}
	if left := f.engine.running(); len(left) != 0 {
		t.Errorf("containers left = %v", left)
	}
	if wanted, _ := f.wants.Wanted(); len(wanted) != 0 {
		t.Errorf("wanted = %v", wanted)
	}
	f.apps.Follow(ctx)
	if len(f.engine.specs) != 1 {
		t.Errorf("a stopped app started again")
	}
}

func TestBaseAppResumeAdoptsTheRunningApp(t *testing.T) {
	f := newBaseFixture()
	id := evidence.RepoID("/src/app")
	label := func(kind, commit string) map[string]string {
		l := map[string]string{docker.LabelHome: "h1", docker.LabelBaseApp: id, docker.LabelCommit: commit}
		if kind != "" {
			l[docker.LabelKind] = kind
		}
		return l
	}
	f.engine.containers = map[string]docker.Container{
		"old":    {ID: "old", Labels: label(docker.KindBaseApp, "c0"), State: "running", Ports: map[int]int{BaseAppPort: 50100}},
		"old-db": {ID: "old-db", Labels: label("", "c0"), State: "running"},
		"live":   {ID: "live", Labels: label(docker.KindBaseApp, "c1"), State: "running", Ports: map[int]int{BaseAppPort: 50101}},
		"db":     {ID: "db", Labels: label("", "c1"), State: "running"},
	}
	_ = f.wants.Want("/src/app")
	f.apps.Resume(context.Background())
	got, _ := f.apps.Get(context.Background(), "/wt/feature")
	if got.State != checkout.BaseAppStateRunning || got.Commit != "c1" || got.URL != "http://127.0.0.1:23555" {
		t.Fatalf("after resume: %+v", got)
	}
	if len(f.engine.specs) != 0 {
		t.Errorf("started a container: %+v", f.engine.specs)
	}
	if left := f.engine.running(); !slices.Equal(left, []string{"db", "live"}) {
		t.Errorf("containers = %v", left)
	}
}

func TestBaseAppResumeRemovesAppsNoOneWants(t *testing.T) {
	f := newBaseFixture()
	f.engine.containers = map[string]docker.Container{
		"x": {ID: "x", Labels: map[string]string{docker.LabelHome: "h1", docker.LabelKind: docker.KindBaseApp,
			docker.LabelBaseApp: "gone", docker.LabelCommit: "c9"}, State: "running"},
	}
	f.apps.Resume(context.Background())
	if left := f.engine.running(); len(left) != 0 {
		t.Errorf("containers = %v", left)
	}
}

// tick runs one round of FollowLoop to its end.
func (f baseFixture) tick() {
	ctx, cancel := context.WithCancel(context.Background())
	ticks, done := make(chan time.Time), make(chan struct{})
	go func() {
		defer close(done)
		f.apps.FollowLoop(ctx, ticks)
	}()
	ticks <- time.Time{}
	cancel()
	<-done
}

// leave puts the app and service containers an earlier runtime ran at
// commit on the engine.
func (f baseFixture) leave(commit, state string) {
	labels := map[string]string{docker.LabelHome: "h1", docker.LabelBaseApp: evidence.RepoID("/src/app"), docker.LabelCommit: commit}
	f.engine.containers["old-db-"+commit] = docker.Container{ID: "old-db-" + commit, Labels: maps.Clone(labels), State: state}
	labels[docker.LabelKind] = docker.KindBaseApp
	f.engine.containers["old-"+commit] = docker.Container{ID: "old-" + commit, Labels: labels, State: state, Ports: map[int]int{BaseAppPort: 50100}}
}

func TestBaseAppStartsOnceTheEngineIsBack(t *testing.T) {
	f := newBaseFixture()
	var log strings.Builder
	f.apps.Log = &log
	f.leave("c0", "exited")
	f.engine.setDown(true)
	_ = f.wants.Want("/src/app")
	f.apps.Resume(context.Background())
	f.tick()
	got, _ := f.apps.Get(context.Background(), "/wt/feature")
	if got.State != checkout.BaseAppStateFailed || !strings.Contains(got.Detail, errEngineDown.Error()) {
		t.Fatalf("while the engine is down: %+v", got)
	}
	// Waiting for the engine neither tries nor logs again.
	tries, logged := len(f.git.detached), log.String()
	f.tick()
	f.tick()
	if len(f.git.detached) != tries || log.String() != logged {
		t.Errorf("tried %d times, want %d; log:\n%s", len(f.git.detached), tries, log.String())
	}

	f.engine.setDown(false)
	f.tick()
	got, _ = f.apps.Get(context.Background(), "/wt/feature")
	if got.State != checkout.BaseAppStateRunning || got.Commit != "c1" {
		t.Errorf("after the engine came back: %+v", got)
	}
	if left := f.engine.running(); !slices.Equal(left, []string{"app1", "db1"}) {
		t.Errorf("containers = %v, want only c1's", left)
	}
}

func TestBaseAppLateResumeAdoptsTheRunningApp(t *testing.T) {
	f := newBaseFixture()
	f.leave("c1", "running")
	f.engine.setDown(true)
	_ = f.wants.Want("/src/app")
	f.apps.Resume(context.Background())
	// This try opens the address the adopted app has to answer at.
	f.tick()
	f.engine.setDown(false)
	f.tick()
	got, _ := f.apps.Get(context.Background(), "/wt/feature")
	if got.State != checkout.BaseAppStateRunning || got.Commit != "c1" || got.URL != "http://127.0.0.1:23555" || got.Update != nil {
		t.Errorf("after the engine came back: %+v", got)
	}
	if left := f.engine.running(); !slices.Equal(left, []string{"old-c1", "old-db-c1"}) {
		t.Errorf("containers = %v", left)
	}
}

func TestBaseAppLateCleanupKeepsWhatIsInUse(t *testing.T) {
	f := newBaseFixture()
	ctx := context.Background()
	f.leave("c0", "exited")
	f.engine.setDown(true)
	f.apps.Resume(ctx)
	f.engine.setDown(false)
	if _, err := f.apps.Start(ctx, "/wt/feature"); err != nil {
		t.Fatal(err)
	}
	// The first round comes while c2 is prepared beside c1.
	f.refs.move("/src/app", "c2")
	var during []string
	f.apps.Copy = func(context.Context, string, string, []string) error {
		f.tick()
		during = f.engine.running()
		return nil
	}
	got, err := f.apps.Start(ctx, "/wt/feature")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"app1", "app2", "db1", "db2"}; !slices.Equal(during, want) {
		t.Errorf("containers while preparing = %v, want %v", during, want)
	}
	if got.State != checkout.BaseAppStateRunning || got.Commit != "c2" || got.Update != nil {
		t.Errorf("after preparing: %+v", got)
	}
}

func TestBaseAppCleanupIsRetriedUntilItSucceeds(t *testing.T) {
	f := newBaseFixture()
	f.leave("c0", "exited")
	f.engine.stuck = map[string]bool{"old-c0": true}
	f.apps.Resume(context.Background())
	if left := f.engine.running(); !slices.Equal(left, []string{"old-c0"}) {
		t.Fatalf("containers = %v", left)
	}
	f.engine.stuck = nil
	f.tick()
	if left := f.engine.running(); len(left) != 0 {
		t.Errorf("containers = %v", left)
	}
}

func TestBaseAppDoesNotRetryAFailedBuild(t *testing.T) {
	f := newBaseFixture()
	f.engine.setDown(true)
	f.engine.buildCode = 1
	_ = f.wants.Want("/src/app")
	f.apps.Resume(context.Background())
	f.tick()
	f.engine.setDown(false)
	for range 3 {
		f.tick()
	}
	got, _ := f.apps.Get(context.Background(), "/wt/feature")
	if got.State != checkout.BaseAppStateFailed || !strings.HasPrefix(got.Detail, "the build exited with code 1") {
		t.Errorf("after a failed build: %+v", got)
	}
	if len(f.engine.specs) != 1 {
		t.Errorf("containers started = %d, want 1", len(f.engine.specs))
	}
}

func TestBaseAppRetriesABuildTheEngineCutShort(t *testing.T) {
	f := newBaseFixture()
	ctx := context.Background()
	copied := f.apps.Copy
	f.apps.Copy = func(context.Context, string, string, []string) error {
		f.engine.setDown(true)
		return errEngineDown
	}
	if _, err := f.apps.Start(ctx, "/wt/feature"); err != nil {
		t.Fatal(err)
	}
	f.apps.Copy = copied
	f.engine.setDown(false)
	f.tick()
	if got, _ := f.apps.Get(ctx, "/wt/feature"); got.State != checkout.BaseAppStateRunning {
		t.Errorf("after the engine came back: %+v", got)
	}
}

// The first engine stops during the build and another one answers from then
// on, which says nothing about the commit either.
func TestBaseAppRetriesABuildLostToAnotherEngine(t *testing.T) {
	f := newBaseFixture()
	ctx := context.Background()
	f.engine.moveTo("unix:///first.sock", "")
	copied := f.apps.Copy
	f.apps.Copy = func(context.Context, string, string, []string) error {
		f.engine.moveTo("tcp://build:2375", "build")
		return errors.New("no such container")
	}
	if _, err := f.apps.Start(ctx, "/wt/feature"); err != nil {
		t.Fatal(err)
	}
	f.apps.Copy = copied
	f.tick()
	if got, _ := f.apps.Get(ctx, "/wt/feature"); got.State != checkout.BaseAppStateRunning {
		t.Errorf("after another engine took over: %+v", got)
	}
	// The app is reached where that engine publishes its ports.
	if want := "http://build:50002/health"; !slices.Contains(f.http.gets, want) {
		t.Errorf("asked %v, want %s", f.http.gets, want)
	}
}

func TestBaseAppOfAFolderOutsideARepository(t *testing.T) {
	f := newBaseFixture()
	if _, err := f.apps.Start(context.Background(), "/tmp/x"); !errors.Is(err, ErrBaseAppNoRepo) {
		t.Fatalf("err = %v", err)
	}
}

func equalBaseApp(a, b checkout.BaseApp) bool {
	if (a.StartedAt == nil) != (b.StartedAt == nil) || (a.StartedAt != nil && !a.StartedAt.Equal(*b.StartedAt)) {
		return false
	}
	if (a.Update == nil) != (b.Update == nil) || (a.Update != nil && *a.Update != *b.Update) {
		return false
	}
	a.StartedAt, b.StartedAt, a.Update, b.Update = nil, nil, nil, nil
	return a == b
}

// People keep the settings out of Git, and then the commit has none.
func TestBaseAppReadsSettingsKeptOutOfGit(t *testing.T) {
	f := newBaseFixture()
	f.files.m = map[string]string{"/src/app/.redpact/settings.json": baseAppSettings}
	got, err := f.apps.Start(context.Background(), "/wt/feature")
	if err != nil {
		t.Fatal(err)
	}
	if got.State != checkout.BaseAppStateRunning {
		t.Fatalf("state = %s (%s), want running", got.State, got.Detail)
	}
	if !slices.Equal(*f.copies, []string{"app1 from " + baseDir}) {
		t.Errorf("copies = %v, want the commit's files", *f.copies)
	}
}
