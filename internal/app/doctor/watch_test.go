package doctor

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/prereq"
	"github.com/wo658/redpact/internal/domain/testdef"
)

func TestMachineLeavesOutTestPrograms(t *testing.T) {
	svc := Service{
		System:   fakeSystem{paths: map[string]string{"git": "/usr/bin/git", "claude": "/bin/claude"}, outputs: map[string]string{"git version": "git version 2.43.0\n"}},
		Settings: fakeSettings{loaded: runner.Loaded{Settings: config.Settings{Tests: map[string]testdef.Def{"unit": {Command: "go test ./..."}}}}},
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
	machine := &fakeMachine{report: prereq.Report{OK: true, Checks: []prereq.Check{
		{Name: "git", Kind: prereq.KindGit, Level: prereq.OK},
		{Name: "docker", Kind: prereq.KindDocker, Level: prereq.OK, Detail: "unix:///docker.sock"},
	}}}
	files := fakeFiles{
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
	rt := prereq.Runtime{Version: "0.4.0", OS: "darwin", Arch: "arm64", PID: 7, StartedAt: now}
	w := &Watch{Machine: machine, Checkouts: checkouts, Files: files, Runtime: rt, Now: func() time.Time { return now }, TTL: 10 * time.Second}

	got := w.State(context.Background(), false)
	want := prereq.NewEnvironment(machine.report, rt, []prereq.Unset{{RepoID: "r-api", Name: "api", Path: "/src/api"}}, now)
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

// A canceled request must not leave a canceled check in the cache.
func TestWatchReachable(t *testing.T) {
	tests := []struct {
		name  string
		level prereq.Level
		want  bool
	}{
		{name: "Docker answers", level: prereq.OK, want: true},
		{name: "Docker does not answer", level: prereq.Error, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			machine := &fakeMachine{report: prereq.Report{Checks: []prereq.Check{
				{Name: "docker", Kind: prereq.KindDocker, Level: tt.level, Detail: "unix:///docker.sock"},
			}}}
			w := &Watch{Machine: machine, Checkouts: fakeCheckouts{}, Files: fakeFiles{}, Now: time.Now, TTL: time.Minute}
			if got := w.Reachable(context.Background()); got != tt.want {
				t.Fatalf("Reachable = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestWatchChecksWithoutTheCallersCancel(t *testing.T) {
	machine := &fakeMachine{}
	w := &Watch{Machine: machine, Checkouts: fakeCheckouts{}, Files: fakeFiles{}, Now: time.Now, TTL: time.Minute}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w.State(ctx, false)
	if machine.ctxErr != nil {
		t.Fatalf("the check ran with %v", machine.ctxErr)
	}
}

type fakeMachine struct {
	report prereq.Report
	calls  int
	ctxErr error
}

func (f *fakeMachine) Machine(ctx context.Context) prereq.Report {
	f.calls++
	f.ctxErr = ctx.Err()
	return f.report
}

type fakeCheckouts []evidence.Checkout

func (f fakeCheckouts) List() []evidence.Checkout { return f }

// fakeFiles maps paths to whether they exist; others do not.
type fakeFiles map[string]bool

func (f fakeFiles) Exists(path string) (bool, error) { return f[path], nil }
