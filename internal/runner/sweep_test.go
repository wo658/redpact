package runner

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
)

const home = "3f2a9c1e0b7d"

var now = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

type fakeEngine struct {
	containers []docker.Container
	volumes    []docker.Volume
	listErr    error
	failRemove map[string]bool
	lists      []map[string]string
	removed    []string
}

func matches(labels, want map[string]string) bool {
	for k, v := range want {
		if labels[k] != v {
			return false
		}
	}
	return true
}

func (f *fakeEngine) Containers(_ context.Context, labels map[string]string) ([]docker.Container, error) {
	f.lists = append(f.lists, labels)
	if f.listErr != nil {
		return nil, f.listErr
	}
	var out []docker.Container
	for _, c := range f.containers {
		if matches(c.Labels, labels) {
			out = append(out, c)
		}
	}
	return out, nil
}

func (f *fakeEngine) Volumes(_ context.Context, labels map[string]string) ([]docker.Volume, error) {
	f.lists = append(f.lists, labels)
	if f.listErr != nil {
		return nil, f.listErr
	}
	var out []docker.Volume
	for _, v := range f.volumes {
		if matches(v.Labels, labels) {
			out = append(out, v)
		}
	}
	return out, nil
}

func (f *fakeEngine) Remove(_ context.Context, id string) error {
	if f.failRemove[id] {
		return errors.New("engine said no")
	}
	f.removed = append(f.removed, "container:"+id)
	return nil
}

func (f *fakeEngine) StopContainer(_ context.Context, id string) error {
	f.removed = append(f.removed, "stop:"+id)
	return nil
}

func (f *fakeEngine) RemoveVolume(_ context.Context, name string) error {
	if f.failRemove[name] {
		return errors.New("engine said no")
	}
	f.removed = append(f.removed, "volume:"+name)
	return nil
}

// fakeRuns knows live run IDs and the runs queued or running.
type fakeRuns struct {
	live   map[string]bool
	active []Run
}

func (f fakeRuns) Live(run string) bool { return f.live[run] }

func (f fakeRuns) Active() ([]Run, error) { return f.active, nil }

func live(ids ...string) fakeRuns {
	f := fakeRuns{live: map[string]bool{}}
	for _, id := range ids {
		f.live[id] = true
	}
	return f
}

type fakeUses struct {
	at        map[string]time.Time
	forgotten []string
}

func (f *fakeUses) LastUsed(checkout string) (time.Time, bool, error) {
	at, ok := f.at[checkout]
	return at, ok, nil
}

func (f *fakeUses) Forget(checkout string) error {
	f.forgotten = append(f.forgotten, checkout)
	return nil
}

// paths holds the folders that exist; /repo, the parent of every test
// worktree, always does.
type paths map[string]bool

func (p paths) Exists(path string) (bool, error) { return path == "/repo" || p[path], nil }

func runContainer(id, run, kind, checkout, state string) docker.Container {
	return docker.Container{ID: id, State: state, Labels: map[string]string{
		docker.LabelHome: home, docker.LabelKind: kind, docker.LabelRun: run, docker.LabelCheckout: checkout,
	}}
}

func workspace(checkout, worktree string, created time.Time) docker.Volume {
	return docker.Volume{Name: docker.WorkspaceVolume(home, checkout), CreatedAt: created, Labels: map[string]string{
		docker.LabelHome: home, docker.LabelKind: docker.KindWorkspace,
		docker.LabelCheckout: checkout, docker.LabelWorktree: worktree,
	}}
}

func vol(checkout string) string { return "volume:" + docker.WorkspaceVolume(home, checkout) }

func none() Swept { return Swept{Containers: map[string]int{}, Volumes: map[string]int{}} }

