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
			{Scope: setup.ScopeUser, Path: "/home/me/.claude/skills/redpact/SKILL.md", State: setup.ConnectorStateInstalled, Install: "npx skills add wo658/redpact --skill redpact -a claude-code -g"},
			{Scope: setup.ScopeRepo, RepoID: "r1", RepoName: "shop", Path: "/src/shop/.claude/skills/redpact/SKILL.md", State: setup.ConnectorStateNotInstalled, Install: "npx skills add wo658/redpact --skill redpact -a claude-code"},
		}},
		{Target: setup.TargetCodex, Places: []setup.Place{{Scope: setup.ScopeUser, Path: "/home/me/.agents/skills/redpact/SKILL.md", State: setup.ConnectorStateNotInstalled, Install: "npx skills add wo658/redpact --skill redpact -a codex -g"}}},
	}, nil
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
			wantBody: `{"agents":[{"target":"claude","places":[{"scope":"user","path":"/home/me/.claude/skills/redpact/SKILL.md","state":"installed","install":"npx skills add wo658/redpact --skill redpact -a claude-code -g"},{"scope":"repo","repoId":"r1","repoName":"shop","path":"/src/shop/.claude/skills/redpact/SKILL.md","state":"not_installed","install":"npx skills add wo658/redpact --skill redpact -a claude-code"}]},{"target":"codex","places":[{"scope":"user","path":"/home/me/.agents/skills/redpact/SKILL.md","state":"not_installed","install":"npx skills add wo658/redpact --skill redpact -a codex -g"}]}]}`},
		{name: "list without a project", method: "GET", path: "/api/v1/skills", want: 200, wantCall: "list "},
		{name: "list an unknown project", method: "GET", path: "/api/v1/skills?project=nope", err: refused(setup.NotFound), want: 404, wantCode: "not_found", wantCall: "list nope"},
		{name: "list with a broken disk", method: "GET", path: "/api/v1/skills", err: errors.New("disk"), want: 500, wantCode: "internal", wantCall: "list "},
		// Redpact no longer writes the skill; the person installs it.
		{name: "no install route", method: "POST", path: "/api/v1/skills:install", body: `{"target":"claude","scope":"user"}`, want: 404, wantCode: "not_found"},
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
