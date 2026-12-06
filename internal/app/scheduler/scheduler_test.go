package scheduler

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/app/record"
	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/scope"
)

func TestSubmitRunsInTheBackground(t *testing.T) {
	rec := newFakeRecorder()
	checkouts := &fakeCheckouts{}
	s := New(context.Background(), Deps{Recorder: rec, Records: rec, Checkouts: checkouts})

	// The request's context ends at once, like a client that disconnects.
	reqCtx, cancel := context.WithCancel(context.Background())
	run, err := s.Submit(reqCtx, record.Request{Dir: "/wt/a/sub", Names: []string{"unit"}, Env: []string{"PATH=/bin"}})
	cancel()
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if run.Status != evidence.Queued || run.Worktree != "/wt/a" {
		t.Fatalf("run = %+v, want queued in /wt/a", run.Info)
	}
	rec.release(run.ID)
	s.Close()

	got := rec.executed[run.ID]
	if got.ctxErr != nil {
		t.Fatalf("run executed with a done context (%v), want it to outlive the request", got.ctxErr)
	}
	if !reflect.DeepEqual(got.env, []string{"PATH=/bin"}) {
		t.Fatalf("env = %v, want the request env", got.env)
	}
	if want := []evidence.Status{evidence.Queued, evidence.Finished}; !reflect.DeepEqual(checkouts.statuses(), want) {
		t.Fatalf("checkout notes = %v, want %v", checkouts.statuses(), want)
	}
}

func TestSubmitRejects(t *testing.T) {
	rec := newFakeRecorder()
	rec.queueErr = &runner.Error{Code: runner.NotSetup, Err: errors.New("no settings")}
	s := New(context.Background(), Deps{Recorder: rec, Records: rec, Checkouts: &fakeCheckouts{}})
	defer s.Close()
	_, err := s.Submit(context.Background(), record.Request{Dir: "/wt/a"})
	var rerr *runner.Error
	if !errors.As(err, &rerr) || rerr.Code != runner.NotSetup {
		t.Fatalf("err = %v, want not_setup", err)
	}
}

func TestCloseWaitsAndRejects(t *testing.T) {
	rec := newFakeRecorder()
	s := New(context.Background(), Deps{Recorder: rec, Records: rec, Checkouts: &fakeCheckouts{}})
	run, err := s.Submit(context.Background(), record.Request{Dir: "/wt/a"})
	if err != nil {
		t.Fatal(err)
	}
	closed := make(chan struct{})
	go func() {
		s.Close()
		close(closed)
	}()
	select {
	case <-closed:
		t.Fatal("Close returned while a run was still going")
	case <-time.After(50 * time.Millisecond):
	}
	if _, err := s.Submit(context.Background(), record.Request{Dir: "/wt/a"}); !errors.Is(err, ErrClosed) {
		t.Fatalf("Submit after Close: err = %v, want %v", err, ErrClosed)
	}
	rec.release(run.ID)
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("Close did not return after the run finished")
	}
}

func TestRetest(t *testing.T) {
	rec := newFakeRecorder()
	checkouts := &fakeCheckouts{known: map[string]evidence.Checkout{"aaaaaaaaaaaa": {ID: "aaaaaaaaaaaa", Path: "/wt/a"}}}
	s := New(context.Background(), Deps{Recorder: rec, Records: rec, Checkouts: checkouts, Env: []string{"HOME=/h"}})
	if _, err := s.Retest(context.Background(), "bbbbbbbbbbbb"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Retest of an unknown checkout: err = %v, want %v", err, ErrNotFound)
	}
	run, err := s.Retest(context.Background(), "aaaaaaaaaaaa")
	if err != nil {
		t.Fatalf("Retest: %v", err)
	}
	rec.release(run.ID)
	s.Close()
	if rec.queued[0].Dir != "/wt/a" || rec.queued[0].Names != nil || rec.queued[0].Scope != scope.Full || !reflect.DeepEqual(rec.executed[run.ID].env, []string{"HOME=/h"}) {
		t.Fatalf("retest request = %+v, env %v; want the checkout's default tests with the runtime env", rec.queued[0], rec.executed[run.ID].env)
	}
}