func TestSweep(t *testing.T) {
	fresh := now.Add(-time.Hour)
	old := now.Add(-8 * 24 * time.Hour)
	oneVolume := Swept{Containers: map[string]int{}, Volumes: map[string]int{docker.KindWorkspace: 1}}
	tests := []struct {
		name        string
		containers  []docker.Container
		volumes     []docker.Volume
		runs        fakeRuns
		uses        map[string]time.Time
		paths       paths
		sweeps      int
		wantRemoved []string
		wantSwept   Swept
	}{
		{
			name: "containers of runs that are not live go",
			containers: []docker.Container{
				runContainer("a", "r1", docker.KindWorkspace, "c1", "running"),
				runContainer("b", "r1", docker.KindService, "c1", "running"),
				runContainer("c", "r2", docker.KindService, "c2", "exited"),
			},
			runs:        live("r2"),
			sweeps:      1,
			wantRemoved: []string{"container:a", "container:b"},
			wantSwept:   Swept{Containers: map[string]int{docker.KindWorkspace: 1, docker.KindService: 1}, Volumes: map[string]int{}},
		},
		{
			name: "a container without a run is not a run's",
			containers: []docker.Container{{ID: "x", State: "running", Labels: map[string]string{
				docker.LabelHome: home, docker.LabelKind: docker.KindService,
			}}},
			runs:      live(),
			sweeps:    1,
			wantSwept: none(),
		},
		{
			name:      "a missing worktree keeps its volume for one sweep",
			volumes:   []docker.Volume{workspace("c1", "/repo/gone", fresh)},
			uses:      map[string]time.Time{"c1": fresh},
			runs:      live(),
			sweeps:    1,
			wantSwept: none(),
		},
		{
			name:        "a worktree missing for two sweeps loses its volume",
			volumes:     []docker.Volume{workspace("c1", "/repo/gone", fresh)},
			uses:        map[string]time.Time{"c1": fresh},
			runs:        live(),
			sweeps:      2,
			wantRemoved: []string{vol("c1")},
			wantSwept:   oneVolume,
		},
		{
			// An unmounted disk looks like a missing folder; only a
			// folder whose parent is there is known to be deleted.
			name:      "a worktree whose parent is missing too is not known to be gone",
			volumes:   []docker.Volume{workspace("c1", "/Volumes/usb/repo/wt", fresh)},
			uses:      map[string]time.Time{"c1": fresh},
			runs:      live(),
			sweeps:    3,
			wantSwept: none(),
		},
		{
			name:      "a worktree that exists keeps its volume",
			volumes:   []docker.Volume{workspace("c1", "/repo/wt", fresh)},
			uses:      map[string]time.Time{"c1": fresh},
			paths:     paths{"/repo/wt": true},
			runs:      live(),
			sweeps:    3,
			wantSwept: none(),
		},
		{
			name:        "a volume no run used for 7 days goes",
			volumes:     []docker.Volume{workspace("c1", "/repo/wt", old), workspace("c2", "/repo/wt2", old)},
			uses:        map[string]time.Time{"c1": old, "c2": now.Add(-6 * 24 * time.Hour)},
			paths:       paths{"/repo/wt": true, "/repo/wt2": true},
			runs:        live(),
			sweeps:      1,
			wantRemoved: []string{vol("c1")},
			wantSwept:   oneVolume,
		},
		{
			name:        "without a recorded use, the volume's age counts",
			volumes:     []docker.Volume{workspace("c1", "/repo/wt", old), workspace("c2", "/repo/wt2", fresh)},
			paths:       paths{"/repo/wt": true, "/repo/wt2": true},
			runs:        live(),
			sweeps:      1,
			wantRemoved: []string{vol("c1")},
			wantSwept:   oneVolume,
		},
		{
			name:       "a running container of the checkout keeps the volume",
			containers: []docker.Container{runContainer("a", "r1", docker.KindWorkspace, "c1", "running")},
			volumes:    []docker.Volume{workspace("c1", "/repo/gone", old)},
			runs:       live("r1"),
			sweeps:     2,
			wantSwept:  none(),
		},
		{
			name:       "a container still starting keeps the volume",
			containers: []docker.Container{runContainer("a", "r1", docker.KindWorkspace, "c1", "created")},
			volumes:    []docker.Volume{workspace("c1", "/repo/gone", old)},
			runs:       live("r1"),
			sweeps:     2,
			wantSwept:  none(),
		},
		{
			// Pulling the image comes before any container exists.
			name:      "a queued or running run of the checkout keeps the volume",
			volumes:   []docker.Volume{workspace("c1", "/repo/gone", old)},
			runs:      fakeRuns{active: []Run{{ID: "r1", Checkout: "c1", Worktree: "/elsewhere"}}},
			sweeps:    2,
			wantSwept: none(),
		},
		{
			name:      "a queued or running run in the worktree keeps the volume",
			volumes:   []docker.Volume{workspace("c1", "/repo/wt", old)},
			paths:     paths{"/repo/wt": true},
			runs:      fakeRuns{active: []Run{{ID: "r1", Checkout: "other", Worktree: "/repo/wt"}}},
			sweeps:    1,
			wantSwept: none(),
		},
		{
			name:        "a container removed in the same sweep no longer holds the volume",
			containers:  []docker.Container{runContainer("a", "r1", docker.KindWorkspace, "c1", "running")},
			volumes:     []docker.Volume{workspace("c1", "/repo/wt", old)},
			paths:       paths{"/repo/wt": true},
			runs:        live(),
			sweeps:      1,
			wantRemoved: []string{"container:a", vol("c1")},
			wantSwept:   Swept{Containers: map[string]int{docker.KindWorkspace: 1}, Volumes: map[string]int{docker.KindWorkspace: 1}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := &fakeEngine{containers: tt.containers, volumes: tt.volumes}
			uses := &fakeUses{at: tt.uses}
			s := &Sweeper{Home: home, Engine: engine, Runs: tt.runs, Uses: uses, Paths: tt.paths, Now: func() time.Time { return now }}
			var got Swept
			for range tt.sweeps {
				var err error
				if got, err = s.Sweep(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			if !slices.Equal(engine.removed, tt.wantRemoved) {
				t.Errorf("removed %v, want %v", engine.removed, tt.wantRemoved)
			}
			if !maps.Equal(got.Containers, tt.wantSwept.Containers) || !maps.Equal(got.Volumes, tt.wantSwept.Volumes) {
				t.Errorf("last sweep = %+v, want %+v", got, tt.wantSwept)
			}
			for _, labels := range engine.lists {
				if labels[docker.LabelHome] != home {
					t.Errorf("listed without the home label: %v", labels)
				}
			}
		})
	}
}

func TestSweepForgetsAWorktreeThatCameBack(t *testing.T) {
	fresh := now.Add(-time.Hour)
	engine := &fakeEngine{volumes: []docker.Volume{workspace("c1", "/repo/wt", fresh)}}
	there := paths{}
	s := &Sweeper{Home: home, Engine: engine, Runs: live(), Uses: &fakeUses{}, Paths: there, Now: func() time.Time { return now }}
	ctx := context.Background()
	_, _ = s.Sweep(ctx) // missing once
	there["/repo/wt"] = true
	_, _ = s.Sweep(ctx) // back: the count starts over
	delete(there, "/repo/wt")
	_, _ = s.Sweep(ctx) // missing once again
	if len(engine.removed) != 0 {
		t.Fatalf("removed %v", engine.removed)
	}
	_, _ = s.Sweep(ctx)
	if len(engine.removed) != 1 {
		t.Fatalf("removed %v after two sweeps in a row", engine.removed)
	}
}

func TestSweepCarriesOnAfterAFailedRemoval(t *testing.T) {
	old := now.Add(-8 * 24 * time.Hour)
	engine := &fakeEngine{
		containers: []docker.Container{runContainer("a", "r1", docker.KindService, "c1", "exited"), runContainer("b", "r2", docker.KindService, "c2", "exited")},
		volumes:    []docker.Volume{workspace("c1", "/repo/wt", old), workspace("c2", "/repo/wt2", old)},
		failRemove: map[string]bool{"a": true, docker.WorkspaceVolume(home, "c1"): true},
	}
	uses := &fakeUses{}
	var log bytes.Buffer
	s := &Sweeper{Home: home, Engine: engine, Runs: live(), Uses: uses, Paths: paths{"/repo/wt": true, "/repo/wt2": true}, Now: func() time.Time { return now }, Log: &log}
	got, err := s.Sweep(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"container:b", vol("c2")}
	if !slices.Equal(engine.removed, want) {
		t.Fatalf("removed %v, want %v", engine.removed, want)
	}
	if got.Containers[docker.KindService] != 1 || got.Volumes[docker.KindWorkspace] != 1 {
		t.Fatalf("swept %+v", got)
	}
	if !slices.Equal(uses.forgotten, []string{"c2"}) {
		t.Fatalf("forgot %v", uses.forgotten)
	}
	if !strings.Contains(log.String(), "engine said no") {
		t.Fatalf("log = %q", log.String())
	}
}

func TestSweepLeavesVolumesWhenContainersCannotBeListed(t *testing.T) {
	engine := &fakeEngine{listErr: errors.New("docker is not running"), volumes: []docker.Volume{workspace("c1", "/repo/gone", now.AddDate(0, -1, 0))}}
	s := &Sweeper{Home: home, Engine: engine, Runs: live(), Uses: &fakeUses{}, Paths: paths{}, Now: func() time.Time { return now }}
	if _, err := s.Sweep(context.Background()); err == nil {
		t.Fatal("no error")
	}
	if len(engine.removed) != 0 {
		t.Fatalf("removed %v", engine.removed)
	}
}

type sweepRoot struct {
	dir string
	err error
}

func (r sweepRoot) Root(context.Context, string) (string, error) { return r.dir, r.err }

func TestRelease(t *testing.T) {
	checkout := evidence.CheckoutID("/repo/wt")
	gone := vol(checkout)
	session := runContainer("kept", "", docker.KindWorkspace, checkout, "running")
	session.Labels[docker.LabelKeep] = "session"
	tests := []struct {
		name       string
		worktree   sweepRoot
		containers []docker.Container
		runs       fakeRuns
		failRemove map[string]bool
		wantCode   ReleaseCode
		wantGone   []string
		wantFailed []string
	}{
		{
			name:       "releases a kept running session after the run ends",
			worktree:   sweepRoot{dir: "/repo/wt"},
			containers: []docker.Container{session},
			wantGone:   []string{"container:kept", gone},
		},
		{
			name:     "removes the worktree's workspace volume",
			worktree: sweepRoot{dir: "/repo/wt"},
			wantGone: []string{gone},
		},
		{
			name:       "refuses while a run of the worktree has a container running",
			worktree:   sweepRoot{dir: "/repo/wt"},
			containers: []docker.Container{runContainer("a", "r1", docker.KindWorkspace, checkout, "running")},
			wantCode:   ReleaseBusy,
		},
		{
			name:       "refuses while a container is still starting",
			worktree:   sweepRoot{dir: "/repo/wt"},
			containers: []docker.Container{runContainer("a", "r1", docker.KindWorkspace, checkout, "created")},
			wantCode:   ReleaseBusy,
		},
		{
			name:       "refuses while a container restarts",
			worktree:   sweepRoot{dir: "/repo/wt"},
			containers: []docker.Container{runContainer("a", "r1", docker.KindService, checkout, "restarting")},
			wantCode:   ReleaseBusy,
		},
		{
			name:     "refuses while a run of the worktree is queued or starting",
			worktree: sweepRoot{dir: "/repo/wt"},
			runs:     fakeRuns{active: []Run{{ID: "r1", Checkout: checkout, Worktree: "/repo/wt"}}},
			wantCode: ReleaseBusy,
		},
		{
			// A stopped container still holds the volume on the engine, so
			// it goes first.
			name:       "a stopped container does not hold it",
			worktree:   sweepRoot{dir: "/repo/wt"},
			containers: []docker.Container{runContainer("a", "r1", docker.KindWorkspace, checkout, "exited")},
			wantGone:   []string{"container:a", gone},
		},
		{
			name:       "says what it removed and what it could not",
			worktree:   sweepRoot{dir: "/repo/wt"},
			containers: []docker.Container{runContainer("a", "r1", docker.KindWorkspace, checkout, "exited"), runContainer("b", "r1", docker.KindService, checkout, "dead")},
			failRemove: map[string]bool{"a": true},
			wantCode:   ReleasePartial,
			wantGone:   []string{"container:b"},
			wantFailed: []string{"a", docker.WorkspaceVolume(home, checkout)},
		},
		{
			name:     "outside a worktree",
			worktree: sweepRoot{err: errors.New("not a git repository")},
			wantCode: ReleaseNoWorktree,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := &fakeEngine{
				containers: tt.containers,
				volumes:    []docker.Volume{workspace(checkout, "/repo/wt", now), workspace("c2", "/repo/other", now)},
				failRemove: tt.failRemove,
			}
			// The volume cannot go while container a still holds it.
			if tt.failRemove["a"] {
				engine.failRemove[docker.WorkspaceVolume(home, checkout)] = true
			}
			uses := &fakeUses{}
			s := &Sweeper{Home: home, Engine: engine, Runs: tt.runs, Uses: uses, Worktree: tt.worktree}
			got, err := s.Release(context.Background(), "/repo/wt/sub")
			if !slices.Equal(engine.removed, tt.wantGone) {
				t.Errorf("removed %v, want %v", engine.removed, tt.wantGone)
			}
			var failed []string
			for _, f := range got.Failed {
				failed = append(failed, f.Name)
			}
			if !slices.Equal(failed, tt.wantFailed) {
				t.Errorf("failed %v, want %v", failed, tt.wantFailed)
			}
			var serr *ReleaseError
			if tt.wantCode != "" {
				if !errors.As(err, &serr) || serr.Code != tt.wantCode {
					t.Fatalf("err = %v, want code %s", err, tt.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Worktree != "/repo/wt" || got.Checkout != checkout || !slices.Equal(got.Volumes, []string{docker.WorkspaceVolume(home, checkout)}) {
				t.Fatalf("released %+v", got)
			}
			if !slices.Equal(uses.forgotten, []string{checkout}) {
				t.Fatalf("forgot %v", uses.forgotten)
			}
		})
	}
}

func TestKeptSessionLifecycle(t *testing.T) {
	tests := []struct {
		name                       string
		last                       time.Duration
		idle                       string
		gone, merged, busy, locked bool
		sweeps                     int
		want                       []string
	}{
		{name: "stops an idle workspace and database", last: time.Hour, sweeps: 1, want: []string{"stop:ws", "stop:db"}},
		{name: "respects a longer configured idle period", last: time.Hour, idle: "2h", sweeps: 1},
		{name: "stops at the configured time", last: time.Minute, idle: "1m", sweeps: 1, want: []string{"stop:ws", "stop:db"}},
		{name: "keeps a session in a queued run", last: time.Hour, merged: true, busy: true, sweeps: 1},
		{name: "leaves an open workspace alone", last: time.Hour, merged: true, locked: true, sweeps: 1},
		{name: "removes a merged session", merged: true, sweeps: 1, want: []string{"container:ws", "container:db", vol("c1")}},
		{name: "removes an expired session", last: MaxIdle + time.Hour, sweeps: 1, want: []string{"container:ws", "container:db", vol("c1")}},
		{name: "keeps a missing session through one sweep", gone: true, sweeps: 1},
		{name: "removes the session when its worktree stays missing", gone: true, sweeps: 2, want: []string{"container:ws", "container:db", vol("c1")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			const root = "/repo/wt"
			ws := runContainer("ws", "", docker.KindWorkspace, "c1", "running")
			db := runContainer("db", "", docker.KindService, "c1", "running")
			for _, c := range []docker.Container{ws, db} {
				c.Labels[docker.LabelKeep] = "session"
				c.Labels[docker.LabelWorktree] = root
			}
			ws.Labels[docker.LabelIdle] = tt.idle
			engine := &fakeEngine{containers: []docker.Container{ws, db}, volumes: []docker.Volume{workspace("c1", root, now)}}
			runs := live()
			if tt.busy {
				runs.active = []Run{{ID: "queued", Worktree: root}}
			}
			s := Sweeper{Home: home, Engine: engine, Runs: runs, Uses: &fakeUses{at: map[string]time.Time{"c1": now.Add(-tt.last)}}, Paths: paths{root: !tt.gone}, Now: func() time.Time { return now }, Merged: func(context.Context, string) (bool, error) { return tt.merged, nil }, TryLock: func(string) (func(), bool, error) { return func() {}, !tt.locked, nil }}
			for range tt.sweeps {
				if _, err := s.Sweep(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
			if !slices.Equal(engine.removed, tt.want) {
				t.Errorf("operations %v, want %v", engine.removed, tt.want)
			}
		})
	}
}

// A person looks at an app for longer than tests sit idle, and the app
// needs its services as long.
func TestSweepKeepsAnAppLongerThanItsSession(t *testing.T) {
	for _, tt := range []struct {
		name string
		last time.Duration
		want []string
	}{
		{name: "past the session's idle time", last: 30 * time.Minute, want: []string{"stop:ws"}},
		{name: "past the app's own", last: AppIdle, want: []string{"stop:ws", "stop:app", "stop:db"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := &fakeEngine{}
			for _, kind := range []string{docker.KindWorkspace, docker.KindApp, docker.KindService} {
				id := map[string]string{docker.KindWorkspace: "ws", docker.KindApp: "app", docker.KindService: "db"}[kind]
				e.containers = append(e.containers, docker.Container{ID: id, State: "running", CreatedAt: now.Add(-tt.last), Labels: map[string]string{
					docker.LabelHome: home, docker.LabelKind: kind, docker.LabelCheckout: "0123456789ab", docker.LabelKeep: "session"}})
			}
			s := &Sweeper{Home: home, Engine: e, Runs: live(), Uses: &fakeUses{}, Now: func() time.Time { return now }}
			if _, err := s.Sweep(context.Background()); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(e.removed, tt.want) {
				t.Errorf("did %v, want %v", e.removed, tt.want)
			}
		})
	}
}

func TestSweepSnapshotBuilder(t *testing.T) {
	for _, locked := range []bool{true, false} {
		b := runContainer("seed", "", docker.KindSnapshotBuilder, "c1", "running")
		e := &fakeEngine{containers: []docker.Container{b}}
		s := Sweeper{Home: home, Engine: e, Runs: live(), Now: func() time.Time { return now }, TryLock: func(key string) (func(), bool, error) {
			if key != docker.SnapshotBuilderLock(b.Labels) {
				t.Fatalf("builder lock = %s", key)
			}
			return func() {}, !locked, nil
		}}
		if _, err := s.Sweep(t.Context()); err != nil {
			t.Fatal(err)
		}
		if len(e.removed) == 0 && !locked || len(e.removed) != 0 && locked {
			t.Fatalf("locked=%t; removed %v", locked, e.removed)
		}
	}
}

func TestSweepLoop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ticks := make(chan time.Time)
	passes := make(chan struct{}, 10)
	results := []error{nil, errors.New("docker is not running"), errors.New("docker is not running"), nil}
	n := 0
	pass := func(context.Context) (Swept, error) {
		defer func() { passes <- struct{}{} }()
		err := results[n]
		n++
		if err != nil {
			return Swept{}, err
		}
		return Swept{Containers: map[string]int{docker.KindService: 2}, Volumes: map[string]int{}}, nil
	}
	var log bytes.Buffer
	done := make(chan struct{})
	go func() { SweepLoop(ctx, pass, ticks, &log); close(done) }()

	wait := func() {
		t.Helper()
		select {
		case <-passes:
		case <-time.After(2 * time.Second):
			t.Fatal("no sweep")
		}
	}
	wait() // at start, without a tick
	for range 3 {
		ticks <- time.Now()
		wait()
	}
	cancel()
	<-done
	got := log.String()
	if strings.Count(got, "docker is not running") != 1 {
		t.Errorf("the same failure is logged more than once:\n%s", got)
	}
	if strings.Count(got, "removed 2 service containers") != 2 {
		t.Errorf("log:\n%s", got)
	}
}

func TestSweptString(t *testing.T) {
	tests := []struct {
		name  string
		swept Swept
		want  string
	}{
		{name: "nothing", swept: Swept{}, want: ""},
		{name: "zero counts", swept: Swept{Containers: map[string]int{docker.KindService: 0}}, want: ""},
		{
			name: "containers before volumes, kinds sorted",
			swept: Swept{
				Containers: map[string]int{docker.KindWorkspace: 1, docker.KindService: 2},
				Volumes:    map[string]int{docker.KindWorkspace: 3},
			},
			want: "2 service containers, 1 workspace containers, 3 workspace volumes",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.swept.String(); got != tt.want {
				t.Errorf("String = %q, want %q", got, tt.want)
			}
		})
	}
}

type schedulerRuns map[string]bool

func (s schedulerRuns) Live(id string) bool { return s[id] }

func TestRecordedRuns(t *testing.T) {
	stored := map[string]evidence.Run{
		"queued":   {Info: evidence.Info{ID: "queued", CheckoutID: "c1", Worktree: "/wt1", Status: evidence.StatusQueued}},
		"running":  {Info: evidence.Info{ID: "running", CheckoutID: "c2", Worktree: "/wt2", Status: evidence.StatusRunning}},
		"finished": {Info: evidence.Info{ID: "finished", CheckoutID: "c3", Worktree: "/wt3", Status: evidence.StatusFinished}},
	}
	r := RecordedRuns{
		Scheduler: schedulerRuns{"in-scheduler": true},
		Runs: func() ([]evidence.Run, error) {
			return []evidence.Run{stored["queued"], stored["running"], stored["finished"]}, nil
		},
		Load: func(id string) (evidence.Run, error) {
			run, ok := stored[id]
			if !ok {
				return evidence.Run{}, fs.ErrNotExist
			}
			return run, nil
		},
	}
	for id, want := range map[string]bool{"in-scheduler": true, "queued": true, "running": true, "finished": false, "unknown": false} {
		if got := r.Live(id); got != want {
			t.Errorf("Live(%s) = %v, want %v", id, got, want)
		}
	}
	active, err := r.Active()
	if err != nil {
		t.Fatal(err)
	}
	want := []Run{{ID: "queued", Checkout: "c1", Worktree: "/wt1"}, {ID: "running", Checkout: "c2", Worktree: "/wt2"}}
	if !slices.Equal(active, want) {
		t.Errorf("Active = %v, want %v", active, want)
	}
	// Outside the runtime there is no scheduler; the records still say.
	r.Scheduler = nil
	if !r.Live("running") || r.Live("in-scheduler") {
		t.Error("without a scheduler, Live does not follow the records")
	}
}
