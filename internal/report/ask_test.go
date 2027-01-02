package report

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/evidence"
)

const (
	askCheckoutID = "aaaaaaaaaaaa"
	otherID       = "bbbbbbbbbbbb"
	draftID       = "cccccccccccc"
	runID         = "20261203-080000-000001"
	session       = "0f8fad5b-d9cb-469f-a165-70867728950e"
)

type fakeAgents struct {
	mu      sync.Mutex
	reqs    []agent.Request
	err     error
	stopped []string
	running map[string]bool
}

func (a *fakeAgents) Start(_ context.Context, req agent.Request) (evidence.AgentRecord, <-chan evidence.AgentRecord, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.err != nil {
		return evidence.AgentRecord{}, nil, a.err
	}
	a.reqs = append(a.reqs, req)
	rec := evidence.AgentRecord{ID: "20261203-090000-00000" + string(rune('0'+len(a.reqs))), Checkout: req.Checkout, Role: req.Spec.Role, State: evidence.AgentStateRunning, Session: req.Spec.Session, Message: req.Message}
	done := make(chan evidence.AgentRecord, 1)
	end := rec
	end.State = evidence.AgentStateExited
	done <- end
	close(done)
	return rec, done, nil
}

func (a *fakeAgents) Stop(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.running[id] {
		return false
	}
	a.stopped = append(a.stopped, id)
	return true
}

type fakeAskCheckouts map[string]evidence.Checkout

func (c fakeAskCheckouts) Get(id string) (evidence.Checkout, bool) {
	ch, ok := c[id]
	return ch, ok
}

type fakeAskGit struct{}

func (fakeAskGit) CommonDir(_ context.Context, dir string) (string, error) {
	return dir + ".git", nil
}

type fakeAskRuns struct {
	runs map[string]evidence.Run
	logs map[string]string
}

func (r fakeAskRuns) LoadRun(id string) (evidence.Run, error) {
	run, ok := r.runs[id]
	if !ok {
		return evidence.Run{}, fs.ErrNotExist
	}
	return run, nil
}

func (r fakeAskRuns) ReadLog(id, test string) ([]byte, error) {
	log, ok := r.logs[id+"/"+test]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return []byte(log), nil
}

type fakeReports map[string]Report

func (r fakeReports) Saved(id string) (Report, error) { return r[id], nil }

type fakeRecords struct {
	mu    sync.Mutex
	list  []evidence.AgentRecord
	logs  map[string]string
	saved []evidence.AgentRecord
}

func (r *fakeRecords) ListAgents() ([]evidence.AgentRecord, error) { return r.list, nil }

func (r *fakeRecords) LoadAgent(id string) (evidence.AgentRecord, error) {
	for _, rec := range r.list {
		if rec.ID == id {
			return rec, nil
		}
	}
	return evidence.AgentRecord{}, fs.ErrNotExist
}

func (r *fakeRecords) ReadAgentLog(id string) ([]byte, error) {
	log, ok := r.logs[id]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return []byte(log), nil
}

func (r *fakeRecords) SaveAgent(rec evidence.AgentRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.saved = append(r.saved, rec)
	return nil
}

type fakeAskClock struct{}

func (fakeAskClock) Now() time.Time { return time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC) }

func TestAskCodexAndAntigravity(t *testing.T) {
	for _, h := range []evidence.Harness{evidence.HarnessCodex, evidence.HarnessAntigravity} {
		t.Run(string(h), func(t *testing.T) {
			agents := &fakeAgents{}
			records := &fakeRecords{list: []evidence.AgentRecord{
				{ID: "20261203-090000-000001", Checkout: askCheckoutID, Role: evidence.RoleAsk, Harness: h, Session: session, ReportVersion: 2},
			}}
			svc := NewAsker(context.Background(), AskDeps{
				Agents: agents,
				Checkouts: fakeAskCheckouts{
					askCheckoutID: {ID: askCheckoutID, Path: "/work/shop-refund", Branch: "feat/refund"},
				},
				Git:     fakeAskGit{},
				Runs:    fakeAskRuns{},
				Reports: fakeReports{askCheckoutID: {Version: 2, Summary: &Summary{Text: "ok"}}},
				Records: records,
				Clock:   fakeAskClock{},
				Random:  bytes.NewReader(bytes.Repeat([]byte{0x11}, 32)),
				Harness: h,
				Home:    "/Users/me",
				DataDir: "/Users/me/.redpact",
			})
			defer svc.Close()

			if _, err := svc.Ask(context.Background(), askCheckoutID, "", "first?"); err != nil {
				t.Fatalf("first Ask: %v", err)
			}
			if got := agents.reqs[0].Spec; got.Harness != h || got.Session != "" || got.Resume {
				t.Fatalf("first spec = %+v", got)
			}

			if _, err := svc.Ask(context.Background(), askCheckoutID, session, "more?"); err != nil {
				t.Fatalf("follow-up Ask: %v", err)
			}
			if got := agents.reqs[1].Spec; got.Harness != h || got.Session != session || !got.Resume {
				t.Fatalf("follow-up spec = %+v", got)
			}
		})
	}
}

