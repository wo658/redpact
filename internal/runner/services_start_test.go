package runner

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/proc"
)

const list = `{
  "name": "community",
  "repos": {"channel-api": "/src/channel-api", "web": "/src/web"},
  "services": {
    "mysql": {"from": "channel-api/compose.yml", "env": {"MYSQL_DATABASE": "test"},
              "exports": {"DB_URL": "mysql://{host}:{port:3306}/test"}},
    "llm":   {"provider": "external", "variants": {"mock": {"env": {"LLM_URL": "http://mock"}},
                                                    "api": {"env": {"LLM_URL": "https://llm"}, "secrets": ["LLM_KEY"]}}},
    "api":   {"app": "channel-api", "uses": ["mysql", "llm"]},
    "web":   {"app": "web", "uses": ["api"]},
    "worker": {"provider": "process", "command": "./worker"}
  }
}`

const apiSettings = `{"tests": {"u": {"mode": "in-process", "command": "x"}},
  "app": {"build": "make", "command": "./api", "env": {"SERVER_PORT": "{port}"}, "ready": {"path": "/health"}}}`

type fakeServicesGit struct {
	// tree is the code every worktree holds.
	tree     string
	seed     string
	base     string
	detached *[]string
}

func (g fakeServicesGit) Checkout(_ context.Context, dir string) (string, string, error) {
	switch {
	case strings.HasPrefix(dir, "/src/web"), strings.HasPrefix(dir, "/wt/web"):
		return "/src/web", "", nil
	case strings.HasPrefix(dir, "/src/channel-api"), strings.HasPrefix(dir, "/wt/ca"):
		return "/src/channel-api", "", nil
	}
	return "/other", "", nil
}

func (g fakeServicesGit) Source(context.Context, string) (evidence.SourceState, error) {
	return evidence.SourceState{Tree: g.tree}, nil
}

func (g fakeServicesGit) Base(context.Context, string) (string, error) { return "main", nil }

func (g fakeServicesGit) Resolve(_ context.Context, _, rev string) (string, error) {
	if rev == "main" || rev == "main^{commit}" {
		return g.base, nil
	}
	return "", nil
}

func (g fakeServicesGit) TrackedFile(context.Context, string, string, string) ([]byte, bool, error) {
	return []byte(g.seed), g.seed != "", nil
}

func (g fakeServicesGit) Detached(_ context.Context, _, path, _ string) error {
	if g.detached != nil {
		*g.detached = append(*g.detached, path)
	}
	return nil
}

type fakeLists map[string]string

func (l fakeLists) ListNames() ([]string, error) {
	var out []string
	for k := range l {
		out = append(out, k)
	}
	slices.Sort(out)
	return out, nil
}

func (l fakeLists) LoadList(name string) ([]byte, error) { return []byte(l[name]), nil }

type fakeServiceFiles struct {
	mu sync.Mutex
	m  map[string]string
}

func (f *fakeServiceFiles) ReadFile(p string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.m[p]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return []byte(v), nil
}

func (f *fakeServiceFiles) ReadScript(root, path string) ([]byte, error) {
	return f.ReadFile(filepath.Join(root, path))
}

func (f *fakeServiceFiles) WriteFile(p string, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.m[p] = string(data)
	return nil
}

type fakeCompose struct{ read *[]string }

func (c fakeCompose) Read(_ context.Context, path, root string) (config.ComposeFile, error) {
	if c.read != nil {
		*c.read = append(*c.read, path+" in "+root)
	}
	if path != root+"/compose.yml" {
		return config.ComposeFile{}, fmt.Errorf("unexpected %s in %s", path, root)
	}
	return config.ComposeFile{Services: map[string]config.ComposeService{
		"mysql": {Image: "mysql:8.4", Env: map[string]string{"MYSQL_ROOT_PASSWORD": "pw"}, Ports: []int{3306}, Ready: []string{"mysqladmin", "ping"},
			Mounts: []config.Mount{{Source: root + "/db", Target: "/init", ReadOnly: true}}},
	}}, nil
}