func TestReadRuns(t *testing.T) {
	rec := newFakeRecorder()
	rec.stored = []evidence.Run{
		{Info: evidence.Info{ID: "r3", CheckoutID: "b"}, Tests: []evidence.Test{{Name: "x"}}},
		{Info: evidence.Info{ID: "r2", CheckoutID: "a"}},
		{Info: evidence.Info{ID: "r1", CheckoutID: "a"}},
	}
	s := New(context.Background(), Deps{Recorder: rec, Records: rec, Checkouts: &fakeCheckouts{}})
	defer s.Close()
	tests := []struct {
		checkout string
		limit    int
		want     []string
	}{
		{"", 0, []string{"r3", "r2", "r1"}},
		{"a", 0, []string{"r2", "r1"}},
		{"a", 1, []string{"r2"}},
		{"c", 0, []string{}},
	}
	for _, tt := range tests {
		got, err := s.Runs(tt.checkout, tt.limit)
		if err != nil {
			t.Fatal(err)
		}
		ids := []string{}
		for _, r := range got {
			ids = append(ids, r.ID)
		}
		if !reflect.DeepEqual(ids, tt.want) {
			t.Errorf("Runs(%q, %d) = %v, want %v", tt.checkout, tt.limit, ids, tt.want)
		}
	}
	// The message reaches API clients, so it names the run, not the
	// runtime's files.
	if _, err := s.Run("missing"); !errors.Is(err, ErrNotFound) || err.Error() != "not found: no run missing" {
		t.Fatalf("Run(missing): err = %v, want %v", err, ErrNotFound)
	}
	if _, err := s.Log("r1", "unit"); !errors.Is(err, ErrNotFound) || err.Error() != "not found: run r1 has no log for unit" {
		t.Fatalf("Log of a missing log: err = %v, want %v", err, ErrNotFound)
	}
}

func TestOneRunPerWorktree(t *testing.T) {
	rec := newFakeRecorder()
	s := New(context.Background(), Deps{Recorder: rec, Records: rec, Checkouts: &fakeCheckouts{}, Limit: 4})
	a1 := submit(t, s, "/wt/a")
	a2 := submit(t, s, "/wt/a")
	b1 := submit(t, s, "/wt/b")
	rec.waitStarted(t, a1, b1)
	rec.assertNotStarted(t, a2)
	rec.release(a1)
	rec.waitStarted(t, a2)
	rec.release(a2)
	rec.release(b1)
	s.Close()
}

func TestLimit(t *testing.T) {
	rec := newFakeRecorder()
	s := New(context.Background(), Deps{Recorder: rec, Records: rec, Checkouts: &fakeCheckouts{}, Limit: 1})
	a := submit(t, s, "/wt/a")
	b := submit(t, s, "/wt/b")
	rec.waitStarted(t, a)
	rec.assertNotStarted(t, b)
	rec.release(a)
	rec.waitStarted(t, b)
	rec.release(b)
	s.Close()
}

func TestLive(t *testing.T) {
	rec := newFakeRecorder()
	s := New(context.Background(), Deps{Recorder: rec, Records: rec, Checkouts: &fakeCheckouts{}, Limit: 1})
	a := submit(t, s, "/wt/a")
	b := submit(t, s, "/wt/b")
	rec.waitStarted(t, a)
	if !s.Live(a) {
		t.Errorf("%s runs but is not live", a)
	}
	if s.Live(b) {
		t.Errorf("%s waits in the queue but is live", b)
	}
	rec.release(a)
	rec.waitStarted(t, b)
	if s.Live(a) {
		t.Errorf("%s ended but is still live", a)
	}
	rec.release(b)
	s.Close()
	if s.Live(b) || s.Live("other") {
		t.Error("a run is live after Close")
	}
}

func TestQueuePositions(t *testing.T) {
	rec := newFakeRecorder()
	s := New(context.Background(), Deps{Recorder: rec, Records: rec, Checkouts: &fakeCheckouts{}, Limit: 1})
	if got := s.QueuePositions(); len(got) != 0 {
		t.Fatalf("positions with an empty queue = %v, want none", got)
	}
	a1 := submit(t, s, "/wt/a")
	rec.waitStarted(t, a1)
	b1 := submit(t, s, "/wt/b")
	a2 := submit(t, s, "/wt/a")
	b2 := submit(t, s, "/wt/b")
	c1 := submit(t, s, "/wt/c")

	steps := []struct {
		name    string
		release string
		started string
		want    map[string]int
	}{
		// The running run of /wt/a does not wait; its next run does.
		{name: "one running, four waiting", want: map[string]int{"/wt/b": 1, "/wt/a": 2, "/wt/c": 4}},
		{name: "after the first run", release: a1, started: b1, want: map[string]int{"/wt/a": 1, "/wt/b": 2, "/wt/c": 3}},
		{name: "after the second run", release: b1, started: a2, want: map[string]int{"/wt/b": 1, "/wt/c": 2}},
		{name: "after the third run", release: a2, started: b2, want: map[string]int{"/wt/c": 1}},
		{name: "nothing waits", release: b2, started: c1, want: map[string]int{}},
	}
	for _, st := range steps {
		if st.release != "" {
			rec.release(st.release)
			rec.waitStarted(t, st.started)
		}
		if got := s.QueuePositions(); !reflect.DeepEqual(got, st.want) {
			t.Fatalf("%s: positions = %v, want %v", st.name, got, st.want)
		}
	}
	rec.release(c1)
	s.Close()
}

