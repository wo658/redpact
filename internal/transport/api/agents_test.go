package api

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/app/ask"
	"github.com/wo658/redpact/internal/domain/agent"
)

// fakeQuestions remembers what it was asked and answers with err.
type fakeQuestions struct {
	calls []string
	err   error
}

func (f *fakeQuestions) Ask(_ context.Context, checkoutID, session, message string) (agent.Record, error) {
	f.calls = append(f.calls, "ask "+checkoutID+" "+session+" "+message)
	if f.err != nil {
		return agent.Record{}, f.err
	}
	return agent.Record{ID: "20261203-090000-000001", Checkout: checkoutID, Role: agent.Ask, State: agent.Running, Session: "s1", Message: message}, nil
}

func (f *fakeQuestions) List(checkoutID string) ([]agent.Record, error) {
	f.calls = append(f.calls, "list "+checkoutID)
	return []agent.Record{{ID: "20261203-090000-000001", Checkout: checkoutID, Role: agent.Ask}}, f.err
}

func (f *fakeQuestions) Get(id string) (agent.Record, error) {
	f.calls = append(f.calls, "get "+id)
	return agent.Record{ID: id, Role: agent.Merge}, f.err
}

func (f *fakeQuestions) Output(id string) ([]agent.Item, error) {
	f.calls = append(f.calls, "output "+id)
	return []agent.Item{{Kind: agent.KindText, Text: "Hi."}}, f.err
}

func (f *fakeQuestions) Stop(id string) error {
	f.calls = append(f.calls, "stop "+id)
	return f.err
}

func TestAgentRoutes(t *testing.T) {
	const id = "aaaaaaaaaaaa"
	const agentID = "20261203-090000-000001"
	refused := func(code ask.Code) error { return &ask.Error{Code: code, Err: errors.New("why")} }
	tests := []struct {
		name     string
		method   string
		path     string
		body     string
		err      error
		want     int
		wantCode string
		wantCall string
		wantBody string
	}{
		{name: "ask", method: "POST", path: "/api/checkouts/" + id + "/questions", body: `{"message": "why?"}`, want: 202, wantCall: "ask " + id + "  why?",
			wantBody: `{"id":"20261203-090000-000001","checkoutId":"aaaaaaaaaaaa","role":"ask","cli":"","signIn":"","state":"running","startedAt":"0001-01-01T00:00:00Z","endedAt":null,"exitCode":null,"session":"s1","message":"why?"}`},
		{name: "follow up", method: "POST", path: "/api/checkouts/" + id + "/questions", body: `{"message": "and?", "session": "s1"}`, want: 202, wantCall: "ask " + id + " s1 and?"},
		{name: "ask without JSON", method: "POST", path: "/api/checkouts/" + id + "/questions", body: `nope`, want: 400, wantCode: "invalid_request"},
		{name: "ask about an unknown checkout", method: "POST", path: "/api/checkouts/" + id + "/questions", body: `{"message": "q"}`, err: refused(ask.NotFound), want: 404, wantCode: "not_found", wantCall: "ask " + id + "  q"},
		{name: "ask without a summary", method: "POST", path: "/api/checkouts/" + id + "/questions", body: `{"message": "q"}`, err: refused(ask.NoReport), want: 409, wantCode: "no_report", wantCall: "ask " + id + "  q"},
		{name: "ask while an agent runs", method: "POST", path: "/api/checkouts/" + id + "/questions", body: `{"message": "q"}`, err: refused("agent_running"), want: 409, wantCode: "agent_running", wantCall: "ask " + id + "  q"},
		{name: "ask on codex", method: "POST", path: "/api/checkouts/" + id + "/questions", body: `{"message": "q"}`, err: refused("not_supported"), want: 501, wantCode: "not_supported", wantCall: "ask " + id + "  q"},
		{name: "ask while stopping", method: "POST", path: "/api/checkouts/" + id + "/questions", body: `{"message": "q"}`, err: refused(ask.Closed), want: 503, wantCode: "shutting_down", wantCall: "ask " + id + "  q"},
		{name: "ask with a broken disk", method: "POST", path: "/api/checkouts/" + id + "/questions", body: `{"message": "q"}`, err: errors.New("disk"), want: 500, wantCode: "internal", wantCall: "ask " + id + "  q"},
		{name: "list", method: "GET", path: "/api/agents?checkout=" + id, want: 200, wantCall: "list " + id,
			wantBody: `[{"id":"20261203-090000-000001","checkoutId":"aaaaaaaaaaaa","role":"ask","cli":"","signIn":"","state":"","startedAt":"0001-01-01T00:00:00Z","endedAt":null,"exitCode":null}]`},
		{name: "list without a checkout", method: "GET", path: "/api/agents", want: 400, wantCode: "invalid_request"},
		{name: "get", method: "GET", path: "/api/agents/" + agentID, want: 200, wantCall: "get " + agentID},
		{name: "get an unknown agent", method: "GET", path: "/api/agents/" + agentID, err: refused(ask.NotFound), want: 404, wantCode: "not_found", wantCall: "get " + agentID},
		{name: "output", method: "GET", path: "/api/agents/" + agentID + "/output", want: 200, wantCall: "output " + agentID, wantBody: `[{"kind":"text","text":"Hi."}]`},
		{name: "stop", method: "POST", path: "/api/agents/" + agentID + "/stop", want: 202, wantCall: "stop " + agentID},
		{name: "stop an ended agent", method: "POST", path: "/api/agents/" + agentID + "/stop", err: refused(ask.NotRunning), want: 409, wantCode: "not_running", wantCall: "stop " + agentID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			s.questions.err = tt.err
			resp := s.do(t, tt.method, tt.path, tt.body, nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.want {
				t.Fatalf("status = %d, want %d: %s", resp.StatusCode, tt.want, body)
			}
			var wantCalls []string
			if tt.wantCall != "" {
				wantCalls = []string{tt.wantCall}
			}
			if !reflect.DeepEqual(s.questions.calls, wantCalls) {
				t.Fatalf("service calls = %q, want %q", s.questions.calls, wantCalls)
			}
			if tt.wantCode != "" {
				var out struct {
					Error struct{ Code, Message string }
				}
				if err := json.Unmarshal([]byte(body), &out); err != nil || out.Error.Code != tt.wantCode || out.Error.Message == "" {
					t.Fatalf("error body = %s, want code %s with a message", body, tt.wantCode)
				}
				return
			}
			if tt.wantBody != "" && body != tt.wantBody+"\n" {
				t.Fatalf("body =\n%s\nwant\n%s", body, tt.wantBody)
			}
		})
	}
}