type fakeServiceContainers struct {
	mu      sync.Mutex
	started []docker.Spec
	removed []string
	readyIn int // Exec fails this many times first
	exits   bool
	hangs   bool // Exec blocks until it is canceled
	reuse   bool // Start finds the container already running
}

func (c *fakeServiceContainers) Start(_ context.Context, spec docker.Spec) (docker.Started, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.started = append(c.started, spec)
	ports := map[int]int{}
	for i, p := range spec.Ports {
		ports[p] = 50000 + i
	}
	svc := spec.Labels[docker.LabelService]
	return docker.Started{ID: "c-" + svc, Name: "redpact-" + svc, Host: "localhost", Ports: ports, Reused: c.reuse}, nil
}

func (c *fakeServiceContainers) Exec(ctx context.Context, _ string, _ []string) (int, error) {
	if c.hangs {
		<-ctx.Done()
		return -1, ctx.Err()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.readyIn > 0 {
		c.readyIn--
		return 1, nil
	}
	return 0, nil
}

func (c *fakeServiceContainers) Running(context.Context, string) (bool, error) { return !c.exits, nil }

func (c *fakeServiceContainers) Logs(context.Context, string, int) string {
	return "mysqld: out of memory"
}

func (c *fakeServiceContainers) Remove(_ context.Context, id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.removed = append(c.removed, id)
	return nil
}

type fakeProcess struct {
	exited chan struct{}
	code   int
	log    *[]string
	name   string
}

func (p *fakeProcess) Exited() <-chan struct{} { return p.exited }
func (p *fakeProcess) ExitCode() int           { return p.code }
func (p *fakeProcess) Stop()                   { *p.log = append(*p.log, "stop "+p.name) }

type fakeShell struct {
	mu        sync.Mutex
	log       []string
	envs      map[string][]string
	buildCode int
	dies      bool
}

func (s *fakeShell) Run(_ context.Context, dir, line string, env []string, _ io.Writer) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.log = append(s.log, "build "+line+" in "+dir)
	if _, ok := envOf(env)["PORT"]; ok {
		s.log = append(s.log, "build got PORT")
	}
	return s.buildCode, nil
}

func (s *fakeShell) Start(dir, line string, env []string, _ io.Writer) (proc.Process, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.log = append(s.log, "start "+line+" in "+dir)
	if s.envs == nil {
		s.envs = map[string][]string{}
	}
	s.envs[dir] = env
	p := &fakeProcess{exited: make(chan struct{}), log: &s.log, name: dir}
	if s.dies {
		p.code = 3
		close(p.exited)
	}
	return p, nil
}

type fakeNetwork struct {
	next  int
	log   *[]string
	mu    sync.Mutex
	dials []string
}

func (n *fakeNetwork) FreePort() (int, error) {
	if n.log != nil {
		*n.log = append(*n.log, "free port")
	}
	n.next++
	return 41000 + n.next, nil
}

func (n *fakeNetwork) Dial(_ context.Context, host string, port int) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.dials = append(n.dials, fmt.Sprintf("%s:%d", host, port))
	return nil
}

func (*fakeNetwork) Get(_ context.Context, url string) (int, error) {
	if !strings.HasSuffix(url, "/health") {
		return 404, nil
	}
	return 200, nil
}

type fixture struct {
	svc        *Services
	files      *fakeServiceFiles
	containers *fakeServiceContainers
	network    *fakeNetwork
	shell      *fakeShell
	detached   *[]string
	read       *[]string
	locks      *fakeLocks
}

type fakeLocks struct {
	mu   sync.Mutex
	held map[string]bool
	log  []string
}

func (l *fakeLocks) Lock(path string) (func(), error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.held[path] {
		return nil, fmt.Errorf("%s is already locked", path)
	}
	l.held[path] = true
	l.log = append(l.log, "lock "+path)
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.held[path] = false
	}, nil
}

