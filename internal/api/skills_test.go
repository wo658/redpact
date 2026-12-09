package api

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/setup"
)

// fakeSkills remembers what it was asked and answers with err.
type fakeSkills struct {
	calls []string
	err   error
}

func (f *fakeSkills) List(_ context.Context, projectID string) ([]setup.Group, error) {
	f.calls = append(f.calls, "list "+projectID)
	if f.err != nil {
		return nil, f.err
	}
	return []setup.Group{
		{Target: setup.TargetClaude, Places: []setup.Place{
			{Scope: setup.ScopeUser, Path: "/home/me/.claude/skills/redpact/SKILL.md", State: setup.ConnectorStateInstalled},
			{Scope: setup.ScopeRepo, RepoID: "r1", RepoName: "shop", Path: "/src/shop/.claude/skills/redpact/SKILL.md", State: setup.ConnectorStateConflict},
		}},
		{Target: setup.TargetCodex, Places: []setup.Place{{Scope: setup.ScopeUser, Path: "/home/me/.agents/skills/redpact/SKILL.md", State: setup.ConnectorStateNotInstalled}}},
	}, nil
}

func (f *fakeSkills) Install(_ context.Context, req setup.InstallRequest) (setup.ConnectorResult, error) {
	f.calls = append(f.calls, "install "+string(req.Target)+" "+string(req.Scope)+" "+req.Repo)
	if f.err != nil {
		return setup.ConnectorResult{}, f.err
	}
	return setup.ConnectorResult{Path: "/src/shop/.claude/skills/redpact/SKILL.md", Action: setup.ConnectorActionUpdated}, nil
}

func TestSkillRoutes(t *testing.T) {
	refused := func(code setup.ConnectorCode) error { return &setup.ConnectorError{Code: code, Err: errors.New("why")} }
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
		{name: "list", method: "GET", path: "/api/v1/skills?project=commerce", want: 200, wantCall: "list commerce",
			wantBody: `{"agents":[{"target":"claude","places":[{"scope":"user","path":"/home/me/.claude/skills/redpact/SKILL.md","state":"installed"},{"scope":"repo","repoId":"r1","repoName":"shop","path":"/src/shop/.claude/skills/redpact/SKILL.md","state":"conflict"}]},{"target":"codex","places":[{"scope":"user","path":"/home/me/.agents/skills/redpact/SKILL.md","state":"not_installed"}]}]}`},
		{name: "list without a project", method: "GET", path: "/api/v1/skills", want: 200, wantCall: "list "},
		{name: "list an unknown project", method: "GET", path: "/api/v1/skills?project=nope", err: refused(setup.NotFound), want: 404, wantCode: "not_found", wantCall: "list nope"},
		{name: "list with a broken disk", method: "GET", path: "/api/v1/skills", err: errors.New("disk"), want: 500, wantCode: "internal", wantCall: "list "},
		{name: "install", method: "POST", path: "/api/v1/skills:install", body: `{"target":"claude","scope":"repo","repo":"r1"}`, want: 200, wantCall: "install claude repo r1",
			wantBody: `{"target":"claude","scope":"repo","repo":"r1","path":"/src/shop/.claude/skills/redpact/SKILL.md","action":"updated"}`},
		{name: "install for the user", method: "POST", path: "/api/v1/skills:install", body: `{"target":"claude","scope":"user"}`, want: 200, wantCall: "install claude user ",
			wantBody: `{"target":"claude","scope":"user","path":"/src/shop/.claude/skills/redpact/SKILL.md","action":"updated"}`},
		{name: "install without JSON", method: "POST", path: "/api/v1/skills:install", body: `nope`, want: 400, wantCode: "invalid_request"},
		{name: "install over someone else's file", method: "POST", path: "/api/v1/skills:install", body: `{"target":"claude","scope":"repo","repo":"r1"}`, err: refused(setup.Conflict), want: 409, wantCode: "skill_conflict", wantCall: "install claude repo r1"},
		{name: "install for codex", method: "POST", path: "/api/v1/skills:install", body: `{"target":"codex","scope":"user"}`, want: 200, wantCall: "install codex user "},
		{name: "install into a missing folder", method: "POST", path: "/api/v1/skills:install", body: `{"target":"claude","scope":"repo","repo":"r1"}`, err: refused(setup.ConnectorNoWorktree), want: 422, wantCode: "no_worktree", wantCall: "install claude repo r1"},
		{name: "install into an unknown repository", method: "POST", path: "/api/v1/skills:install", body: `{"target":"claude","scope":"repo","repo":"r9"}`, err: refused(setup.NotFound), want: 404, wantCode: "not_found", wantCall: "install claude repo r9"},
		{name: "install without a repository", method: "POST", path: "/api/v1/skills:install", body: `{"target":"claude","scope":"repo"}`, err: refused(setup.Invalid), want: 400, wantCode: "invalid_request", wantCall: "install claude repo "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			s.skills.err = tt.err
			resp := s.do(t, tt.method, tt.path, tt.body, nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.want {
				t.Fatalf("status = %d, want %d: %s", resp.StatusCode, tt.want, body)
			}
			var wantCalls []string
			if tt.wantCall != "" {
				wantCalls = []string{tt.wantCall}
			}
			if !reflect.DeepEqual(s.skills.calls, wantCalls) {
				t.Fatalf("service calls = %q, want %q", s.skills.calls, wantCalls)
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
