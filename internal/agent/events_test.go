package agent

import (
	"context"
	"io"
	"slices"
	"sync"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

type fakeEvents struct {
	mu   sync.Mutex
	list []evidence.Event
}

func (e *fakeEvents) Publish(ev evidence.Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.list = append(e.list, ev)
}

func askSpec() Spec {
	return Spec{Role: evidence.RoleAsk, Harness: evidence.HarnessClaude, Worktree: "/work/repo", GitDir: "/work/repo.git", Home: "/Users/me", Session: "0f8fad5b-d9cb-469f-a165-70867728950e"}
}

func TestStartPublishes(t *testing.T) {
	// The CLI writes a line in two pieces, a line that gives no item and a
	// last line without a newline.
	run := func(_ context.Context, out io.Writer) (int, bool, error) {
		_, _ = io.WriteString(out, `{"type":"system","subtype":"init"}`+"\n"+`{"type":"assistant","message":{"content":[{"type":"text",`)
		_, _ = io.WriteString(out, `"text":"Looking."},{"type":"tool_use","name":"Read","input":{"file_path":"a.go"}}]}}`+"\n")
		_, _ = io.WriteString(out, `{"type":"assistant","message":{"content":[{"type":"text","text":"It expects 10."}]}}`)
		return 0, true, nil
	}
	events := &fakeEvents{}
	store := &fakeStore{}
	s := newService(&fakeExec{run: run}, store, "")
	s.Events = events
	first, done, err := s.Start(context.Background(), Request{Checkout: "c1", Spec: askSpec(), Prompt: "facts\n\nWhy?", Message: "Why?", ReportVersion: 2})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if first.Role != evidence.RoleAsk || first.Message != "Why?" || first.ReportVersion != 2 || first.Session != askSpec().Session {
		t.Fatalf("first record = %+v", first)
	}
	last := <-done
	if last.Message != "Why?" || last.Session != askSpec().Session {
		t.Fatalf("last record = %+v", last)
	}

	var types []evidence.EventType
	for _, e := range events.list {
		types = append(types, e.Type)
		if e.AgentID != first.ID || e.CheckoutID != "c1" {
			t.Fatalf("event %+v names another agent or checkout", e)
		}
	}
	wantTypes := []evidence.EventType{evidence.AgentStarted, evidence.AgentOutput, evidence.AgentOutput, evidence.AgentFinished}
	if !slices.Equal(types, wantTypes) {
		t.Fatalf("event types = %v, want %v", types, wantTypes)
	}
	wantItems := []evidence.AgentItem{{Kind: evidence.ItemKindText, Text: "Looking."}, {Kind: evidence.ItemKindTool, Tool: "Read", Text: "a.go"}, {Kind: evidence.ItemKindText, Text: "It expects 10."}}
	if items := Output(store.logs[first.ID].Bytes()); !slices.Equal(items, wantItems) {
		t.Fatalf("items = %+v, want %+v", items, wantItems)
	}
	if len(store.saved) != 2 || store.saved[0].State != evidence.AgentStateRunning || store.saved[1].State != evidence.AgentStateExited {
		t.Fatalf("saved %+v, want the agent running, then exited", store.saved)
	}
}

// The CLI reports thinking many times a second; one event says it.
func TestStartPublishesThinkingOnce(t *testing.T) {
	const thinking = `{"type":"system","subtype":"thinking_tokens","estimated_tokens":4}` + "\n"
	run := func(_ context.Context, out io.Writer) (int, bool, error) {
		_, _ = io.WriteString(out, thinking+thinking+thinking)
		return 0, true, nil
	}
	events := &fakeEvents{}
	store := &fakeStore{}
	s := newService(&fakeExec{run: run}, store, "")
	s.Events = events
	_, done, err := s.Start(context.Background(), Request{Checkout: "c1", Spec: askSpec(), Prompt: "p"})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	last := <-done
	var types []evidence.EventType
	for _, e := range events.list {
		types = append(types, e.Type)
	}
	if want := []evidence.EventType{evidence.AgentStarted, evidence.AgentOutput, evidence.AgentFinished}; !slices.Equal(types, want) {
		t.Fatalf("event types = %v, want %v", types, want)
	}
	items := Output(store.logs[last.ID].Bytes())
	if want := []evidence.AgentItem{{Kind: evidence.ItemKindThinking}}; !slices.Equal(items, want) {
		t.Fatalf("items = %+v, want %+v", items, want)
	}
}

func TestStop(t *testing.T) {
	block := func(ctx context.Context, _ io.Writer) (int, bool, error) {
		<-ctx.Done()
		return -1, true, ctx.Err()
	}
	s := newService(&fakeExec{run: block}, &fakeStore{}, "")
	first, done, err := s.Start(context.Background(), Request{Checkout: "c1", Spec: askSpec(), Prompt: "p"})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if s.Stop("20261203-090000-000000") {
		t.Fatal("Stop found an agent that never ran")
	}
	if !s.Stop(first.ID) {
		t.Fatal("Stop found no agent")
	}
	if last := <-done; last.State != evidence.AgentStateFailed {
		t.Fatalf("state = %s, want failed", last.State)
	}
	if s.Stop(first.ID) {
		t.Fatal("Stop found the agent after it ended")
	}
}