func newFixture() fixture {
	files := &fakeServiceFiles{m: map[string]string{
		"/apps/community/channel-api/abc123/.redpact/settings.json": apiSettings,
		"/apps/community/channel-api/abc123/.git":                   "gitdir: x",
		"/wt/web/.redpact/settings.json":                            `{"tests": {"e2e": {"mode": "in-process", "command": "x"}}, "app": {"command": "npm start"}}`,
	}}
	c := &fakeServiceContainers{}
	sh := &fakeShell{}
	detached, read := &[]string{}, &[]string{}
	locks := &fakeLocks{held: map[string]bool{}}
	clock := time.Unix(0, 0)
	network := &fakeNetwork{log: &sh.log}
	svc := &Services{
		Lists: fakeLists{"community": list}, Git: fakeServicesGit{base: "abc123", detached: detached}, Files: files, Compose: fakeCompose{read: read},
		Containers: c, Shell: sh, Network: network, Locks: locks, AppsDir: "/apps",
		Labels: map[string]string{"redpact.home": "h1"}, Poll: time.Millisecond,
		Now: func() time.Time { clock = clock.Add(time.Second); return clock },
	}
	return fixture{svc: svc, files: files, containers: c, network: network, shell: sh, detached: detached, read: read, locks: locks}
}

func envOf(env []string) map[string]string {
	out := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		out[k] = v
	}
	return out
}

