package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
)

const recordRoot = "/repo"

const settings = `{"tests": {
  "unit": {"mode": "in-process", "dir": "svc", "command": "unit-cmd"},
  "lint": {"mode": "in-process", "command": "lint-cmd"}
}}`

var start = time.Date(2026, 12, 1, 15, 30, 45, 0, time.UTC)

func TestTestRecordsRun(t *testing.T) {
	tests := []struct {
		name        string
		endChanges  string
		wantVerdict evidence.Verdict
	}{
		{
			name:        "source unchanged",
			wantVerdict: evidence.Verdict{State: evidence.StateUnverified, Reasons: []evidence.Reason{evidence.ReasonNotCompared}},
		},
		{
			name:        "source changed during the run",
			endChanges:  "edited",
			wantVerdict: evidence.Verdict{State: evidence.StateUnverified, Reasons: []evidence.Reason{evidence.ReasonSourceChanged, evidence.ReasonNotCompared}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.worktree.states = []sourceState{{commit: "c1"}, {commit: "c1", changes: tt.endChanges}}
			run, err := h.service.Test(context.Background(), RecordRequest{Dir: recordRoot + "/sub", Env: []string{"PATH=/bin"}})
			if err != nil {
				t.Fatalf("Test: %v", err)
			}

			if run.ID != "20261201-153045-0a0b0c" || run.CheckoutID != evidence.CheckoutID(recordRoot) {
				t.Fatalf("ids = %q, %q; want a run id from the clock and random bytes and a checkout id", run.ID, run.CheckoutID)
			}
			if run.Worktree != recordRoot || run.Status != evidence.StatusFinished || run.Result != evidence.ResultFailed {
				t.Fatalf("run = %+v, want a finished, failed run in %s", run.Info, recordRoot)
			}
			if !reflect.DeepEqual(run.Verdict, tt.wantVerdict) {
				t.Fatalf("verdict = %+v, want %+v", run.Verdict, tt.wantVerdict)
			}
			if !run.StartedAt.Equal(start) || !run.FinishedAt.After(run.StartedAt) {
				t.Fatalf("times = %v .. %v, want from %v onwards", run.StartedAt, run.FinishedAt, start)
			}
			wantSource := &evidence.Source{Start: &evidence.SourceState{Commit: "c1"}, End: &evidence.SourceState{Commit: "c1", Changes: tt.endChanges}}
			if !reflect.DeepEqual(run.Source, wantSource) {
				t.Fatalf("source = %+v, want %+v", run.Source, wantSource)
			}

			if len(run.Tests) != 2 {
				t.Fatalf("tests = %+v, want lint and unit", run.Tests)
			}
			unit := run.Tests[1]
			if unit.Name != "unit" || unit.Result != "failed" || *unit.ExitCode != 1 || *unit.DurationMs != 2000 {
				t.Fatalf("unit = %+v, want failed with exit 1 after 2s", unit)
			}
			if lint := run.Tests[0]; lint.Result != "passed" || *lint.ExitCode != 0 {
				t.Fatalf("lint = %+v, want passed with exit 0", lint)
			}
			env := []string{"PATH=/bin", "REDPACT_BASE=", "REDPACT_CHANGED_FILES=/data/runs/" + run.ID + "/changed.txt", "REDPACT_SCOPE=full"}
			if !reflect.DeepEqual(h.executor.envs, [][]string{env, env}) {
				t.Fatalf("executor envs = %v, want the request env", h.executor.envs)
			}

			// The stored record is the returned run, saved as queued and running first.
			if len(h.store.saved) != 3 || h.store.saved[0].Status != evidence.StatusQueued || h.store.saved[1].Status != evidence.StatusRunning {
				t.Fatalf("saved %d records, want queued, running and finished", len(h.store.saved))
			}
			if last := h.store.saved[len(h.store.saved)-1]; !reflect.DeepEqual(last, run) {
				t.Fatalf("last save = %+v, want the returned run", last)
			}
			if got := h.store.logs["unit"].String(); got != "unit output\n" {
				t.Fatalf("unit log = %q", got)
			}

			var types []string
			for _, e := range h.events.list {
				types = append(types, string(e.Type)+" "+e.Test)
				if e.RunID != run.ID || e.CheckoutID != run.CheckoutID || e.At.IsZero() {
					t.Fatalf("event %+v lacks the run, checkout or time", e)
				}
			}
			want := []string{
				"run.queued ", "run.started ",
				"test.started lint", "test.finished lint",
				"test.started unit", "test.log unit", "test.finished unit",
				"run.finished ",
			}
			if !reflect.DeepEqual(types, want) {
				t.Fatalf("events = %q, want %q", types, want)
			}
			log := h.events.list[5]
			if log.Text != "unit output\n" {
				t.Fatalf("log event text = %q", log.Text)
			}
			finished := h.events.list[6]
			if finished.Result != "failed" {
				t.Fatalf("test.finished = %+v, want failed", finished)
			}
			last := h.events.list[7]
			if last.Result != "failed" {
				t.Fatalf("run.finished = %+v, want failed", last)
			}
		})
	}
}