func TestDefaultLimit(t *testing.T) {
	for cpus, want := range map[int]int{1: 1, 2: 1, 3: 1, 8: 4, 16: 8} {
		if got := DefaultLimit(cpus); got != want {
			t.Errorf("DefaultLimit(%d) = %d, want %d", cpus, got, want)
		}
	}
}

func submit(t *testing.T, s *Service, dir string) string {
	t.Helper()
	run, err := s.Submit(context.Background(), record.Request{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	return run.ID
}

type executed struct {
	env    []string
	ctxErr error
}

// fakeRecorder queues runs at once and holds each execution until released.
type fakeRecorder struct {
	mu       sync.Mutex
	n        int
	queueErr error
	queued   []record.Request
	gates    map[string]chan struct{}
	executed map[string]executed
	stored   []evidence.Run
	started  map[string]bool
	starts   chan string
}

func newFakeRecorder() *fakeRecorder {
	return &fakeRecorder{
		gates:    map[string]chan struct{}{},
		executed: map[string]executed{},
		started:  map[string]bool{},
		starts:   make(chan string, 100),
	}
}

func (f *fakeRecorder) waitStarted(t *testing.T, ids ...string) {
	t.Helper()
	timeout := time.After(2 * time.Second)
	for {
		f.mu.Lock()
		all := true
		for _, id := range ids {
			all = all && f.started[id]
		}
		f.mu.Unlock()
		if all {
			return
		}
		select {
		case <-f.starts:
		case <-timeout:
			t.Fatalf("runs %v did not all start", ids)
		}
	}
}

func (f *fakeRecorder) assertNotStarted(t *testing.T, id string) {
	t.Helper()
	time.Sleep(50 * time.Millisecond)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.started[id] {
		t.Fatalf("run %s started, want it to wait", id)
	}
}

func (f *fakeRecorder) Queue(_ context.Context, req record.Request) (evidence.Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.queueErr != nil {
		return evidence.Run{}, f.queueErr
	}
	f.n++
	f.queued = append(f.queued, req)
	id := fmt.Sprintf("run-%d", f.n)
	f.gates[id] = make(chan struct{})
	worktree := strings.TrimSuffix(req.Dir, "/sub")
	// Checkout IDs are hashes in practice; the worktree reads better here.
	return evidence.Run{Info: evidence.Info{ID: id, CheckoutID: worktree, Worktree: worktree, Status: evidence.Queued}}, nil
}

func (f *fakeRecorder) Execute(ctx context.Context, run evidence.Run, env []string) (evidence.Run, error) {
	f.mu.Lock()
	gate := f.gates[run.ID]
	f.started[run.ID] = true
	f.mu.Unlock()
	f.starts <- run.ID
	<-gate
	f.mu.Lock()
	f.executed[run.ID] = executed{env: env, ctxErr: ctx.Err()}
	f.mu.Unlock()
	run.Status = evidence.Finished
	return run, nil
}

func (f *fakeRecorder) release(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	close(f.gates[id])
}

// Latest lists stored runs in the order given, as the store's index does.
func (f *fakeRecorder) Latest(checkout string, limit int) []evidence.Run {
	out := []evidence.Run{}
	for _, r := range f.stored {
		if (checkout == "" || r.CheckoutID == checkout) && (limit == 0 || len(out) < limit) {
			out = append(out, r)
		}
	}
	return out
}

func (f *fakeRecorder) LoadRun(id string) (evidence.Run, error) {
	for _, r := range f.stored {
		if r.ID == id {
			return r, nil
		}
	}
	return evidence.Run{}, fmt.Errorf("run %s: %w", id, fs.ErrNotExist)
}

func (f *fakeRecorder) ReadLog(id, test string) ([]byte, error) {
	return nil, fmt.Errorf("log: %w", fs.ErrNotExist)
}

type fakeCheckouts struct {
	mu    sync.Mutex
	known map[string]evidence.Checkout
	notes []evidence.Status
}

func (c *fakeCheckouts) Note(_ context.Context, run evidence.Run) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.notes = append(c.notes, run.Status)
}

func (c *fakeCheckouts) Get(id string) (evidence.Checkout, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch, ok := c.known[id]
	return ch, ok
}

func (c *fakeCheckouts) statuses() []evidence.Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]evidence.Status{}, c.notes...)
}
