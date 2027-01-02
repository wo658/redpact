package report

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/runner"
)

const (
	repo     = "/repo"
	feature  = "/wt/feature"
	second   = "/wt/second"
	stateDir = "/home/state/merge"
)

var (
	mergeID  = evidence.CheckoutID(feature)
	secondID = evidence.CheckoutID(second)
	// mergePath is the repository's merge worktree.
	mergePath = stateDir + "/" + evidence.RepoID(repo)

	mergeT0 = time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)

	mergeCodeA = evidence.SourceState{Commit: "h1", Tree: "tree-h1"}
	mergeCodeB = evidence.SourceState{Commit: "h2", Tree: "tree-h2"}
)

type mergeHarness struct {
	*Merger
	git       *fakeMergeGit
	github    *fakeGitHub
	reports   *fakeMergeReports
	agents    *fakeMergeAgents
	recorder  *fakeRecorder
	events    *fakeMergeEvents
	checkouts fakeMergeCheckouts
	cancel    context.CancelFunc
}

// newMergeHarness knows the checkout "feature" of /repo, in review at version 1
// on codeA, which its last run tested with unit passing. main is at "m0",
// which the branch heads already hold, and checked out nowhere.
func newMergeHarness(t *testing.T) *mergeHarness {
	t.Helper()
	base := "main"
	ready := evidence.Verdict{State: evidence.StateReady, Reasons: []evidence.Reason{}}
	h := &mergeHarness{
		git: &fakeMergeGit{
			source:     map[string]evidence.SourceState{feature: mergeCodeA, second: mergeCodeB},
			branches:   map[string]string{"main": "m0", "feature": "h1", "second": "h2"},
			merged:     map[string]bool{},
			held:       map[string]bool{"m0": true},
			checkedOut: map[string]string{},
			dirty:      map[string]bool{},
			origin:     "git@github.com:acme/shop.git",
			remote:     map[string]string{"main": "om"},
		},
		github:   &fakeGitHub{open: map[string]string{}, status: map[string]PRStatus{}},
		agents:   &fakeMergeAgents{state: evidence.AgentStateExited},
		recorder: &fakeRecorder{},
		events:   &fakeMergeEvents{},
		checkouts: fakeMergeCheckouts{
			{ID: mergeID, Repo: repo, RepoID: evidence.RepoID(repo), Path: feature, Branch: "feature", Base: &base, Verdict: &ready},
			{ID: secondID, Repo: repo, RepoID: evidence.RepoID(repo), Path: second, Branch: "second", Base: &base, Verdict: &ready},
		},
	}
	h.reports = &fakeMergeReports{git: h.git, paths: map[string]string{mergeID: feature, secondID: second}, reports: map[string]Report{
		mergeID:  mergeReviewed(mergeCodeA),
		secondID: mergeReviewed(mergeCodeB),
	}}
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	t.Cleanup(cancel)
	h.Merger = NewMerger(ctx, MergeDeps{
		Git: h.git, GitHub: h.github, Reports: h.reports, Checkouts: h.checkouts,
		DeliveryHow: func(context.Context, string) string { return "pr" },
		Plugin:      "/cache/plugin/merge",
		Agents:      h.agents, Recorder: h.recorder, Env: []string{"PATH=/bin"}, Events: h.events, Clock: fakeMergeClock{},
		Dir: stateDir, Harness: evidence.HarnessClaude, Home: "/Users/me", DataDir: "/Users/me/.redpact",
	})
	return h
}

func mergeReviewed(code evidence.SourceState) Report {
	return Report{Version: 1, Summary: &Summary{Text: "done", At: mergeT0, Source: code}}
}

// deliver asks for a merge into main and waits until the queue is empty.
func (h *mergeHarness) deliver(t *testing.T, autoResolve bool) evidence.Delivery {
	t.Helper()
	if _, err := h.Request(context.Background(), mergeID, Ask{Version: 1, How: "merge", Into: "main", AutoResolve: autoResolve}); err != nil {
		t.Fatalf("Request: %v", err)
	}
	h.Close()
	return h.delivery(mergeID)
}

// wait blocks until the accepted deliveries are done, leaving the manager
// open for more.
func (h *mergeHarness) wait() { h.wg.Wait() }

// delivery is the stored delivery of a checkout.
func (h *mergeHarness) delivery(checkout string) evidence.Delivery {
	h.reports.mu.Lock()
	defer h.reports.mu.Unlock()
	if d := h.reports.reports[checkout].Delivery; d != nil {
		return *d
	}
	return evidence.NoDelivery()
}

// state is the checkout's report state as of its worktree now.
func (h *mergeHarness) state(checkout string) evidence.ReportState {
	r, now, _ := h.reports.Stored(context.Background(), checkout)
	return StateOf(r, now)
}