func TestTestRecordsScope(t *testing.T) {
	h := newHarness(t)
	h.files.write(recordRoot+"/"+config.SettingsFile, []byte(`{"tests": {
	  "unit": {"mode": "in-process", "dir": "svc", "command": "unit-cmd", "paths": ["svc/**"]},
	  "lint": {"mode": "in-process", "command": "full-lint", "changeCommand": "lint-cmd"}
	}}`))
	h.service.Runner.Changes = fakeRecordChanges{base: "b4se", files: []string{"README.md"}}
	run, err := h.service.Test(context.Background(), RecordRequest{Dir: recordRoot, Scope: config.ScopeChange, Env: []string{"PATH=/bin"}})
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	// README.md matches no paths, so the change run became full.
	if run.Scope != config.ScopeFull || run.Escalated != config.EscalationUnmatchedChange || run.MergeBase != "b4se" {
		t.Fatalf("run = %+v, want a full run escalated by an unmatched change from b4se", run.Info)
	}

	h = newHarness(t)
	h.service.Runner.Changes = fakeRecordChanges{base: "b4se", files: []string{"docs/a.md"}}
	h.files.write(recordRoot+"/"+config.SettingsFile, []byte(`{"tests": {
	  "unit": {"mode": "in-process", "dir": "svc", "command": "unit-cmd", "paths": ["svc/**"]},
	  "lint": {"mode": "in-process", "command": "full-lint", "changeCommand": "lint-cmd", "paths": ["docs/**"]}
	}}`))
	run, err = h.service.Test(context.Background(), RecordRequest{Dir: recordRoot, Scope: config.ScopeChange, Env: []string{"PATH=/bin"}})
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	if run.Scope != config.ScopeChange || run.Escalated != "" || run.MergeBase != "b4se" {
		t.Fatalf("run = %+v, want a change run from b4se", run.Info)
	}
	if !reflect.DeepEqual(run.Skipped, []config.Skip{{Name: "unit", Reason: config.Unaffected}}) {
		t.Fatalf("skipped = %+v, want unit", run.Skipped)
	}
	if len(run.Tests) != 1 || run.Tests[0].Name != "lint" || run.Tests[0].Command != "lint-cmd" || !run.Tests[0].Narrowed || run.Tests[0].Result != "passed" {
		t.Fatalf("tests = %+v, want lint narrowed to lint-cmd and passed", run.Tests)
	}
	want := evidence.Verdict{State: evidence.StateUnverified, Reasons: []evidence.Reason{evidence.ReasonPartial}}
	if run.Result != evidence.ResultPassed || !reflect.DeepEqual(run.Verdict, want) {
		t.Fatalf("result %q verdict %+v, want passed but %+v", run.Result, run.Verdict, want)
	}
	if !reflect.DeepEqual(h.store.changed[run.ID], []string{"docs/a.md"}) {
		t.Fatalf("changed files = %v, want docs/a.md", h.store.changed[run.ID])
	}
	wantEnv := []string{"PATH=/bin", "REDPACT_BASE=b4se", "REDPACT_CHANGED_FILES=/data/runs/" + run.ID + "/changed.txt", "REDPACT_SCOPE=change"}
	if !reflect.DeepEqual(h.executor.envs, [][]string{wantEnv}) {
		t.Fatalf("envs = %v, want %v", h.executor.envs, wantEnv)
	}
}

func TestExecuteRunsAChangeRunThatSkippedEverything(t *testing.T) {
	h := newHarness(t)
	h.files.write(recordRoot+"/"+config.SettingsFile, []byte(`{"tests": {
	  "unit": {"mode": "in-process", "command": "unit-cmd", "paths": ["svc/**"]}
	}}`))
	h.service.Runner.Changes = fakeRecordChanges{base: "b4se", files: []string{}}
	run, err := h.service.Test(context.Background(), RecordRequest{Dir: recordRoot, Scope: config.ScopeChange})
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	if len(run.Tests) != 0 || len(h.executor.envs) != 0 || run.Result != evidence.ResultPassed || run.Verdict.State != evidence.StateUnverified {
		t.Fatalf("run = %+v tests %+v, want nothing run, passed and unverified", run.Info, run.Tests)
	}
}

