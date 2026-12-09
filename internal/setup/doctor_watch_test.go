package setup

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/runner"
)

func TestMachineLeavesOutTestPrograms(t *testing.T) {
	svc := DoctorService{
		System:   fakeSystem{paths: map[string]string{"git": "/usr/bin/git", "claude": "/bin/claude"}, outputs: map[string]string{"git version": "git version 2.43.0\n"}},
		Settings: fakeSettings{loaded: runner.Loaded{Settings: config.Settings{Tests: map[string]config.Def{"unit": {Command: "go test ./..."}}}}},
		Docker:   fakeDocker{err: errors.New("no Docker host answered")},
		OS:       "darwin",
	}
	got := svc.Machine(context.Background())
	var names []string
	for _, c := range got.Checks {
		names = append(names, c.Name)
	}
	if !reflect.DeepEqual(names, []string{"git", "docker", "agent"}) || !got.OK {
		t.Fatalf("Machine = %+v, want git, docker and agent, all well enough", got)
	}
}

func TestWatch(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	machine := &fakeMachine{report: Report{OK: true, Checks: []Check{
		{Name: "git", Kind: KindGit, Level: LevelOK},
		{Name: "docker", Kind: KindDocker, Level: LevelOK, Detail: "unix:///docker.sock"},
	}}}
	files := fakeDoctorFiles{
		"/src/api":                          true,
		"/src/web":                          true,
		"/src/web/.redpact/settings.json":   true,
		"/src/gone/.redpact/settings.json":  false,
		"/src/api/.redpact/settings.json":   false,
		"/src/other/.redpact/settings.json": false,
	}
	checkouts := fakeCheckouts{
		{ID: "c1", Repo: "/src/api", RepoID: "r-api", Path: "/wt/api-1"},
		{ID: "c2", Repo: "/src/web", RepoID: "r-web", Path: "/src/web"},
		{ID: "c3", Repo: "/src/api", RepoID: "r-api", Path: "/wt/api-2"},
		// A repository whose folder is gone is not one to set up.
		{ID: "c4", Repo: "/src/gone", RepoID: "r-gone", Path: "/src/gone"},
		// A folder outside any repository has no repository.
		{ID: "c5", Path: "/tmp/x"},
	}
	rt := Runtime{Version: "0.4.0", OS: "darwin", Arch: "arm64", PID: 7, StartedAt: now}
	w := &DoctorWatch{Machine: machine, Checkouts: checkouts, Files: files, Runtime: rt, Now: func() time.Time { return now }, TTL: 10 * time.Second}

	got := w.State(context.Background(), false)
	want := NewEnvironment(machine.report, rt, []Unset{{RepoID: "r-api", Name: "api", Path: "/src/api"}}, now)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("State =\n%+v\nwant\n%+v", got, want)
	}

	// Polls within the TTL share one check.
	now = now.Add(5 * time.Second)
	if again := w.State(context.Background(), false); machine.calls != 1 || !again.CheckedAt.Equal(want.CheckedAt) {
		t.Fatalf("after 5s: %d checks, checked at %v; want the cached one", machine.calls, again.CheckedAt)
	}
	// fresh asks again, as after a person fixed something.
	if fresh := w.State(context.Background(), true); machine.calls != 2 || !fresh.CheckedAt.Equal(now) {
		t.Fatalf("fresh: %d checks, checked at %v", machine.calls, fresh.CheckedAt)
	}
	now = now.Add(11 * time.Second)
	if w.State(context.Background(), false); machine.calls != 3 {
		t.Fatalf("after the TTL: %d checks, want 3", machine.calls)
	}
}

func TestWatchDefaultTTL(t *testing.T) {
	tests := []struct {
		name      string
		after     time.Duration
		wantCalls int
	}{
		{name: "within the default", after: DefaultEnvironmentTTL - time.Second, wantCalls: 1},
		{name: "past the default", after: DefaultEnvironmentTTL, wantCalls: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
			machine := &fakeMachine{}
			w := &DoctorWatch{Machine: machine, Checkouts: fakeCheckouts{}, Files: fakeDoctorFiles{}, Now: func() time.Time { return now }}
			w.State(context.Background(), false)
			now = now.Add(tt.after)
			w.State(context.Background(), false)
			if machine.calls != tt.wantCalls {
				t.Fatalf("checks = %d, want %d", machine.calls, tt.wantCalls)
			}
		})
	}
}

// A canceled request must not leave a canceled check in the cache.
func TestWatchReachable(t *testing.T) {
	tests := []struct {
		name  string
		level Level
		want  bool
	}{
		{name: "Docker answers", level: LevelOK, want: true},
		{name: "Docker does not answer", level: LevelError, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			machine := &fakeMachine{report: Report{Checks: []Check{
				{Name: "docker", Kind: KindDocker, Level: tt.level, Detail: "unix:///docker.sock"},
			}}}
			w := &DoctorWatch{Machine: machine, Checkouts: fakeCheckouts{}, Files: fakeDoctorFiles{}, Now: time.Now, TTL: time.Minute}
			if got := w.Reachable(context.Background()); got != tt.want {
				t.Fatalf("Reachable = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestWatchChecksWithoutTheCallersCancel(t *testing.T) {
	machine := &fakeMachine{}
	w := &DoctorWatch{Machine: machine, Checkouts: fakeCheckouts{}, Files: fakeDoctorFiles{}, Now: time.Now, TTL: time.Minute}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w.State(ctx, false)
	if machine.ctxErr != nil {
		t.Fatalf("the check ran with %v", machine.ctxErr)
	}
}

type fakeMachine struct {
	report Report
	calls  int
	ctxErr error
}

func (f *fakeMachine) Machine(ctx context.Context) Report {
	f.calls++
	f.ctxErr = ctx.Err()
	return f.report
}

type fakeCheckouts []evidence.Checkout

func (f fakeCheckouts) List() []evidence.Checkout { return f }

// fakeDoctorFiles maps paths to whether they exist; others do not.
type fakeDoctorFiles map[string]bool

func (f fakeDoctorFiles) Exists(path string) (bool, error) { return f[path], nil }
