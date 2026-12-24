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
	var items []evidence.AgentItem
	for _, e := range events.list {
		types = append(types, e.Type)
		if e.AgentID != first.ID || e.CheckoutID != "c1" {
			t.Fatalf("event %+v names another agent or checkout", e)
		}
		items = append(items, e.Items...)
	}
	wantTypes := []evidence.EventType{evidence.AgentStarted, evidence.AgentOutput, evidence.AgentOutput, evidence.AgentFinished}
	if !slices.Equal(types, wantTypes) {
		t.Fatalf("event types = %v, want %v", types, wantTypes)
	}
	wantItems := []evidence.AgentItem{{Kind: evidence.ItemKindText, Text: "Looking."}, {Kind: evidence.ItemKindTool, Tool: "Read", Text: "a.go"}, {Kind: evidence.ItemKindText, Text: "It expects 10."}}
	if !slices.Equal(items, wantItems) {
		t.Fatalf("items = %+v, want %+v", items, wantItems)
	}
	if a := events.list[0].Agent; a == nil || a.State != evidence.AgentStateRunning {
		t.Fatalf("agent.started carries %+v", a)
	}
	if a := events.list[3].Agent; a == nil || a.State != evidence.AgentStateExited {
		t.Fatalf("agent.finished carries %+v", a)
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
	s := newService(&fakeExec{run: run}, &fakeStore{}, "")
	s.Events = events
	_, done, err := s.Start(context.Background(), Request{Checkout: "c1", Spec: askSpec(), Prompt: "p"})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	<-done
	var items []evidence.AgentItem
	for _, e := range events.list {
		items = append(items, e.Items...)
	}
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

func TestChatIntent(t *testing.T) {
	const request = `{"type":"result","subtype":"success","structured_output":{"reply":"OK","requestChanges":true}}`
	for _, tt := range []struct {
		name, output string
		code         int
		want         bool
	}{
		{"request", request, 0, true},
		{"question", `{"type":"result","subtype":"success","structured_output":{"reply":"OK","requestChanges":false}}`, 0, false},
		{"failed", request, 1, false},
		{"error", `{"type":"result","subtype":"success","is_error":true,"structured_output":{"reply":"OK","requestChanges":true}}`, 0, false},
		{"quoted", `{"type":"assistant","message":{"content":[{"type":"text","text":"requestChanges: true"}]}}`, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			exec := &fakeExec{run: exitWith(tt.code, tt.output)}
			s := newService(exec, &fakeStore{}, "")
			calls := 0
			_, done, err := s.Start(context.Background(), Request{Checkout: "c1", Spec: askSpec(), Prompt: "Review", RequestChanges: func(context.Context) error { calls++; return nil }})
			if err != nil {
				t.Fatal(err)
			}
			rec := <-done
			if !slices.Contains(exec.cmd.Args, "--json-schema") || (calls == 1) != tt.want || calls > 1 {
				t.Fatalf("calls=%d, args=%v", calls, exec.cmd.Args)
			}
			items := Output(rec, []byte(tt.output))
			if tt.want && (len(items) != 2 || items[1].Text != "Change request recorded.") {
				t.Fatalf("items=%v", items)
			}
		})
	}
}