type fakeRecordChanges struct {
	base  string
	files []string
}

func (c fakeRecordChanges) Changes(context.Context, string) (string, []string, error) {
	return c.base, c.files, nil
}

func TestTestRejectsBeforeRecording(t *testing.T) {
	h := newHarness(t)
	_, err := h.service.Test(context.Background(), RecordRequest{Dir: recordRoot, Names: []string{"nope"}})
	var rerr *Error
	if !errors.As(err, &rerr) || rerr.Code != NoTestsMatched {
		t.Fatalf("err = %v, want %s", err, NoTestsMatched)
	}
	if len(h.store.saved) != 0 {
		t.Fatalf("saved %d records for a rejected request, want none", len(h.store.saved))
	}
}

func TestLogEventsCarryWholeLines(t *testing.T) {
	pub := &fakePublisher{}
	r := &recorder{events: pub, clock: &fakeClock{now: start}, store: newFakeStore(), durations: map[string]int64{}}
	r.TestStarted("unit", "cmd")
	r.TestOutput("unit", []byte("one\ntw"))
	r.TestOutput("unit", []byte("o\nthree"))
	r.TestFinished(TestRun{Name: "unit"})
	var texts []string
	for _, e := range pub.list {
		if e.Type == evidence.TestLog {
			texts = append(texts, e.Text)
		}
	}
	want := []string{"one\n", "two\n", "three"}
	if !reflect.DeepEqual(texts, want) {
		t.Fatalf("log texts = %q, want %q", texts, want)
	}
}

func TestExecuteFinishesWhenSettingsBrokeAfterQueueing(t *testing.T) {
	h := newHarness(t)
	run, err := h.service.Queue(context.Background(), RecordRequest{Dir: recordRoot})
	if err != nil {
		t.Fatal(err)
	}
	h.files.write(recordRoot+"/"+config.SettingsFile, []byte("{"))
	got, err := h.service.Execute(context.Background(), run, nil)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got.Status != evidence.StatusFinished || got.Result != evidence.ResultFailed || len(got.Warnings) == 0 {
		t.Fatalf("run = %+v, want finished and failed with a warning", got.Info)
	}
	if got.Settings != "" {
		t.Fatalf("settings = %q: a run that never ran covers none", got.Settings)
	}
	if last := h.events.list[len(h.events.list)-1]; last.Type != evidence.RunFinished {
		t.Fatalf("last event = %s, want run.finished", last.Type)
	}
}

// A queued run keeps the tests it picked, so settings edited before it starts
// leave it proving nothing about either version.
func TestExecuteIsUnverifiedWhenTheSettingsChangedInTheQueue(t *testing.T) {
	const before = `{"tests": {"lint": {"mode": "in-process", "command": "lint-cmd"}}}`
	tests := []struct {
		name  string
		after string
		want  evidence.Verdict
	}{
		{name: "the same settings", after: before, want: evidence.Verdict{State: evidence.StateReady, Reasons: []evidence.Reason{}}},
		{name: "another default test", after: `{"tests": {"lint": {"mode": "in-process", "command": "lint-cmd"}, "extra": {"mode": "in-process", "command": "lint-cmd"}}}`,
			want: evidence.Verdict{State: evidence.StateUnverified, Reasons: []evidence.Reason{evidence.ReasonSettingsChanged}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.worktree.states = []sourceState{{commit: "c1", tree: "t1"}, {commit: "c1", tree: "t1"}}
			h.files.write(recordRoot+"/"+config.SettingsFile, []byte(before))
			run, err := h.service.Queue(context.Background(), RecordRequest{Dir: recordRoot})
			if err != nil {
				t.Fatal(err)
			}
			h.files.write(recordRoot+"/"+config.SettingsFile, []byte(tt.after))
			got, err := h.service.Execute(context.Background(), run, []string{})
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if !reflect.DeepEqual(got.Verdict, tt.want) {
				t.Fatalf("verdict = %+v, want %+v", got.Verdict, tt.want)
			}
			// No later run may take it for a full run of these settings.
			if (got.Settings == "") != (tt.want.State != evidence.StateReady) {
				t.Fatalf("settings = %q", got.Settings)
			}
		})
	}
}