func TestStartRunsAnotherRepositorysAppOnItsServices(t *testing.T) {
	f := newFixture()
	got, stop, err := f.svc.Start(context.Background(), ServiceRequest{Root: "/wt/web", Uses: []string{"api"}, Env: []string{"PATH=/bin", "SECRET_OF_CALLER=x"}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"MYSQL_HOST": "localhost", "MYSQL_PORT": "50000", "MYSQL_PORT_3306": "50000", "DB_URL": "mysql://localhost:50000/test",
		"LLM_URL": "http://mock", "API_HOST": "127.0.0.1", "API_PORT": "41001", "API_URL": "http://127.0.0.1:41001",
	}
	for k, v := range want {
		if got.Env[k] != v {
			t.Errorf("env %s = %q, want %q", k, got.Env[k], v)
		}
	}
	spec := f.containers.started[0]
	if len(spec.Mounts) != 1 || spec.Mounts[0].Source != "/src/channel-api/db" || !spec.Mounts[0].ReadOnly {
		t.Fatalf("mounts = %+v", spec.Mounts)
	}
	if spec.Image != "mysql:8.4" || spec.Env["MYSQL_DATABASE"] != "test" || spec.Env["MYSQL_ROOT_PASSWORD"] != "pw" ||
		spec.Labels["redpact.home"] != "h1" || spec.Labels["redpact.worktree"] != "/wt/web" {
		t.Fatalf("container = %+v", spec)
	}
	appDir := "/apps/community/channel-api/abc123"
	appEnv := envOf(f.shell.envs[appDir])
	if appEnv["SERVER_PORT"] != "41001" || appEnv["PORT"] != "41001" || appEnv["DB_URL"] == "" || appEnv["LLM_URL"] != "http://mock" || appEnv["PATH"] != "/bin" {
		t.Fatalf("app env = %v", appEnv)
	}
	if _, ok := appEnv["SECRET_OF_CALLER"]; ok {
		t.Fatalf("the app got a variable the environment filter drops: %v", appEnv)
	}
	if f.files.m[appDir+".built"] != "abc123" {
		t.Fatalf("no build marker: %v", f.files.m)
	}
	if slices.Contains(f.shell.log, "build got PORT") || slices.Index(f.shell.log, "free port") < slices.Index(f.shell.log, "build make in "+appDir) {
		t.Fatalf("the port was taken before the build: %v", f.shell.log)
	}
	if !slices.Contains(f.locks.log, "lock "+appDir+".lock") {
		t.Fatalf("locks = %v", f.locks.log)
	}
	stop()
	if !slices.Equal(f.containers.removed, []string{"c-mysql"}) || f.shell.log[len(f.shell.log)-1] != "stop "+appDir {
		t.Fatalf("stopped %v, log %v", f.containers.removed, f.shell.log)
	}

	_, stop, err = f.svc.Start(context.Background(), ServiceRequest{Root: "/wt/web", Uses: []string{"api"}})
	if err != nil {
		t.Fatal(err)
	}
	stop()
	builds := 0
	for _, l := range f.shell.log {
		if strings.HasPrefix(l, "build ") {
			builds++
		}
	}
	if builds != 1 {
		t.Fatalf("the same commit was built %d times: %v", builds, f.shell.log)
	}
}

func TestStartRunsTheWorktreesOwnApp(t *testing.T) {
	f := newFixture()
	_, stop, err := f.svc.Start(context.Background(), ServiceRequest{Root: "/wt/web", Uses: []string{"web"}})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if !slices.Contains(f.shell.log, "start npm start in /wt/web") {
		t.Fatalf("log = %v", f.shell.log)
	}
	if envOf(f.shell.envs["/wt/web"])["API_URL"] == "" {
		t.Fatalf("web did not get api's address: %v", f.shell.envs["/wt/web"])
	}
}

func TestStartFails(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*fixture)
		req   ServiceRequest
		want  string
		// removed are the containers stopped after the failure.
		removed []string
	}{
		{"no project", nil, ServiceRequest{Root: "/elsewhere", Uses: []string{"mysql"}}, "belongs to no project", nil},
		{"unknown service", nil, ServiceRequest{Root: "/wt/web", Uses: []string{"redis"}}, `unknown service "redis"`, nil},
		{"container exits", func(f *fixture) { f.containers.exits = true }, ServiceRequest{Root: "/wt/web", Uses: []string{"mysql"}},
			"mysql: the container exited; its last log lines:\nmysqld: out of memory", []string{"c-mysql"}},
		{"container never ready", func(f *fixture) { f.containers.readyIn = 1000 }, ServiceRequest{Root: "/wt/web", Uses: []string{"mysql"}},
			"mysql: not ready after 1m0s", []string{"c-mysql"}},
		{"ready command hangs", func(f *fixture) {
			f.containers.hangs = true
			f.svc.Now = nil
			f.svc.ReadyTimeout = 50 * time.Millisecond
		},
			ServiceRequest{Root: "/wt/web", Uses: []string{"mysql"}}, "mysql: not ready after 50ms", []string{"c-mysql"}},
		{"secret missing", nil, ServiceRequest{Root: "/wt/web", Uses: []string{"llm=api"}}, "secret LLM_KEY is not set", nil},
		{"build fails", func(f *fixture) { f.shell.buildCode = 2 }, ServiceRequest{Root: "/wt/web", Uses: []string{"api"}},
			"api: build failed (exit 2)", []string{"c-mysql"}},
		{"app dies", func(f *fixture) { f.shell.dies = true }, ServiceRequest{Root: "/wt/web", Uses: []string{"api"}},
			"api: exited with code 3 before it was ready", []string{"c-mysql"}},
		{"no app settings", func(f *fixture) {
			f.files.m["/apps/community/channel-api/abc123/.redpact/settings.json"] = `{"tests": {"u": {"mode": "in-process", "command": "x"}}}`
		}, ServiceRequest{Root: "/wt/web", Uses: []string{"api"}}, "channel-api's settings have no app", []string{"c-mysql"}},
		// Host processes cannot be reached from a run's network, so nothing
		// starts.
		{"process on a network", nil, ServiceRequest{Root: "/wt/web", Uses: []string{"worker"}, Network: "redpact-h"},
			"worker runs as a process on this machine, which is not supported with workspace yet", nil},
		{"another repository's app on a network", nil, ServiceRequest{Root: "/wt/web", Uses: []string{"api"}, Network: "redpact-h"},
			"api runs as a process on this machine, which is not supported with workspace yet", nil},
		// web uses only a container here, so its own app is what is refused.
		{"the worktree's own app on a network", func(f *fixture) {
			f.svc.Lists = fakeLists{"community": strings.Replace(list, `"web":   {"app": "web", "uses": ["api"]}`, `"web":   {"app": "web", "uses": ["mysql"]}`, 1)}
		}, ServiceRequest{Root: "/wt/web", Uses: []string{"web"}, Network: "redpact-h"},
			"web runs as a process on this machine, which is not supported with workspace yet", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			if tt.setup != nil {
				tt.setup(&f)
			}
			_, _, err := f.svc.Start(context.Background(), tt.req)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
			if !slices.Equal(f.containers.removed, tt.removed) {
				t.Fatalf("removed %v, want %v", f.containers.removed, tt.removed)
			}
		})
	}
}

