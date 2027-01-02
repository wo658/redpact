package report

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/evidence"
)

type fakeFiles map[string]string

func (f fakeFiles) ReadFile(path string) ([]byte, error) {
	data, ok := f[path]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return []byte(data), nil
}

func TestSetupStartsAConversation(t *testing.T) {
	agents := &fakeAgents{}
	s := newService(agents, &fakeRecords{})
	s.deps.Files = fakeFiles{"/work/shop-refund/.redpact/settings.json": `{"tests":[{"name":"unit","command":"go test ./..."}]}`}
	rec, err := s.Setup(context.Background(), askCheckoutID, "", " Add a lint test ")
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if rec.Role != evidence.RoleSetup || rec.Message != "Add a lint test" || !agent.ValidSession(rec.Session) {
		t.Fatalf("record = %+v", rec)
	}
	req := agents.reqs[0]
	want := agent.Spec{Role: evidence.RoleSetup, Harness: evidence.HarnessClaude, Worktree: "/work/shop-refund", GitDir: "/work/shop-refund.git", Home: "/Users/me", DataDir: "/Users/me/.redpact", Plugin: "/Users/me/Library/Caches/redpact/plugin/abc", Session: rec.Session}
	if req.Spec != want || req.Checkout != askCheckoutID || req.ReportVersion != 0 {
		t.Fatalf("request = %+v, want spec %+v", req, want)
	}
	for _, fact := range []string{
		"/work/shop-refund", "feat/refund",
		"<settings>", `"command":"go test ./..."`,
		"expected 10, got 9",
		"```redpact-settings\n{\"tests\": {\"unit\": {\"command\": \"go test ./...\"}}}", "Load the redpact skill", "references/setup.md", "redpact setup scan",
	} {
		if !strings.Contains(req.Prompt, fact) {
			t.Errorf("prompt lacks %q:\n%s", fact, req.Prompt)
		}
	}
	if !strings.HasSuffix(req.Prompt, "Add a lint test\n") {
		t.Errorf("prompt does not end with the question:\n%s", req.Prompt)
	}
}

func TestSetupWithoutSettings(t *testing.T) {
	agents := &fakeAgents{}
	s := newService(agents, &fakeRecords{})
	s.deps.Files = fakeFiles{}
	// A worktree without a summary can still be set up.
	if _, err := s.Setup(context.Background(), draftID, "", "Set this up"); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	p := agents.reqs[0].Prompt
	if strings.Contains(p, "<settings>\n") {
		t.Fatalf("prompt unexpectedly included settings:\n%s", p)
	}
	if !strings.HasSuffix(p, "Set this up\n") {
		t.Fatalf("prompt does not end with the question:\n%s", p)
	}
}

func TestSetupFollowsUp(t *testing.T) {
	agents := &fakeAgents{}
	records := &fakeRecords{list: []evidence.AgentRecord{{ID: "20261203-085000-000009", Checkout: askCheckoutID, Role: evidence.RoleSetup, Session: session}}}
	s := newService(agents, records)
	s.deps.Files = fakeFiles{}
	if _, err := s.Setup(context.Background(), askCheckoutID, session, "The check failed"); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	req := agents.reqs[0]
	if req.Spec.Role != evidence.RoleSetup || req.Spec.Session != session || !req.Spec.Resume || req.Prompt != "The check failed" {
		t.Fatalf("request = %+v", req)
	}
}

func TestSetupRefusesAReviewSession(t *testing.T) {
	// A review conversation is not continued as a setup one, nor the other way.
	records := &fakeRecords{list: []evidence.AgentRecord{{ID: "20261203-085000-000009", Checkout: askCheckoutID, Role: evidence.RoleAsk, Session: session, ReportVersion: 2}}}
	s := newService(&fakeAgents{}, records)
	s.deps.Files = fakeFiles{}
	_, err := s.Setup(context.Background(), askCheckoutID, session, "q")
	var refused *Error
	if !errors.As(err, &refused) || refused.Code != Invalid {
		t.Fatalf("Setup error = %v, want %s", err, Invalid)
	}
	records.list[0].Role = evidence.RoleSetup
	_, err = s.Ask(context.Background(), askCheckoutID, session, "q")
	if !errors.As(err, &refused) || refused.Code != Invalid {
		t.Fatalf("Ask error = %v, want %s", err, Invalid)
	}
}

func TestSetupReadsSettingsKeptOutOfGit(t *testing.T) {
	agents := &fakeAgents{}
	s := newService(agents, &fakeRecords{})
	s.deps.Files = fakeFiles{"/work/shop/.redpact/settings.json": `{"tests": {}}`}
	if _, err := s.Setup(context.Background(), askCheckoutID, "", "q"); err != nil {
		t.Fatal(err)
	}
	if p := agents.reqs[0].Prompt; !strings.Contains(p, "<settings>\n"+`{"tests": {}}`) {
		t.Fatalf("prompt:\n%s", p)
	}
}