func TestTestOfLimitsText(t *testing.T) {
	long := string(bytes.Repeat([]byte("e"), evidence.MaxText+1))
	tests := []struct {
		name string
		text string
		want string
	}{
		{name: "short text is kept", text: "boom", want: "boom"},
		{name: "long text keeps its end", text: long, want: evidence.Clip(long)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := testOf(TestRun{Name: "unit", Status: RunnerFailed, Detail: tt.text}, 1)
			if got.Detail != tt.want {
				t.Fatalf("detail is %d bytes, want %d", len(got.Detail), len(tt.want))
			}
		})
	}
}

type harness struct {
	service  Recorder
	files    *fakeRecordFiles
	events   *fakePublisher
	worktree *fakeRecordWorktree
	executor *fakeRecordExecutor
	store    *fakeStore
}

func newHarness(t *testing.T) *harness {
	files := &fakeRecordFiles{data: map[string][]byte{recordRoot + "/" + config.SettingsFile: []byte(settings)}}
	exec := &fakeRecordExecutor{}
	clock := &fakeClock{now: start}
	exec.clock = clock
	h := &harness{
		files:    files,
		events:   &fakePublisher{},
		worktree: &fakeRecordWorktree{},
		executor: exec,
		store:    newFakeStore(),
	}
	h.service = Recorder{
		Runner: Tester{
			Worktree: h.worktree,
			Files:    files,
			Executor: exec,
		},
		Worktree: h.worktree,
		Store:    h.store,
		Clock:    clock,
		Random:   bytes.NewReader([]byte{0x0a, 0x0b, 0x0c, 0x0d}),
		Events:   h.events,
	}
	return h
}

type sourceState struct{ commit, changes, tree string }

type fakeRecordWorktree struct {
	states []sourceState
}

func (w *fakeRecordWorktree) Repo(context.Context, string) (string, error) { return "/repo", nil }

func (w *fakeRecordWorktree) Root(context.Context, string) (string, error) { return recordRoot, nil }

func (w *fakeRecordWorktree) Source(_ context.Context, dir string) (evidence.SourceState, error) {
	if dir != recordRoot {
		return evidence.SourceState{}, fmt.Errorf("source of %s, want %s", dir, recordRoot)
	}
	if len(w.states) == 0 {
		return evidence.SourceState{}, nil
	}
	s := w.states[0]
	w.states = w.states[1:]
	return evidence.SourceState{Commit: s.commit, Changes: s.changes, Tree: s.tree}, nil
}

type fakeRecordFiles struct {
	mu   sync.Mutex
	data map[string][]byte
}

func (f *fakeRecordFiles) ReadFile(path string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, ok := f.data[path]
	if !ok {
		return nil, fmt.Errorf("open %s: %w", path, fs.ErrNotExist)
	}
	return data, nil
}

func (f *fakeRecordFiles) write(path string, data []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.data[path] = data
}

// fakeRecordExecutor fails unit, passes lint and moves the clock on by a second
// per command.
type fakeRecordExecutor struct {
	clock *fakeClock
	envs  [][]string
	dirs  []string
}

func (e *fakeRecordExecutor) Run(_ context.Context, dir, line string, env []string, out io.Writer) (int, error) {
	e.envs, e.dirs = append(e.envs, env), append(e.dirs, dir)
	e.clock.advance(time.Second)
	switch line {
	case "unit-cmd":
		fmt.Fprintln(out, "unit output")
		e.clock.advance(time.Second)
		return 1, nil
	case "lint-cmd":
		return 0, nil
	}
	return 127, nil
}

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type fakeStore struct {
	mu       sync.Mutex
	failSave error
	saved    []evidence.Run
	logs     map[string]*bytes.Buffer
	changed  map[string][]string
}

func (s *fakeStore) SaveChanged(id string, files []string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.changed == nil {
		s.changed = map[string][]string{}
	}
	s.changed[id] = files
	return "/data/runs/" + id + "/changed.txt", nil
}

func newFakeStore() *fakeStore {
	return &fakeStore{logs: map[string]*bytes.Buffer{}}
}

func (s *fakeStore) SaveRun(run evidence.Run) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failSave != nil {
		return s.failSave
	}
	s.saved = append(s.saved, run)
	return nil
}