type fakeMergeClock struct{}

func (fakeMergeClock) Now() time.Time { return mergeT0 }

type fakeMergeCheckouts []evidence.Checkout

func (f fakeMergeCheckouts) List() []evidence.Checkout { return f }

func (f fakeMergeCheckouts) Known() []evidence.Checkout { return f }

func (f fakeMergeCheckouts) Get(id string) (evidence.Checkout, bool) {
	for _, c := range f {
		if c.ID == id {
			return c, true
		}
	}
	return evidence.Checkout{}, false
}

type fakeMergeEvents struct {
	mu   sync.Mutex
	list []evidence.Event
}

func (e *fakeMergeEvents) Publish(ev evidence.Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.list = append(e.list, ev)
}

// states lists "<delivery state>/<report state>" of a checkout's stored
// transitions, in order. Each must have been announced by one merge.state
// event.
func (h *mergeHarness) states(t *testing.T, checkout string) []string {
	t.Helper()
	h.reports.mu.Lock()
	out := slices.Clone(h.reports.states[checkout])
	h.reports.mu.Unlock()
	h.events.mu.Lock()
	defer h.events.mu.Unlock()
	announced := 0
	for _, ev := range h.events.list {
		if ev.Type == evidence.MergeState && ev.CheckoutID == checkout {
			announced++
		}
	}
	if announced != len(out) {
		t.Fatalf("%d merge.state events for the transitions %v, want one each", announced, out)
	}
	return out
}

// fakeMergeReports keeps reports in memory and moves them with the report's own
// rules; a report's code is what the fake Git says the worktree holds.
type fakeMergeReports struct {
	mu      sync.Mutex
	git     *fakeMergeGit
	paths   map[string]string
	reports map[string]Report
	// onStored runs before the nth read (from 1), outside the lock.
	onStored func(n int)
	stored   int
	// states are the "<delivery state>/<report state>" each change left.
	states map[string][]string
	// sources counts how often each checkout's code was read.
	sources map[string]int
}

func (f *fakeMergeReports) Change(_ context.Context, id string, apply func(Report, evidence.SourceState, time.Time) (Report, error)) (Report, error) {
	return f.move(id, true, apply)
}

func (f *fakeMergeReports) Record(id string, apply func(Report, time.Time) (Report, error)) (Report, error) {
	return f.move(id, false, func(r Report, _ evidence.SourceState, at time.Time) (Report, error) { return apply(r, at) })
}

// move stores one transition. read says whether the caller had the
// worktree's code read for it.
func (f *fakeMergeReports) move(id string, read bool, apply func(Report, evidence.SourceState, time.Time) (Report, error)) (Report, error) {
	now := f.git.sourceOf(f.paths[id])
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.reports[id]
	if !ok {
		return Report{}, errors.New("unknown checkout")
	}
	given := evidence.SourceState{}
	if read {
		f.read(id)
		given = now
	}
	next, err := apply(r, given, mergeT0)
	if err != nil {
		return Report{}, err
	}
	f.reports[id] = next
	// The delivery as stored, also when it no longer stands for the code.
	var delivery evidence.DeliveryState
	if next.Delivery != nil {
		delivery = next.Delivery.State
	}
	if f.states == nil {
		f.states = map[string][]string{}
	}
	f.states[id] = append(f.states[id], string(delivery)+"/"+string(StateOf(next, now)))
	return next, nil
}

// read counts one read of a worktree's code. f.mu must be held.
func (f *fakeMergeReports) read(id string) {
	if f.sources == nil {
		f.sources = map[string]int{}
	}
	f.sources[id]++
}