func TestStartContainerOnANetwork(t *testing.T) {
	tests := []struct {
		name string
		req  ServiceRequest
		// network is the network the container joins.
		network string
		// labels are the labels the container gets besides home, kind,
		// project and service.
		labels map[string]string
		env    map[string]string
	}{
		{
			"on the host", ServiceRequest{Root: "/wt/ca", Uses: []string{"mysql"}}, "",
			map[string]string{docker.LabelWorktree: "/wt/ca", docker.LabelCheckout: evidence.CheckoutID("/wt/ca")},
			map[string]string{"MYSQL_HOST": "localhost", "MYSQL_PORT": "50000", "MYSQL_PORT_3306": "50000", "DB_URL": "mysql://localhost:50000/test"},
		},
		{
			"on a run's network", ServiceRequest{Root: "/wt/ca", Uses: []string{"mysql"}, Network: "redpact-h", Run: "r1"}, "redpact-h",
			map[string]string{docker.LabelWorktree: "/wt/ca", docker.LabelCheckout: evidence.CheckoutID("/wt/ca"), docker.LabelRun: "r1"},
			map[string]string{"MYSQL_HOST": "redpact-mysql", "MYSQL_PORT": "3306", "MYSQL_PORT_3306": "3306", "DB_URL": "mysql://redpact-mysql:3306/test"},
		},
		{
			"for a base branch app", ServiceRequest{Root: "/wt/ca", Uses: []string{"mysql"}, Network: "redpact-h",
				Labels: map[string]string{docker.LabelBaseApp: "r1", docker.LabelCommit: "abc"}}, "redpact-h",
			map[string]string{docker.LabelWorktree: "/wt/ca", docker.LabelCheckout: evidence.CheckoutID("/wt/ca"),
				docker.LabelBaseApp: "r1", docker.LabelCommit: "abc"},
			map[string]string{"MYSQL_HOST": "redpact-mysql", "MYSQL_PORT": "3306", "MYSQL_PORT_3306": "3306", "DB_URL": "mysql://redpact-mysql:3306/test"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			got, stop, err := f.svc.Start(context.Background(), tt.req)
			if err != nil {
				t.Fatal(err)
			}
			stop()
			spec := f.containers.started[0]
			if spec.Network != tt.network {
				t.Errorf("network = %q, want %q", spec.Network, tt.network)
			}
			labels := map[string]string{"redpact.home": "h1", docker.LabelKind: docker.KindService,
				docker.LabelProject: "community", docker.LabelService: "mysql"}
			maps.Copy(labels, tt.labels)
			if !maps.Equal(spec.Labels, labels) {
				t.Errorf("labels = %v\nwant %v", spec.Labels, labels)
			}
			if !maps.Equal(got.Env, tt.env) {
				t.Errorf("env = %v\nwant %v", got.Env, tt.env)
			}
			// Readiness is checked from this machine, on the published port.
			if !slices.Equal(f.network.dials[:1], []string{"localhost:50000"}) {
				t.Errorf("dials = %v", f.network.dials)
			}
		})
	}
}

func TestStartGivesSecretsFromLocalValues(t *testing.T) {
	f := newFixture()
	got, stop, err := f.svc.Start(context.Background(), ServiceRequest{Root: "/wt/web", Uses: []string{"llm=api"}, Locals: map[string]string{"LLM_KEY": "k"}})
	if err != nil {
		t.Fatal(err)
	}
	stop()
	if got.Env["LLM_KEY"] != "k" || got.Env["LLM_URL"] != "https://llm" {
		t.Fatalf("env = %v", got.Env)
	}
}

