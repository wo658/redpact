package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/app/sweep"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/ident"
	"github.com/wo658/redpact/internal/domain/resource"
)

func TestSweepLoop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ticks := make(chan time.Time)
	passes := make(chan struct{}, 10)
	results := []error{nil, errors.New("docker is not running"), errors.New("docker is not running"), nil}
	n := 0
	pass := func(context.Context) (sweep.Swept, error) {
		defer func() { passes <- struct{}{} }()
		err := results[n]
		n++
		if err != nil {
			return sweep.Swept{}, err
		}
		return sweep.Swept{Containers: map[string]int{resource.KindService: 2}, Volumes: map[string]int{}}, nil
	}
	var log bytes.Buffer
	done := make(chan struct{})
	go func() { sweepLoop(ctx, pass, ticks, &log); close(done) }()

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

func TestSweeperIsScopedToTheDataFolder(t *testing.T) {
	home := t.TempDir()
	s := sweeper(home, nil, nil)
	if s.Home != ident.Repo(home) {
		t.Errorf("Home = %q, want %q", s.Home, ident.Repo(home))
	}
	if got := workspaceUses(home).Dir; got != filepath.Join(home, "state", "workspaces") {
		t.Errorf("uses in %s", got)
	}
}

type schedulerRuns map[string]bool

func (s schedulerRuns) Live(id string) bool { return s[id] }

func TestRecordedRuns(t *testing.T) {
	stored := map[string]evidence.Run{
		"queued":   {Info: evidence.Info{ID: "queued", CheckoutID: "c1", Worktree: "/wt1", Status: evidence.Queued}},
		"running":  {Info: evidence.Info{ID: "running", CheckoutID: "c2", Worktree: "/wt2", Status: evidence.Running}},
		"finished": {Info: evidence.Info{ID: "finished", CheckoutID: "c3", Worktree: "/wt3", Status: evidence.Finished}},
	}
	r := recordedRuns{
		scheduler: schedulerRuns{"in-scheduler": true},
		runs: func() ([]evidence.Run, error) {
			return []evidence.Run{stored["queued"], stored["running"], stored["finished"]}, nil
		},
		load: func(id string) (evidence.Run, error) {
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
	want := []sweep.Run{{ID: "queued", Checkout: "c1", Worktree: "/wt1"}, {ID: "running", Checkout: "c2", Worktree: "/wt2"}}
	if !slices.Equal(active, want) {
		t.Errorf("Active = %v, want %v", active, want)
	}
	// Outside the runtime there is no scheduler; the records still say.
	r.scheduler = nil
	if !r.Live("running") || r.Live("in-scheduler") {
		t.Error("without a scheduler, Live does not follow the records")
	}
}

func TestWorkspaceRunnerRecordsEachUse(t *testing.T) {
	home := t.TempDir()
	w := workspaceRunner(home)
	if w.o.OnUse == nil {
		t.Fatal("no OnUse")
	}
	w.o.OnUse("0123456789ab")
	if _, ok, err := workspaceUses(home).LastUsed("0123456789ab"); !ok || err != nil {
		t.Fatalf("use not recorded: %v, %v", ok, err)
	}
}