func (s *fakeStore) CreateLog(_, test string) (io.WriteCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := &bytes.Buffer{}
	s.logs[test] = b
	return nopCloser{b}, nil
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

type fakePublisher struct {
	mu   sync.Mutex
	list []evidence.Event
}

func (p *fakePublisher) Publish(e evidence.Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.list = append(p.list, e)
}

func TestTestComparesFailuresWithTheBase(t *testing.T) {
	ref := Ref{Repo: "/main", Branch: "main", Commit: "b1b1b1b1b1", Tree: "base-tree"}
	passedBefore := evidence.Run{
		Info:  evidence.Info{Source: &evidence.Source{Start: &evidence.SourceState{Tree: "t1"}, End: &evidence.SourceState{Tree: "t1"}}},
		Tests: []evidence.Test{{Name: "unit", Command: "unit-cmd", Result: "passed"}},
	}
	tests := []struct {
		name        string
		ref         Ref
		tree        string
		endChanges  string
		base        Status
		baseErr     error
		history     []evidence.Run
		wantVerdict evidence.Verdict
		wantState   evidence.TestState
		wantBase    string
		wantRuns    int
		wantCalls   int
		wantWarning string
	}{
		{
			name: "passes on the base: a new failure", ref: ref, tree: "t1", base: Passed,
			wantVerdict: evidence.Verdict{State: evidence.StateBlocked, Reasons: []evidence.Reason{evidence.ReasonNewFailures}},
			wantState:   evidence.TestStateNewFailure, wantBase: "passed", wantRuns: 1, wantCalls: 1,
		},
		{
			name: "both fail without case results", ref: ref, tree: "t1", base: Failed,
			wantVerdict: evidence.Verdict{State: evidence.StateUnverified, Reasons: []evidence.Reason{evidence.ReasonNotCompared}},
			wantState:   evidence.TestStateNotCompared, wantBase: "failed", wantRuns: 1, wantCalls: 1,
		},
		{
			name: "the base run did not finish", ref: ref, tree: "t1", base: RunnerFailed,
			wantVerdict: evidence.Verdict{State: evidence.StateUnverified, Reasons: []evidence.Reason{evidence.ReasonNotCompared}},
			wantState:   evidence.TestStateNotCompared, wantBase: "runner_failed", wantRuns: 1, wantCalls: 1,
		},
		{
			name: "the base worktree cannot be made", ref: ref, tree: "t1", baseErr: errors.New("disk full"),
			wantVerdict: evidence.Verdict{State: evidence.StateUnverified, Reasons: []evidence.Reason{evidence.ReasonNotCompared}},
			wantState:   evidence.TestStateNotCompared, wantRuns: 1, wantCalls: 1,
			wantWarning: "cannot compare failures with main: disk full",
		},
		{
			name: "the worktree holds the base's own code", ref: ref, tree: "base-tree",
			wantVerdict: evidence.Verdict{State: evidence.StateReady, Reasons: []evidence.Reason{}},
			wantState:   evidence.TestStateBrokenOnBase, wantBase: "failed", wantRuns: 1,
			wantWarning: "unit fails on main too (b1b1b1b), so this worktree did not break it.",
		},
		{
			name: "no base branch", tree: "t1",
			wantVerdict: evidence.Verdict{State: evidence.StateUnverified, Reasons: []evidence.Reason{evidence.ReasonNotCompared}},
			wantState:   evidence.TestStateNotCompared, wantRuns: 1,
		},
		{
			name: "passed before on the same code", ref: ref, tree: "t1", base: Passed, history: []evidence.Run{passedBefore},
			wantVerdict: evidence.Verdict{State: evidence.StateUnverified, Reasons: []evidence.Reason{evidence.ReasonFlaky}},
			wantState:   evidence.TestStateFlaky, wantBase: "passed", wantRuns: 2, wantCalls: 1,
			wantWarning: "unit failed, but passed 1 of 2 times on this same code.",
		},
		{
			name: "the code changed under the run", ref: ref, tree: "t1", endChanges: "edited",
			wantVerdict: evidence.Verdict{State: evidence.StateUnverified, Reasons: []evidence.Reason{evidence.ReasonSourceChanged, evidence.ReasonNotCompared}},
			wantState:   evidence.TestStateNotCompared, wantRuns: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			endTree := tt.tree
			if tt.endChanges != "" {
				endTree = "other"
			}
			h.worktree.states = []sourceState{{commit: "c1", tree: tt.tree}, {commit: "c1", changes: tt.endChanges, tree: endTree}}
			base := &fakeBaseline{ref: tt.ref, status: tt.base, err: tt.baseErr}
			h.service.Base = base
			// Earlier runs count only under the conditions this one has.
			for _, before := range tt.history {
				before.Tests[0].Conditions = h.service.Runner.Conditions(context.Background(), recordRoot, config.Def{Name: "unit", Dir: "svc", Command: "unit-cmd"}, false, []string{"PATH=/bin"})
			}
			h.service.Records = fakeRecords(tt.history)
			run, err := h.service.Test(context.Background(), RecordRequest{Dir: recordRoot, Env: []string{"PATH=/bin"}})
			if err != nil {
				t.Fatalf("Test: %v", err)
			}
			if !reflect.DeepEqual(run.Verdict, tt.wantVerdict) {
				t.Fatalf("verdict = %+v, want %+v", run.Verdict, tt.wantVerdict)
			}
			if run.Result != evidence.ResultFailed {
				t.Fatalf("result = %s, want failed: the command still failed here", run.Result)
			}
			if tt.ref.Commit == "" {
				if run.Base != nil {
					t.Fatalf("base = %+v, want none", run.Base)
				}
			} else if run.Base == nil || *run.Base != (evidence.BaseRef{Branch: "main", Commit: "b1b1b1b1b1"}) {
				t.Fatalf("base = %+v, want main at b1b1b1b1b1", run.Base)
			}

			lint, unit := run.Tests[0], run.Tests[1]
			if lint.State != evidence.TestStateHealthy || lint.Runs != 1 || lint.Base != nil {
				t.Fatalf("lint = %+v, want healthy after one run and no base result", lint)
			}
			if unit.State != tt.wantState || unit.Runs != tt.wantRuns {
				t.Fatalf("unit = %+v, want %s after %d runs", unit, tt.wantState, tt.wantRuns)
			}
			switch {
			case tt.wantBase == "" && unit.Base != nil:
				t.Fatalf("unit base = %+v, want none", unit.Base)
			case tt.wantBase != "" && (unit.Base == nil || unit.Base.Result != tt.wantBase):
				t.Fatalf("unit base = %+v, want %s", unit.Base, tt.wantBase)
			}

			if len(base.calls) != tt.wantCalls {
				t.Fatalf("base ran %d times, want %d", len(base.calls), tt.wantCalls)
			}
			if tt.wantCalls == 1 {
				call := base.calls[0]
				if len(call.defs) != 1 || call.defs[0].Name != "unit" || call.defs[0].Dir != "svc" || !reflect.DeepEqual(call.env, []string{"PATH=/bin"}) {
					t.Fatalf("base call = %+v, want only the failed unit test with the request env", call)
				}
			}
			if tt.wantCalls == 1 && tt.baseErr == nil {
				if got := h.store.logs["unit@base"].String(); got != "base output\n" {
					t.Fatalf("base log = %q", got)
				}
				if unit.Base.DurationMs == nil {
					t.Fatal("base duration missing, want the time of the base run")
				}
				var seen []string
				for _, e := range h.events.list {
					if e.Test == "unit@base" {
						seen = append(seen, string(e.Type))
					}
				}
				if want := []string{"test.started", "test.log", "test.finished"}; !reflect.DeepEqual(seen, want) {
					t.Fatalf("base events = %q, want %q", seen, want)
				}
			}

			var warnings []string
			if tt.wantWarning != "" {
				warnings = []string{tt.wantWarning}
			}
			if !reflect.DeepEqual(run.Warnings, warnings) {
				t.Fatalf("warnings = %q, want %q", run.Warnings, warnings)
			}
		})
	}
}