func TestPrefixedMarksEachLine(t *testing.T) {
	var b strings.Builder
	w := prefixed(&b, "api")
	_, _ = io.WriteString(w, "one\ntw")
	_, _ = io.WriteString(w, "o\n")
	if b.String() != "[api] one\n[api] two\n" {
		t.Fatalf("got %q", b.String())
	}
}

func TestStartChecksOutAnAppWithoutABuildOnce(t *testing.T) {
	f := newFixture()
	f.files.m["/apps/community/channel-api/abc123/.redpact/settings.json"] = `{"tests": {"u": {"mode": "in-process", "command": "x"}}, "app": {"command": "./api"}}`
	for range 2 {
		_, stop, err := f.svc.Start(context.Background(), ServiceRequest{Root: "/wt/web", Uses: []string{"api"}, Env: []string{}})
		if err != nil {
			t.Fatal(err)
		}
		stop()
	}
	if len(*f.detached) != 1 {
		t.Fatalf("checked out %d times: %v", len(*f.detached), *f.detached)
	}
}

func TestStartChecksOutAgainWhenTheWorktreeIsGone(t *testing.T) {
	f := newFixture()
	f.files.m["/apps/community/channel-api/abc123.built"] = "abc123"
	delete(f.files.m, "/apps/community/channel-api/abc123/.git")
	_, stop, err := f.svc.Start(context.Background(), ServiceRequest{Root: "/wt/web", Uses: []string{"api"}, Env: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	stop()
	if len(*f.detached) != 1 || !slices.Contains(f.shell.log, "build make in /apps/community/channel-api/abc123") {
		t.Fatalf("detached %v, log %v", *f.detached, f.shell.log)
	}
}

func TestStartReadsComposeFromTheTestsOwnWorktree(t *testing.T) {
	f := newFixture()
	_, stop, err := f.svc.Start(context.Background(), ServiceRequest{Root: "/wt/ca", Uses: []string{"mysql"}, Env: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	stop()
	if !slices.Equal(*f.read, []string{"/wt/ca/compose.yml in /wt/ca"}) {
		t.Fatalf("read %v", *f.read)
	}
}

func TestStartSkipsListsThatNoLongerParse(t *testing.T) {
	f := newFixture()
	f.svc.Lists = fakeLists{"aaa-broken": `{"name": "aaa-broken"}`, "community": list}
	if _, stop, err := f.svc.Start(context.Background(), ServiceRequest{Root: "/wt/web", Uses: []string{"llm"}, Env: []string{}}); err != nil {
		t.Fatal(err)
	} else {
		stop()
	}
	_, _, err := f.svc.Start(context.Background(), ServiceRequest{Root: "/elsewhere", Uses: []string{"llm"}, Env: []string{}})
	if err == nil || !strings.Contains(err.Error(), `project "aaa-broken" could not be read`) {
		t.Fatalf("err = %v", err)
	}
}

func TestSessionContainerOutlivesTest(t *testing.T) {
	f := newFixture()
	req := ServiceRequest{Root: "/wt/ca", Uses: []string{"mysql"}, Network: "redpact-h", Keep: true, Run: "first"}
	var spec string
	for _, run := range []string{"first", "second"} {
		req.Run = run
		_, stop, err := f.svc.Start(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		stop()
		labels := f.containers.started[len(f.containers.started)-1].Labels
		if labels[docker.LabelRun] != "" || labels[docker.LabelKeep] != "session" || labels[docker.LabelSpec] == "" || (spec != "" && labels[docker.LabelSpec] != spec) || len(f.containers.removed) > 0 {
			t.Fatalf("session labels = %v, removed = %v", labels, f.containers.removed)
		}
		spec = labels[docker.LabelSpec]
	}
}

func TestBranchSeedIsPrivate(t *testing.T) {
	const script = "redis-cli set counter 40"
	root := "/wt/ca"
	svc := config.Service{Name: "redis", Kind: config.ServiceKindInline, Snapshot: &config.Snapshot{Prepare: "seed.sh", Volume: "/data"}}
	for _, tt := range []struct {
		name, tracked, working string
		kind                   config.ServiceKind
		wantPrivate            bool
	}{
		{"matching base", script, script, config.ServiceKindInline, false},
		{"edited script", script, "redis-cli set counter 90", config.ServiceKindInline, true},
		{"new script", "", script, config.ServiceKindInline, true},
		{"changed compose definition", script, script, config.ServiceKindCompose, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := Services{Git: fakeServicesGit{base: "commit", seed: tt.tracked}, Files: &fakeServiceFiles{m: map[string]string{root + "/seed.sh": tt.working}}, Compose: fakeCompose{}, Locks: &fakeLocks{held: map[string]bool{}}, AppsDir: "/home/apps"}
			service := svc
			service.Kind = tt.kind
			service.Path = "compose.yml"
			service.ComposeService = "mysql"
			got, err := s.snapshot(t.Context(), config.ServiceList{Name: "demo"}, service, root, docker.Spec{Image: "redis"}, nil)
			if err != nil || got.Private != tt.wantPrivate || string(got.Script) != tt.working {
				t.Fatalf("snapshot = %+v, %v; want private %t", got, err, tt.wantPrivate)
			}
		})
	}
}

// Progress says whether a container was started or a running one is used
// again, so a person can tell a fresh service from a reused one.
func TestStartSaysWhetherAContainerIsReused(t *testing.T) {
	tests := []struct {
		name  string
		reuse bool
		want  string
	}{
		{name: "started", want: "redpact: starting mysql (mysql:8.4)\n"},
		{name: "reused", reuse: true, want: "redpact: reusing mysql (mysql:8.4)\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			f.containers.reuse = tt.reuse
			var out bytes.Buffer
			_, stop, err := f.svc.Start(context.Background(), ServiceRequest{Root: "/wt/ca", Uses: []string{"mysql"}, Keep: true, Out: &out})
			if err != nil {
				t.Fatal(err)
			}
			stop()
			if !strings.HasPrefix(out.String(), tt.want) {
				t.Fatalf("progress = %q, want it to begin with %q", out.String(), tt.want)
			}
		})
	}
}

func TestAppDeps(t *testing.T) {
	tests := []struct {
		name string
		root string
		want AppDeps
	}{
		{"an app in a project", "/wt/ca", AppDeps{Project: "community", Uses: []string{"mysql", "llm"}}},
		{"an app using another app", "/wt/web", AppDeps{Project: "community", Uses: []string{"api"}}},
		{"a repository in no project", "/wt/other", AppDeps{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			got, err := f.svc.AppDeps(context.Background(), tt.root)
			if err != nil {
				t.Fatal(err)
			}
			if got.Project != tt.want.Project || !slices.Equal(got.Uses, tt.want.Uses) || len(got.Env) != 0 {
				t.Fatalf("AppDeps(%s) = %+v, want %+v", tt.root, got, tt.want)
			}
		})
	}
}

// Settings kept out of Git can change how a commit is built.
func TestStartReadsAnotherRepositorysSettingsKeptOutOfGit(t *testing.T) {
	f := newFixture()
	delete(f.files.m, "/apps/community/channel-api/abc123/.redpact/settings.json")
	const local = "/src/channel-api/.redpact/settings.json"
	builds := func() (out []string) {
		for _, l := range f.shell.log {
			if strings.HasPrefix(l, "build ") {
				out = append(out, l)
			}
		}
		return out
	}
	for _, step := range []struct {
		settings string
		want     int
	}{{apiSettings, 1}, {apiSettings, 1}, {strings.Replace(apiSettings, `"make"`, `"make all"`, 1), 2}} {
		f.files.m[local] = step.settings
		_, stop, err := f.svc.Start(context.Background(), ServiceRequest{Root: "/wt/web", Uses: []string{"api"}})
		if err != nil {
			t.Fatal(err)
		}
		stop()
		if got := builds(); len(got) != step.want {
			t.Fatalf("builds = %q, want %d", got, step.want)
		}
	}
}