func ptr[T any](v T) *T { return &v }

func newService(agents *fakeAgents, records *fakeRecords) *Asker {
	exit1 := 1
	long := strings.Repeat("noise\n", 100) + "expected 10, got 9\n"
	return NewAsker(context.Background(), AskDeps{
		Agents: agents,
		Checkouts: fakeAskCheckouts{
			askCheckoutID: {ID: askCheckoutID, Repo: "/work/shop", Path: "/work/shop-refund", Branch: "feat/refund", Base: ptr("main"), LastFullRunID: ptr(runID),
				Verdict: &evidence.Verdict{State: evidence.StateBlocked, Reasons: []evidence.Reason{"new_failure"}}},
			otherID: {ID: otherID, Path: "/work/shop-other", Branch: "feat/other"},
			draftID: {ID: draftID, Path: "/work/shop-draft", Branch: "feat/draft"},
		},
		Git: fakeAskGit{},
		Runs: fakeAskRuns{
			runs: map[string]evidence.Run{runID: {Tests: []evidence.Test{
				{Name: "lint", Command: "make lint", Result: "passed"},
				{Name: "unit", Command: "go test ./...", Result: "failed", ExitCode: &exit1, State: "new_failure"},
			}}},
			logs: map[string]string{runID + "/unit": long},
		},
		Reports: fakeReports{
			askCheckoutID: {Version: 2, Summary: &Summary{Text: "Adds refunds."}},
			otherID:       {Version: 1, Summary: &Summary{Text: "Other work."}},
			draftID:       {},
		},
		Records: records,
		Clock:   fakeAskClock{},
		Random:  bytes.NewReader(bytes.Repeat([]byte{0x11}, 64)),
		Home:    "/Users/me",
		DataDir: "/Users/me/.redpact",
		Plugin:  "/Users/me/Library/Caches/redpact/plugin/abc",
	})
}

func TestAskStartsAConversation(t *testing.T) {
	agents := &fakeAgents{}
	s := newService(agents, &fakeRecords{})
	rec, err := s.Ask(context.Background(), askCheckoutID, "", "  Why does unit fail?  ")
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if rec.Role != evidence.RoleAsk || rec.Message != "Why does unit fail?" || !agent.ValidSession(rec.Session) {
		t.Fatalf("record = %+v", rec)
	}
	req := agents.reqs[0]
	want := agent.Spec{Role: evidence.RoleAsk, Harness: evidence.HarnessClaude, Worktree: "/work/shop-refund", GitDir: "/work/shop-refund.git", Home: "/Users/me", DataDir: "/Users/me/.redpact", Session: rec.Session}
	if req.Spec != want || req.Checkout != askCheckoutID || req.Message != "Why does unit fail?" || req.ReportVersion != 2 {
		t.Fatalf("request = %+v, want spec %+v", req, want)
	}
	for _, fact := range []string{
		"feat/refund", "main", "blocked (new_failure)",
		"unit", "go test ./...", "expected 10, got 9",
		"Adds refunds.", "version 2", "review",
	} {
		if !strings.Contains(req.Prompt, fact) {
			t.Errorf("prompt lacks %q:\n%s", fact, req.Prompt)
		}
	}
	if strings.Contains(req.Prompt, "requestChanges") {
		t.Errorf("prompt asks for a decision:\n%s", req.Prompt)
	}
	if strings.Contains(req.Prompt, "make lint") {
		t.Errorf("prompt names a test that passed:\n%s", req.Prompt)
	}
	// Only the end of a long log goes in.
	if strings.Count(req.Prompt, "noise") > logLines {
		t.Errorf("prompt carries the whole log")
	}
	if !strings.HasSuffix(req.Prompt, "Why does unit fail?\n") {
		t.Errorf("prompt does not end with the question:\n%s", req.Prompt)
	}
}

func TestAskWithoutFacts(t *testing.T) {
	agents := &fakeAgents{}
	s := newService(agents, &fakeRecords{})
	if _, err := s.Ask(context.Background(), otherID, "", "What does this branch do?"); err != nil {
		t.Fatalf("Ask: %v", err)
	}
	p := agents.reqs[0].Prompt
	if !strings.Contains(p, "feat/other") || !strings.Contains(p, "not tested yet") {
		t.Fatalf("prompt:\n%s", p)
	}
}

func TestAskFollowsUp(t *testing.T) {
	agents := &fakeAgents{}
	records := &fakeRecords{list: []evidence.AgentRecord{{ID: "20261203-085000-000009", Checkout: askCheckoutID, Role: evidence.RoleAsk, Session: session, ReportVersion: 1}}}
	s := newService(agents, records)
	if _, err := s.Ask(context.Background(), askCheckoutID, session, "And the fix?"); err != nil {
		t.Fatalf("Ask: %v", err)
	}
	req := agents.reqs[0]
	// The conversation stays on the version it started on.
	if req.Spec.Session != session || !req.Spec.Resume || req.Prompt != "And the fix?" || req.ReportVersion != 1 {
		t.Fatalf("request = %+v", req)
	}
}