// A narrowed command picks its cases from this branch's changes, so its
// failure is not run on the base branch.
func TestTestLeavesNarrowedFailuresUncompared(t *testing.T) {
	h := newHarness(t)
	h.files.write(recordRoot+"/"+config.SettingsFile, []byte(`{"tests": {
	  "unit": {"mode": "in-process", "command": "full-unit", "changeCommand": "unit-cmd", "paths": ["svc/**"]}
	}}`))
	h.service.Runner.Changes = fakeRecordChanges{base: "b4se", files: []string{"svc/a.go"}}
	h.worktree.states = []sourceState{{commit: "c1", tree: "t1"}, {commit: "c1", tree: "t1"}}
	base := &fakeBaseline{ref: Ref{Repo: "/main", Branch: "main", Commit: "b1", Tree: "bt"}, status: Passed}
	h.service.Base = base
	run, err := h.service.Test(context.Background(), RecordRequest{Dir: recordRoot, Scope: config.ScopeChange})
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	if len(base.calls) != 0 {
		t.Fatalf("base ran %+v, want nothing", base.calls)
	}
	want := evidence.Verdict{State: evidence.StateUnverified, Reasons: []evidence.Reason{evidence.ReasonNotCompared, evidence.ReasonPartial}}
	if unit := run.Tests[0]; !unit.Narrowed || unit.State != evidence.TestStateNotCompared || !reflect.DeepEqual(run.Verdict, want) {
		t.Fatalf("unit = %+v verdict %+v, want narrowed, not compared and %+v", unit, run.Verdict, want)
	}
}