func (f *fakeMergeReports) Stored(_ context.Context, id string) (Report, evidence.SourceState, error) {
	f.mu.Lock()
	f.stored++
	n, hook := f.stored, f.onStored
	f.mu.Unlock()
	if hook != nil {
		hook(n)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.read(id)
	return f.reports[id], f.git.sourceOf(f.paths[id]), nil
}

func (f *fakeMergeReports) Saved(id string) (Report, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reports[id], nil
}

func (f *fakeMergeReports) Delivering() ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var ids []string
	for id, r := range f.reports {
		if r.Delivery != nil && r.Delivery.InProgress() {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

// requests returns the open change requests of a checkout.
func (f *fakeMergeReports) requests(id string) []ChangeRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reports[id].ChangeRequests
}

// fakeMergeGit is a repository as the merge manager sees it.
type fakeMergeGit struct {
	mu sync.Mutex
	// source is the code each worktree holds.
	source map[string]evidence.SourceState
	// branches are the local branches and their commits.
	branches map[string]string
	// merged marks branch heads the target already holds, and held the
	// target tips the branch heads already hold.
	merged, held map[string]bool
	// conflicts is what a merge conflicts in; mergeErr another refusal.
	conflicts []string
	mergeErr  error
	// markers, touched and unmerged are what the merge worktree shows after
	// an agent worked in it.
	markers, touched, unmerged []string
	verifyErr                  error
	// checkedOut maps a branch to the worktree that has it checked out.
	checkedOut map[string]string
	dirty      map[string]bool
	commits    int
	// beforeLand runs when the merge is committed, with the attempt number.
	beforeLand func(n int)
	commitErr  error
	ffErr      error
	// origin is the origin remote's URL; remote the branches it has.
	origin  string
	remote  map[string]string
	pushErr error
	// calls lists what was done, for the order and the arguments.
	calls []string
}

func (g *fakeMergeGit) note(format string, args ...any) {
	g.calls = append(g.calls, fmt.Sprintf(format, args...))
}

// did returns the calls that start with prefix.
func (g *fakeMergeGit) did(prefix string) []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []string
	for _, c := range g.calls {
		if strings.HasPrefix(c, prefix) {
			out = append(out, c)
		}
	}
	return out
}

func (g *fakeMergeGit) branch(name string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.branches[name]
}

func (g *fakeMergeGit) set(change func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	change()
}

func (g *fakeMergeGit) sourceOf(path string) evidence.SourceState {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.source[path]
}

func (g *fakeMergeGit) LocalBranch(ctx context.Context, _, name string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.branches[name], ctx.Err()
}

func (g *fakeMergeGit) Resolve(_ context.Context, _, rev string) (string, error) {
	return "tree-of-" + strings.TrimSuffix(rev, "^{tree}"), nil
}

func (g *fakeMergeGit) IsAncestor(_ context.Context, _, commit, of string) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.merged[commit] || g.held[commit], nil
}

func (g *fakeMergeGit) MergeWorktree(ctx context.Context, repo, path, commit string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.note("worktree %s %s at %s", repo, path, commit)
	return ctx.Err()
}

func (g *fakeMergeGit) CleanMerge(_ context.Context, repo, path string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.note("clean %s %s", repo, path)
	return nil
}

func (g *fakeMergeGit) Merge(_ context.Context, _, path, head string) ([]string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.note("merge %s in %s", head, path)
	return g.conflicts, g.mergeErr
}

func (g *fakeMergeGit) Markers(_ context.Context, _, _ string, paths []string) ([]string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.note("markers %s", strings.Join(paths, ","))
	return g.markers, g.verifyErr
}

func (g *fakeMergeGit) Touched(context.Context, string, string) ([]string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.touched, nil
}

func (g *fakeMergeGit) Stage(_ context.Context, _, _ string, paths []string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.note("stage %s", strings.Join(paths, ","))
	return nil
}

func (g *fakeMergeGit) Unmerged(context.Context, string, string) ([]string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.unmerged, nil
}

func (g *fakeMergeGit) CommitMerge(_ context.Context, _, _, message string) (string, error) {
	g.mu.Lock()
	g.commits++
	n, hook, err := g.commits, g.beforeLand, g.commitErr
	g.note("commit %s", message)
	g.mu.Unlock()
	if hook != nil {
		hook(n)
	}
	return fmt.Sprintf("m%d", n), err
}

func (g *fakeMergeGit) CommitOnto(_ context.Context, _, _, first, second, message string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.note("onto %s with %s: %s", first, second, message)
	return "b1", g.commitErr
}

func (g *fakeMergeGit) UpdateRef(_ context.Context, _, branch, commit, old string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.note("update-ref %s %s from %s", branch, commit, old)
	if g.branches[branch] != old {
		return errors.New("the reference moved")
	}
	g.branches[branch] = commit
	return nil
}

func (g *fakeMergeGit) BranchWorktree(_ context.Context, _, branch string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.checkedOut[branch], nil
}

func (g *fakeMergeGit) Dirty(_ context.Context, dir string) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.dirty[dir], nil
}

func (g *fakeMergeGit) FastForward(_ context.Context, dir, commit string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.note("ff %s to %s", dir, commit)
	if g.ffErr != nil {
		return g.ffErr
	}
	for branch, path := range g.checkedOut {
		if path == dir {
			g.branches[branch] = commit
		}
	}
	// A checkout's worktree now holds the commit, clean.
	if _, ok := g.source[dir]; ok {
		g.source[dir] = evidence.SourceState{Commit: commit, Tree: "tree-" + commit}
	}
	return nil
}

func (g *fakeMergeGit) Remote(context.Context, string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.origin, nil
}

func (g *fakeMergeGit) Fetch(_ context.Context, _, branch string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.note("fetch %s", branch)
	return g.remote[branch], nil
}

