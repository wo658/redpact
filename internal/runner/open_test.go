package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
)

type fakeWorkspaceEngine struct {
	services []string
	found    map[string]docker.Found
	steps    []string
	spec     docker.IdleSpec
	startErr error
	syncVol  *fakeVolume
	exit     int
	execEnv  []string
	execDir  string
}

func (e *fakeWorkspaceEngine) EnsureNetwork(_ context.Context, name string, labels map[string]string) error {
	e.steps = append(e.steps, "network "+name+" "+labels[docker.LabelKind])
	return nil
}

func (e *fakeWorkspaceEngine) EnsureVolume(_ context.Context, name string, labels map[string]string) error {
	e.steps = append(e.steps, "volume "+name+" "+labels[docker.LabelKind])
	return nil
}

func (e *fakeWorkspaceEngine) RemoveVolume(_ context.Context, name string) error {
	e.steps = append(e.steps, "rm volume "+name)
	e.syncVol = &fakeVolume{}
	return nil
}

func (e *fakeWorkspaceEngine) StartIdle(_ context.Context, spec docker.IdleSpec) (string, error) {
	e.spec = spec
	e.steps = append(e.steps, "start "+spec.Image)
	if spec.Name != "" {
		return spec.Name, e.startErr
	}
	return "c1", e.startErr
}

func (e *fakeWorkspaceEngine) ExecShell(_ context.Context, id, dir string, env []string, line string, out io.Writer) (int, error) {
	e.execEnv, e.execDir = env, dir
	e.steps = append(e.steps, "exec "+id+" "+line)
	return e.exit, nil
}

func (e *fakeWorkspaceEngine) CopyOut(_ context.Context, id, dir, glob, into string) error {
	e.steps = append(e.steps, fmt.Sprintf("copy out %s %s %s %s", id, dir, glob, into))
	return nil
}

func (e *fakeWorkspaceEngine) Find(_ context.Context, name string) (docker.Found, bool, error) {
	f, ok := e.found[name]
	e.steps = append(e.steps, "find "+name)
	return f, ok, nil
}

func (e *fakeWorkspaceEngine) ContainerIDs(_ context.Context, _ map[string]string) ([]string, error) {
	return e.services, nil
}

func (e *fakeWorkspaceEngine) StartContainer(_ context.Context, id string) error {
	e.steps = append(e.steps, "start existing "+id)
	return nil
}

func (e *fakeWorkspaceEngine) Restart(_ context.Context, id string) error {
	e.steps = append(e.steps, "restart "+id)
	return nil
}

func (e *fakeWorkspaceEngine) Remove(_ context.Context, id string) error {
	e.steps = append(e.steps, "rm "+id)
	return nil
}

type fakeScratch struct{ made, removed []string }

func (s *fakeScratch) MkdirTemp() (string, error) {
	s.made = append(s.made, "/tmp/s1")
	return "/tmp/s1", nil
}

func (s *fakeScratch) Mkdir(path string) error { return nil }

func (s *fakeScratch) RemoveAll(path string) error {
	s.removed = append(s.removed, path)
	return nil
}

// fixedRepo is the main worktree of every root.
type fixedRepo string

func (r fixedRepo) Repo(context.Context, string) (string, error) { return string(r), nil }

// touches records each checkout touched, and fails when err is set.
type touches struct {
	used []string
	err  error
	// before, when set, is called first.
	before func()
}

func (u *touches) Touch(checkout string) error {
	if u.before != nil {
		u.before()
	}
	u.used = append(u.used, checkout)
	return u.err
}

func newOpener(e *fakeWorkspaceEngine) (*Opener, *fakeScratch, *touches) {
	sc := &fakeScratch{}
	used := &touches{}
	return &Opener{
		Engine:  e,
		Git:     &fakeWorkspaceGit{tree: "t1", files: []string{"a.kt"}, trees: map[string]bool{}},
		Repo:    fixedRepo("/repos/app"),
		Home:    "h0me",
		Scratch: sc,
		Uses:    used,
		Volume: func(id string) WorkspaceVolume {
			e.steps = append(e.steps, "sync "+id)
			return e.syncVol
		},
	}, sc, used
}

const wt = "/repos/app-wt"