// A command that passes now but failed before on the same code is flaky,
// which warns without changing a ready verdict. A failure under other
// conditions, such as before a missing value was set, is no repeat.
func TestTestMarksAPassAfterAFailureFlaky(t *testing.T) {
	const lint = `{"tests": {"lint": {"mode": "in-process", "command": "lint-cmd"}}}`
	tests := []struct {
		name string
		// settings and locals are what the failed run had.
		settings  string
		locals    map[string]string
		wantFlaky bool
	}{
		{name: "the same conditions", settings: lint, locals: map[string]string{"URL": "right"}, wantFlaky: true},
		{name: "a local value was missing", settings: lint},
		{name: "a local value was wrong", settings: lint, locals: map[string]string{"URL": "wrong"}},
		{name: "another environment", settings: `{"tests": {"lint": {"mode": "in-process", "command": "lint-cmd", "env": {"set": {"MODE": "x"}}}}}`,
			locals: map[string]string{"URL": "right"}},
		{name: "another folder", settings: `{"tests": {"lint": {"mode": "in-process", "command": "lint-cmd", "dir": "web"}}}`,
			locals: map[string]string{"URL": "right"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			tree := sourceState{commit: "c1", tree: "t1"}
			h.worktree.states = []sourceState{tree, tree, tree, tree}
			h.service.Random = bytes.NewReader(bytes.Repeat([]byte{1}, 64))
			locals := &fakeLocals{values: tt.locals}
			h.service.Runner.Locals = locals
			h.files.write(recordRoot+"/"+config.SettingsFile, []byte(tt.settings))
			before, err := h.service.Test(context.Background(), RecordRequest{Dir: recordRoot, Env: []string{}})
			if err != nil {
				t.Fatalf("Test: %v", err)
			}
			before.Tests[0].Result = "failed"
			h.service.Records = fakeRecords{before}

			locals.values = map[string]string{"URL": "right"}
			h.files.write(recordRoot+"/"+config.SettingsFile, []byte(lint))
			run, err := h.service.Test(context.Background(), RecordRequest{Dir: recordRoot, Env: []string{}})
			if err != nil {
				t.Fatalf("Test: %v", err)
			}
			if run.Verdict.State != evidence.StateReady || run.Result != evidence.ResultPassed {
				t.Fatalf("run = %+v, want passed and ready", run.Info)
			}
			state, runs, warnings := evidence.TestStateHealthy, 1, []string(nil)
			if tt.wantFlaky {
				state, runs, warnings = evidence.TestStateFlaky, 2, []string{"lint passed, but failed 1 of 2 times on this same code."}
			}
			if lint := run.Tests[0]; lint.State != state || lint.Runs != runs || lint.Conditions == "" {
				t.Fatalf("lint = %+v, want %s after %d runs, with its conditions", lint, state, runs)
			}
			if !reflect.DeepEqual(run.Warnings, warnings) {
				t.Fatalf("warnings = %q, want %q", run.Warnings, warnings)
			}
		})
	}
}