func TestAskRefuses(t *testing.T) {
	records := &fakeRecords{list: []evidence.AgentRecord{
		{ID: "20261203-085000-000009", Checkout: otherID, Role: evidence.RoleAsk, Session: session},
		{ID: "20261203-085000-000008", Checkout: askCheckoutID, Role: evidence.RoleMerge, Session: "11111111-1111-4111-8111-111111111111"},
	}}
	tests := []struct {
		name     string
		checkout string
		session  string
		message  string
		startErr error
		want     Code
	}{
		{name: "unknown checkout", checkout: "dddddddddddd", message: "q", want: NotFound},
		{name: "empty message", checkout: askCheckoutID, message: " \n", want: Invalid},
		{name: "no summary to review", checkout: draftID, message: "q", want: NoReport},
		{name: "message too long", checkout: askCheckoutID, message: strings.Repeat("x", maxMessage+1), want: Invalid},
		{name: "another checkout's session", checkout: askCheckoutID, session: session, message: "q", want: Invalid},
		{name: "a merge agent's session", checkout: askCheckoutID, session: "11111111-1111-4111-8111-111111111111", message: "q", want: Invalid},
		{name: "agent running", checkout: askCheckoutID, message: "q", startErr: &agent.Error{Code: agent.Busy, Err: errors.New("busy")}, want: Code(agent.Busy)},
		{name: "not supported", checkout: askCheckoutID, message: "q", startErr: &agent.Error{Code: agent.NotSupported, Err: errors.New("no")}, want: Code(agent.NotSupported)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newService(&fakeAgents{err: tt.startErr}, records)
			_, err := s.Ask(context.Background(), tt.checkout, tt.session, tt.message)
			var e *Error
			if !errors.As(err, &e) || e.Code != tt.want {
				t.Fatalf("Ask error = %v, want %s", err, tt.want)
			}
		})
	}
	t.Run("after close", func(t *testing.T) {
		s := newService(&fakeAgents{}, records)
		s.Close()
		_, err := s.Ask(context.Background(), askCheckoutID, "", "q")
		var e *Error
		if !errors.As(err, &e) || e.Code != Closed {
			t.Fatalf("Ask error = %v, want %s", err, Closed)
		}
	})
}

func TestReads(t *testing.T) {
	records := &fakeRecords{
		list: []evidence.AgentRecord{
			{ID: "20261203-091000-000003", Checkout: askCheckoutID, Role: evidence.RoleAsk},
			{ID: "20261203-090500-000002", Checkout: otherID, Role: evidence.RoleAsk},
			{ID: "20261203-090000-000001", Checkout: askCheckoutID, Role: evidence.RoleMerge},
		},
		logs: map[string]string{"20261203-091000-000003": `{"type":"assistant","message":{"content":[{"type":"text","text":"Hi."}]}}` + "\nnot json\n"},
	}
	s := newService(&fakeAgents{running: map[string]bool{"20261203-091000-000003": true}}, records)
	list, err := s.List(askCheckoutID)
	if err != nil || len(list) != 2 || list[0].ID != "20261203-091000-000003" || list[1].ID != "20261203-090000-000001" {
		t.Fatalf("List = %+v, %v", list, err)
	}
	items, err := s.Output("20261203-091000-000003")
	want := []evidence.AgentItem{{Kind: evidence.ItemKindText, Text: "Hi."}, {Kind: evidence.ItemKindNote, Text: "not json"}}
	if err != nil || len(items) != 2 || items[0] != want[0] || items[1] != want[1] {
		t.Fatalf("Output = %+v, %v", items, err)
	}
	var e *Error
	if _, err := s.Output("20261203-091000-000099"); !errors.As(err, &e) || e.Code != NotFound {
		t.Fatalf("Output of an unknown agent = %v", err)
	}
	if _, err := s.Get("../x"); !errors.As(err, &e) || e.Code != NotFound {
		t.Fatalf("Get of a bad id = %v", err)
	}
	if err := s.Stop("20261203-091000-000003"); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if err := s.Stop("20261203-090000-000001"); !errors.As(err, &e) || e.Code != NotRunning {
		t.Fatalf("Stop of an ended agent = %v", err)
	}
}

func TestRecover(t *testing.T) {
	records := &fakeRecords{list: []evidence.AgentRecord{
		{ID: "20261203-091000-000003", Checkout: askCheckoutID, Role: evidence.RoleAsk, State: evidence.AgentStateRunning},
		{ID: "20261203-090000-000001", Checkout: askCheckoutID, Role: evidence.RoleAsk, State: evidence.AgentStateExited},
	}}
	s := newService(&fakeAgents{}, records)
	s.Recover()
	if len(records.saved) != 1 || records.saved[0].State != evidence.AgentStateFailed || records.saved[0].EndedAt == nil {
		t.Fatalf("saved = %+v", records.saved)
	}
}