func TestOpen(t *testing.T) {
	e := &fakeWorkspaceEngine{syncVol: &fakeVolume{}}
	o, sc, used := newOpener(e)
	usedFirst := false
	used.before = func() { usedFirst = len(e.steps) == 0 }
	ws := config.Workspace{Image: "eclipse-temurin:21-jdk", Cache: []string{"/root/.gradle"}, Docker: true, Keep: config.KeepRun}
	var out bytes.Buffer
	s, err := o.open(context.Background(), wt, ws, false, "run-1", &out)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	checkout, repo := evidence.CheckoutID(wt), evidence.RepoID("/repos/app")
	cache := docker.CacheVolume("h0me", repo, "/root/.gradle")
	want := []string{
		"network redpact-h0me network",
		"find " + docker.WorkspaceContainer("h0me", checkout),
		"volume " + docker.WorkspaceVolume("h0me", checkout) + " workspace",
		"volume " + cache + " cache",
		"start eclipse-temurin:21-jdk",
		"sync c1",
	}
	if !slices.Equal(e.steps, want) {
		t.Fatalf("steps:\n%s\nwant:\n%s", strings.Join(e.steps, "\n"), strings.Join(want, "\n"))
	}
	if e.spec.Network != "redpact-h0me" || !e.spec.Docker ||
		!maps.Equal(e.spec.Volumes, map[string]string{docker.WorkspaceVolume("h0me", checkout): config.WorkspaceDir, cache: "/root/.gradle"}) {
		t.Fatalf("spec = %+v", e.spec)
	}
	if e.spec.Labels[docker.LabelRun] != "run-1" || e.spec.Labels[docker.LabelHome] != "h0me" ||
		e.spec.Labels[docker.LabelCheckout] != checkout || e.spec.Labels[docker.LabelKind] != docker.KindWorkspace {
		t.Fatalf("labels = %v", e.spec.Labels)
	}
	if !slices.Equal(used.used, []string{checkout}) {
		t.Fatalf("Touch got %v", used.used)
	}
	if !usedFirst {
		t.Fatal("Touch came after the volume was touched; a sweep in between could take a volume about to be used")
	}
	if !strings.Contains(out.String(), "copied 1 file") {
		t.Fatalf("output = %q", out.String())
	}
	if s.Network() != "redpact-h0me" {
		t.Fatalf("Network = %q", s.Network())
	}

	e.steps = nil
	code, err := s.Run(context.Background(), "server", "./gradlew test", []string{"CI=true"}, io.Discard)
	if err != nil || code != 0 || e.execDir != "/workspace/server" || !slices.Equal(e.execEnv, []string{"CI=true"}) {
		t.Fatalf("Run = %d, %v in %q with %v", code, err, e.execDir, e.execEnv)
	}
	into := s.Scratch("unit")
	if err := s.Collect(context.Background(), "server", "build/*.xml", into); err != nil {
		t.Fatal(err)
	}
	s.Close()
	want = []string{"exec c1 ./gradlew test", "copy out c1 /workspace/server build/*.xml " + into, "rm c1"}
	if !slices.Equal(e.steps, want) {
		t.Fatalf("steps:\n%s\nwant:\n%s", strings.Join(e.steps, "\n"), strings.Join(want, "\n"))
	}
	if !slices.Contains(sc.removed, "/tmp/s1") {
		t.Fatalf("scratch folders not removed: %v", sc.removed)
	}
}

func TestOpenFreshReplacesTheWorkspaceVolume(t *testing.T) {
	e := &fakeWorkspaceEngine{syncVol: &fakeVolume{}}
	o, _, _ := newOpener(e)
	if _, err := o.open(context.Background(), wt, config.Workspace{Image: "x", Keep: config.KeepRun}, true, "", io.Discard); err != nil {
		t.Fatal(err)
	}
	vol := docker.WorkspaceVolume("h0me", evidence.CheckoutID(wt))
	i, j := slices.Index(e.steps, "rm volume "+vol), slices.Index(e.steps, "volume "+vol+" workspace")
	if i < 0 || j < i {
		t.Fatalf("steps %q: want the volume removed, then made again", e.steps)
	}
}

func TestOpenRemovesTheContainerWhenSyncFails(t *testing.T) {
	e := &fakeWorkspaceEngine{syncVol: &fakeVolume{copyErr: errors.New("tar: disk full")}}
	o, sc, _ := newOpener(e)
	_, err := o.open(context.Background(), wt, config.Workspace{Image: "x", Keep: config.KeepRun}, false, "", io.Discard)
	if err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("err = %v", err)
	}
	if e.steps[len(e.steps)-1] != "rm c1" || !slices.Contains(sc.removed, "/tmp/s1") {
		t.Fatalf("steps %q, removed %v: want the container and scratch gone", e.steps, sc.removed)
	}
}