// Settings kept out of Git change without a changed file, so a change run
// compares them with those of the checkout's last full run.
func TestChangeRunCoversEverythingAfterTheSettingsChanged(t *testing.T) {
	const before = `{"tests": {"lint": {"mode": "in-process", "command": "lint-cmd", "paths": ["docs/**"]}}}`
	const after = `{"tests": {"lint": {"mode": "in-process", "command": "lint-cmd", "paths": ["docs/**"], "timeout": "1m"}}}`
	used, err := config.TestsDigest([]byte(before))
	if err != nil {
		t.Fatal(err)
	}
	run := func(scope config.Scope, status evidence.Status, purpose, settings string) evidence.Run {
		return evidence.Run{Info: evidence.Info{Scope: scope, Status: status, Purpose: purpose, Settings: settings}}
	}
	last := run(config.ScopeFull, evidence.StatusFinished, "", used)
	tests := []struct {
		name     string
		settings string
		records  fakeRecords
		want     config.Escalation
	}{
		{name: "the settings of the last full run", settings: before, records: fakeRecords{last}},
		{name: "changed since", settings: after, records: fakeRecords{last}, want: config.EscalationSettingsChanged},
		{name: "only a full run that ended counts", settings: after, want: config.EscalationSettingsChanged, records: fakeRecords{
			run(config.ScopeChange, evidence.StatusFinished, "", "new"),
			run(config.ScopeFull, evidence.StatusCanceled, "", "new"),
			run(config.ScopeFull, evidence.StatusFinished, evidence.PurposeMerge, "new"),
			run(config.ScopeFull, evidence.StatusFinished, "", ""),
			last,
		}},
		{name: "no full run yet", settings: after},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.files.write(recordRoot+"/"+config.SettingsFile, []byte(tt.settings))
			h.service.Runner.Changes = fakeRecordChanges{base: "b4se", files: []string{"docs/a.md"}}
			h.service.Records = tt.records
			got, err := h.service.Test(context.Background(), RecordRequest{Dir: recordRoot, Scope: config.ScopeChange})
			if err != nil {
				t.Fatalf("Test: %v", err)
			}
			if got.Escalated != tt.want {
				t.Fatalf("escalated = %q, want %q", got.Escalated, tt.want)
			}
			if digest, _ := config.TestsDigest([]byte(tt.settings)); got.Settings == "" || got.Settings != digest {
				t.Fatalf("settings = %q, want %q", got.Settings, digest)
			}
		})
	}
}

type fakeRecords []evidence.Run

func (r fakeRecords) Latest(string, int) []evidence.Run { return r }

type baseCall struct {
	defs []config.Def
	env  []string
}

// fakeBaseline gives every command the same status.
type fakeBaseline struct {
	ref    Ref
	status Status
	err    error
	calls  []baseCall
	// conflicts is what merging into the base would conflict in.
	conflicts   []string
	conflictErr error
	merged      []Ref
	// cases are every command's cases on the base, read when casesRead.
	cases     []evidence.Case
	casesRead bool
	// resultsNote says why the base's results could not be read.
	resultsNote string
}

func (b *fakeBaseline) Ref(context.Context, string) (Ref, error) { return b.ref, nil }

func (b *fakeBaseline) Conflicts(_ context.Context, _ string, ref Ref) ([]string, error) {
	b.merged = append(b.merged, ref)
	return b.conflicts, b.conflictErr
}

func (b *fakeBaseline) Run(_ context.Context, _ Ref, defs []config.Def, _ bool, env []string, obs Observer) ([]TestRun, error) {
	b.calls = append(b.calls, baseCall{defs: defs, env: env})
	if b.err != nil {
		return nil, b.err
	}
	var out []TestRun
	for _, def := range defs {
		run := TestRun{Name: def.Name, Command: def.Command, Status: b.status, Cases: b.cases, CasesRead: b.casesRead, ResultsNote: b.resultsNote}
		if b.status == Failed {
			run.ExitCode = 1
		}
		obs.TestStarted(def.Name, def.Command)
		obs.TestOutput(def.Name, []byte("base output\n"))
		obs.TestFinished(run)
		out = append(out, run)
	}
	return out, nil
}

// Whoever reads the run.finished event must find the run already noted, or
// a checkout would briefly show the verdict of its run before.
func TestFinishedRunIsHandedOverBeforeItsEvent(t *testing.T) {
	h := newHarness(t)
	var eventsSeen []int
	h.service.Finished = func(run evidence.Run) {
		if run.Status != evidence.StatusFinished {
			t.Errorf("handed over a %s run, want finished", run.Status)
		}
		eventsSeen = append(eventsSeen, len(h.events.list))
	}
	run, err := h.service.Test(context.Background(), RecordRequest{Dir: recordRoot})
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	last := h.events.list[len(h.events.list)-1]
	if last.Type != evidence.RunFinished || last.RunID != run.ID {
		t.Fatalf("last event = %+v, want run.finished", last)
	}
	if want := []int{len(h.events.list) - 1}; !reflect.DeepEqual(eventsSeen, want) {
		t.Fatalf("handed over after %v events, want once, before the last of %d", eventsSeen, len(h.events.list))
	}
}

func TestRecorderTellsItsRunID(t *testing.T) {
	rec := &recorder{id: "20261204-abc"}
	for _, obs := range []Observer{rec, baseObserver{rec}} {
		r, ok := obs.(RunIDer)
		if !ok || r.RunID() != "20261204-abc" {
			t.Fatalf("%T does not tell the run's ID; containers of the run could not be told apart by the sweep", obs)
		}
	}
}