func (g *fakeMergeGit) Push(_ context.Context, _, commit, branch string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.note("push %s to %s", commit, branch)
	if g.pushErr != nil {
		return g.pushErr
	}
	g.remote[branch] = commit
	return nil
}

func (g *fakeMergeGit) FirstSubject(_ context.Context, _, base, head string) (string, error) {
	return "Make checkout survive a slow gateway", nil
}

// fakeGitHub is the gh CLI: open maps a branch to its open pull request,
// status a pull request to how it stands.
type fakeGitHub struct {
	mu       sync.Mutex
	readyErr error
	ghErr    error
	open     map[string]string
	status   map[string]PRStatus
	created  []string
	comments []string
}

func (f *fakeGitHub) Ready(context.Context) error { return f.readyErr }

func (f *fakeGitHub) FindPR(_ context.Context, _, branch string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.open[branch], f.ghErr
}

func (f *fakeGitHub) CreatePR(_ context.Context, _, base, head, title, body string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ghErr != nil {
		return "", f.ghErr
	}
	f.created = append(f.created, fmt.Sprintf("%s<-%s %q\n%s", base, head, title, body))
	url := fmt.Sprintf("https://github.com/acme/shop/pull/%d", len(f.created))
	f.open[head] = url
	return url, nil
}

func (f *fakeGitHub) Comment(_ context.Context, _, url, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.comments = append(f.comments, url+" "+body)
	return f.ghErr
}

func (f *fakeGitHub) View(_ context.Context, _, url string) (PRStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status[url], f.ghErr
}

func (g *fakeMergeGit) CommonDir(context.Context, string) (string, error) { return repo + "/.git", nil }

// fakeRecorder records the runs on merged code. results are the tests of
// each run in turn; past them, every run passes unit.
type fakeRecorder struct {
	mu       sync.Mutex
	results  [][]evidence.Test
	queueErr error
	queued   []runner.RecordRequest
	bases    []runner.Ref
}

func (f *fakeRecorder) Queue(_ context.Context, req runner.RecordRequest) (evidence.Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.queueErr != nil {
		return evidence.Run{}, f.queueErr
	}
	f.queued = append(f.queued, req)
	return evidence.Run{Info: evidence.Info{ID: fmt.Sprintf("run-%d", len(f.queued)), CheckoutID: req.Checkout, Worktree: req.Dir, Purpose: req.Purpose, Status: evidence.StatusQueued}}, nil
}

func (f *fakeRecorder) ExecuteOn(_ context.Context, run evidence.Run, env []string, base *runner.Ref) (evidence.Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.bases = append(f.bases, *base)
	n := len(f.bases)
	run.Status = evidence.StatusFinished
	run.Tests = []evidence.Test{{Name: "unit", Command: "go test ./...", Result: "passed", State: evidence.TestStateHealthy}}
	if n <= len(f.results) {
		run.Tests = f.results[n-1]
	}
	if len(env) == 0 {
		run.Warnings = []string{"no environment"}
	}
	return run, nil
}

func (f *fakeRecorder) runs() []runner.RecordRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.queued
}

// broke is a run's tests where the merge broke unit.
var broke = []evidence.Test{{Name: "unit", Command: "go test ./...", Result: "failed", State: evidence.TestStateNewFailure, Cases: []evidence.Case{{Name: "TestSubmit", Message: "not enough arguments in call to Submit"}}}}

// fakeMergeAgents stands in for the launcher: no agent CLI is ever started. work
// plays the agent, changing what the fake Git reports of the merge
// worktree.
type fakeMergeAgents struct {
	mu       sync.Mutex
	checkErr error
	startErr error
	state    evidence.AgentState
	work     func()
	checked  []agent.Request
	started  []agent.Request
}

func (f *fakeMergeAgents) Check(req agent.Request) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checked = append(f.checked, req)
	return f.checkErr
}

func (f *fakeMergeAgents) Start(_ context.Context, req agent.Request) (evidence.AgentRecord, <-chan evidence.AgentRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return evidence.AgentRecord{}, nil, f.startErr
	}
	f.started = append(f.started, req)
	rec := evidence.AgentRecord{ID: fmt.Sprintf("agent-%d", len(f.started)), Checkout: req.Checkout, Role: req.Spec.Role, Harness: req.Spec.Harness, State: evidence.AgentStateRunning}
	done := make(chan evidence.AgentRecord, 1)
	if f.work != nil {
		f.work()
	}
	rec.State = f.state
	done <- rec
	close(done)
	rec.State = evidence.AgentStateRunning
	return rec, done, nil
}

func (f *fakeMergeAgents) starts() []agent.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.started
}