func TestRunRestartsAfterACanceledCommand(t *testing.T) {
	e := &fakeWorkspaceEngine{syncVol: &fakeVolume{}}
	o, _, _ := newOpener(e)
	s, err := o.open(context.Background(), wt, config.Workspace{Image: "x", Keep: config.KeepRun}, false, "", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	e.steps = nil
	_, _ = s.Run(ctx, "", "sleep 100", nil, io.Discard)
	if !slices.Contains(e.steps, "restart c1") {
		t.Fatalf("steps %q: a canceled command may still run in the container, so it restarts", e.steps)
	}
}

func sessionSteps(t *testing.T, found map[string]docker.Found, fresh bool) (*fakeWorkspaceEngine, *WorkspaceSession) {
	t.Helper()
	e := &fakeWorkspaceEngine{syncVol: &fakeVolume{}, found: found}
	o, _, _ := newOpener(e)
	s, err := o.open(context.Background(), wt, config.Workspace{Image: "x", Keep: config.KeepSession}, fresh, "run-1", io.Discard)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return e, s
}

func TestOpenSession(t *testing.T) {
	name := docker.WorkspaceContainer("h0me", evidence.CheckoutID(wt))
	vol := docker.WorkspaceVolume("h0me", evidence.CheckoutID(wt))
	e, _ := sessionSteps(t, nil, false)
	spec := e.spec
	want := specHash(spec)
	if spec.Name != name || spec.Labels[docker.LabelKeep] != string(config.KeepSession) ||
		spec.Labels[docker.LabelSpec] != want || spec.Labels[docker.LabelRun] != "" {
		t.Fatalf("spec = %+v; want the session's name and labels, no run label", spec)
	}
	// The session container carries its owner's labels.
	mine := map[string]string{docker.LabelHome: "h0me", docker.LabelKind: docker.KindWorkspace,
		docker.LabelCheckout: evidence.CheckoutID(wt), docker.LabelWorktree: wt, docker.LabelKeep: string(config.KeepSession)}
	tests := []struct {
		name  string
		found map[string]docker.Found
		fresh bool
		want  []string
		not   []string
	}{
		{"running, same spec", map[string]docker.Found{name: {ID: "k1", Running: true, Spec: want, Labels: mine}}, false,
			[]string{"sync k1"}, []string{"start x", "start existing k1", "rm k1"}},
		{"stopped", map[string]docker.Found{name: {ID: "k1", Spec: want, Labels: mine}}, false,
			[]string{"start existing k1", "sync k1"}, []string{"start x", "rm k1"}},
		{"other spec", map[string]docker.Found{name: {ID: "k1", Running: true, Spec: "old", Labels: mine}}, false,
			[]string{"rm k1", "start x", "sync " + name}, []string{"start existing k1"}},
		{"full run", map[string]docker.Found{name: {ID: "k1", Running: true, Spec: want, Labels: mine}}, true,
			[]string{"rm k1", "rm volume " + vol, "start x"}, []string{"start existing k1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, s := sessionSteps(t, tt.found, tt.fresh)
			s.Close()
			last := -1
			for _, w := range tt.want {
				i := slices.Index(e.steps, w)
				if i <= last {
					t.Fatalf("steps %q: want %q after the steps before it", e.steps, w)
				}
				last = i
			}
			for _, n := range tt.not {
				if slices.Contains(e.steps, n) {
					t.Fatalf("steps %q: want no %q", e.steps, n)
				}
			}
		})
	}
}

func TestOpenRefusesAnotherOwnersContainer(t *testing.T) {
	name := docker.WorkspaceContainer("h0me", evidence.CheckoutID(wt))
	other := map[string]string{docker.LabelHome: "h0me", docker.LabelKind: docker.KindWorkspace,
		docker.LabelCheckout: evidence.CheckoutID(wt), docker.LabelWorktree: "/elsewhere", docker.LabelKeep: string(config.KeepSession)}
	e := &fakeWorkspaceEngine{syncVol: &fakeVolume{}, found: map[string]docker.Found{name: {ID: "k1", Running: true, Labels: other}}}
	o, _, _ := newOpener(e)
	_, err := o.open(context.Background(), wt, config.Workspace{Image: "x", Keep: config.KeepSession}, false, "run-1", io.Discard)
	if err == nil || !strings.Contains(err.Error(), "belongs to another owner") {
		t.Fatalf("open = %v, want the name refused as another owner's", err)
	}
	if slices.Contains(e.steps, "rm k1") {
		t.Fatalf("steps %q: another owner's container must not be removed", e.steps)
	}
}

func TestOpenLocksTheCheckoutUntilClose(t *testing.T) {
	e := &fakeWorkspaceEngine{syncVol: &fakeVolume{}}
	o, _, _ := newOpener(e)
	var held []string
	o.Lock = func(checkout string) (func(), error) {
		held = append(held, "lock "+checkout)
		return func() { held = append(held, "unlock "+checkout) }, nil
	}
	s, err := o.Open(context.Background(), wt, config.Workspace{Image: "x", Keep: config.KeepRun}, OpenOptions{Run: "r"}, io.Discard)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	id := evidence.CheckoutID(wt)
	if !slices.Equal(held, []string{"lock " + id}) {
		t.Fatalf("held = %q before Close, want the lock only", held)
	}
	s.Close()
	s.Close()
	if !slices.Equal(held, []string{"lock " + id, "unlock " + id}) {
		t.Fatalf("held = %q after Close, want one release", held)
	}
}

// The sweep keeps a volume a run used lately; a use not recorded only lets
// the volume go sooner, so it does not stop the run.
func TestOpenRecordsEachUseBestEffort(t *testing.T) {
	e := &fakeWorkspaceEngine{syncVol: &fakeVolume{}}
	o, _, used := newOpener(e)
	used.err = errors.New("disk full")
	s, err := o.open(context.Background(), wt, config.Workspace{Image: "x", Keep: config.KeepSession}, false, "", io.Discard)
	if err != nil {
		t.Fatalf("open with a failed use record: %v", err)
	}
	s.Close()
	if c := evidence.CheckoutID(wt); !slices.Equal(used.used, []string{c, c}) {
		t.Fatalf("Touch got %v; want the start and the end of the run", used.used)
	}
}

func TestSessionCloseKeepsTheContainer(t *testing.T) {
	e := &fakeWorkspaceEngine{syncVol: &fakeVolume{}}
	o, _, used := newOpener(e)
	s, err := o.open(context.Background(), wt, config.Workspace{Image: "x", Keep: config.KeepSession}, false, "", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	e.steps = nil
	s.Close()
	if len(e.steps) != 0 {
		t.Fatalf("Close: steps %q; a session's container stays for the next run", e.steps)
	}
	// Idle time counts from the run's end.
	if c := evidence.CheckoutID(wt); !slices.Equal(used.used, []string{c, c}) {
		t.Fatalf("Touch got %v; want the start and the end of the run", used.used)
	}
}

func TestFullRunClearsSessionServiceDataBeforeSync(t *testing.T) {
	e := &fakeWorkspaceEngine{syncVol: &fakeVolume{}, services: []string{"redis", "db"}}
	o, _, _ := newOpener(e)
	_, err := o.open(context.Background(), wt, config.Workspace{Image: "x"}, true, "r", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range e.services {
		i := slices.Index(e.steps, "rm "+id)
		if i < 0 || i >= slices.Index(e.steps, "start x") {
			t.Fatalf("service %s was not removed before workspace start: %v", id, e.steps)
		}
	}
}

func TestOpenAfterInterruptedCopyAndRevertedChanges(t *testing.T) {
	e := &fakeWorkspaceEngine{syncVol: &fakeVolume{marker: "t1", copyErr: errors.New("tar interrupted")}}
	o, _, _ := newOpener(e)
	g := &fakeWorkspaceGit{tree: "t2", trees: map[string]bool{"t1": true},
		changes: []evidence.TreeChange{{Status: evidence.ChangeAdded, Path: "residual"}}}
	o.Git = g
	ws := config.Workspace{Image: "x", Keep: config.KeepSession, Cache: []string{"/root/.gradle"}}
	if _, err := o.Open(t.Context(), wt, ws, OpenOptions{}, io.Discard); err == nil {
		t.Fatal("want a copy error")
	}
	if !slices.Equal(e.syncVol.copied, []string{"residual"}) {
		t.Fatalf("copy = %q", e.syncVol.copied)
	}

	// The host deleted the added file again. A diff from t1 is now empty.
	g.tree, g.changes, g.files = "t1", nil, []string{"a.kt"}
	e.syncVol.copyErr = nil
	e.services = []string{"db"}
	e.steps = nil
	e.found = map[string]docker.Found{e.spec.Name: {ID: "old", Running: true, Labels: e.spec.Labels, Spec: e.spec.Labels[docker.LabelSpec]}}
	session, err := o.Open(t.Context(), wt, ws, OpenOptions{}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	vol := docker.WorkspaceVolume("h0me", evidence.CheckoutID(wt))
	var removed []string
	for _, step := range e.steps {
		if strings.HasPrefix(step, "rm ") {
			removed = append(removed, step)
		}
	}
	if !slices.Equal(removed, []string{"rm old", "rm volume " + vol}) || !slices.Equal(e.syncVol.copied, g.files) {
		t.Fatalf("steps %q, copied %q: want only the interrupted workspace replaced and fully copied", e.steps, e.syncVol.copied)
	}
}
