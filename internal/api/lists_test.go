package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/setup"
)

// fakeLists remembers what it was asked and answers with its fields.
type fakeLists struct {
	calls []string
	check setup.ProjectCheckResult
	write setup.WriteResult
	scan  setup.ProjectScanResult
	err   error
}

func (f *fakeLists) Scan(_ context.Context, dirs []string) (setup.ProjectScanResult, error) {
	f.calls = append(f.calls, "scan "+strings.Join(dirs, " "))
	return f.scan, f.err
}

func (f *fakeLists) Check(_ context.Context, content []byte) (setup.ProjectCheckResult, error) {
	f.calls = append(f.calls, "check "+string(content))
	return f.check, f.err
}

func (f *fakeLists) Apply(_ context.Context, content []byte, replace bool) (setup.WriteResult, error) {
	call := "apply " + string(content)
	if replace {
		call += " replace"
	}
	f.calls = append(f.calls, call)
	return f.write, f.err
}

func (f *fakeLists) Save(_ context.Context, name, dir string, replace bool) (setup.WriteResult, error) {
	call := "save " + name + " " + dir
	if replace {
		call += " replace"
	}
	f.calls = append(f.calls, call)
	return f.write, f.err
}

func TestProjectListRoutes(t *testing.T) {
	passed := setup.ProjectCheckResult{Name: "community", State: setup.ListPassed,
		Repos:    []setup.CheckedRepo{{Name: "web", Location: "/src/web"}},
		Services: []setup.CheckedService{{Name: "mysql", Kind: config.ServiceKindCompose, Repo: "channel-api", Detail: "channel-api/docker-compose.yml"}},
		Tests:    []setup.CheckedTest{{Repo: "web", Test: "e2e", Services: []string{"mysql named"}}},
	}
	broken := setup.ProjectCheckResult{Name: "community", State: setup.ListBroken,
		Repos: []setup.CheckedRepo{{Name: "web", Location: "/x", Problems: []string{"not a git repository"}}},
	}
	written := setup.WriteResult{Path: "/data/stacks/community.json", Action: setup.ProjectCreated}
	refused := func(code setup.ProjectCode) error { return &setup.ProjectError{Code: code, Err: errors.New("why")} }
	tests := []struct {
		name       string
		path       string
		body       string
		lists      fakeLists
		wantStatus int
		wantCall   string
		want       string
	}{
		{
			name: "a check passes", path: "/api/v1/projectLists:check", body: `{"list":"{\"name\":\"community\"}","file":"list.json"}`,
			lists: fakeLists{check: passed}, wantStatus: 200, wantCall: `check {"name":"community"}`,
			want: `{"ok":true,"project":"community","repos":[{"name":"web","location":"/src/web"}],
				"state":"passed","services":[{"name":"mysql","kind":"compose","repo":"channel-api","detail":"channel-api/docker-compose.yml","problems":[]}],
				"tests":[{"repo":"web","test":"e2e","services":["mysql named"]}],"started":false,
				"next":"Show the user the list and this result, and ask whether to keep it. Only after they agree, run ` + "`redpact project apply list.json`" + `. The check starts nothing; ` + "`redpact test`" + ` starts the services each test uses."}`,
		},
		{
			name: "a check finds problems", path: "/api/v1/projectLists:check", body: `{"list":"{}","file":"list.json"}`,
			lists: fakeLists{check: broken}, wantStatus: 200, wantCall: `check {}`,
			want: `{"ok":true,"project":"community","repos":[{"name":"web","location":"/x","problems":["not a git repository"]}],"state":"broken","started":false,
				"next":"Fix every problem listed under repos, services and tests, then check again. Ask the user when a problem needs something only they can do, such as setting a variable or adding a remote."}`,
		},
		{
			name: "an invalid list", path: "/api/v1/projectLists:check", body: `{"list":"{","file":"list.json"}`,
			lists: fakeLists{err: refused(setup.ListInvalid)}, wantStatus: 400, wantCall: `check {`,
			want: `{"ok":false,"error":{"code":"list_invalid","message":"why"},"next":"Fix the list as error.message says, then check it again."}`,
		},
		{
			name: "apply", path: "/api/v1/projectLists:apply", body: `{"list":"{\"name\": \"community\"}","replace":true}`,
			lists: fakeLists{write: written}, wantStatus: 200, wantCall: `apply {"name": "community"} replace`,
			want: `{"ok":true,"project":"community","path":"/data/stacks/community.json","action":"created",
				"next":"The project is kept on this machine. To share it, ask the user which repository should hold it, then run ` + "`redpact project save community`" + ` inside that repository."}`,
		},
		{
			name: "apply unchecked", path: "/api/v1/projectLists:apply", body: `{"list":"{}"}`,
			lists: fakeLists{err: refused(setup.ProjectNotChecked)}, wantStatus: 409, wantCall: `apply {}`,
			want: `{"ok":false,"error":{"code":"not_checked","message":"why"},"next":"Run ` + "`redpact project check`" + ` on exactly this file first."}`,
		},
		{
			name: "save", path: "/api/v1/projectLists:save", body: `{"name":"community","dir":"/src/web/sub"}`,
			lists: fakeLists{write: setup.WriteResult{Path: "/src/web/.redpact/stack.json", Action: setup.ProjectCreated}}, wantStatus: 200, wantCall: "save community /src/web/sub",
			want: `{"ok":true,"project":"community","path":"/src/web/.redpact/stack.json","action":"created","next":"Tell the user to commit .redpact/stack.json."}`,
		},
		{
			name: "save without a remote", path: "/api/v1/projectLists:save", body: `{"name":"community","dir":"/src/web","replace":true}`,
			lists: fakeLists{err: refused(setup.NoRemote)}, wantStatus: 400, wantCall: "save community /src/web replace",
			want: `{"ok":false,"error":{"code":"no_remote","message":"why"},"next":"Ask the user to add an origin remote to those repositories; a saved list names repositories by remote URL."}`,
		},
		{
			name: "save an unknown project", path: "/api/v1/projectLists:save", body: `{"name":"x","dir":"/src/web"}`,
			lists: fakeLists{err: refused(setup.NoList)}, wantStatus: 404, wantCall: "save x /src/web",
			want: `{"ok":false,"error":{"code":"no_list","message":"why"},"next":"Set the project up first: ` + "`redpact guide setup`" + ` says how."}`,
		},
		{
			name: "anything else", path: "/api/v1/projectLists:apply", body: `{"list":"{}"}`,
			lists: fakeLists{err: errors.New("disk full")}, wantStatus: 500, wantCall: `apply {}`,
			want: `{"ok":false,"error":{"code":"internal","message":"disk full"}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			*s.lists = tt.lists
			resp := s.do(t, http.MethodPost, tt.path, tt.body, nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status %d, want %d: %s", resp.StatusCode, tt.wantStatus, body)
			}
			if want := []string{tt.wantCall}; !reflect.DeepEqual(s.lists.calls, want) {
				t.Fatalf("calls %q, want %q", s.lists.calls, want)
			}
			var got any
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatal(err)
			}
			sameJSON(t, got, tt.want)
		})
	}
}

func TestProjectListSaveNeedsAnAbsoluteFolder(t *testing.T) {
	s := newServer(t, nil)
	resp := s.do(t, http.MethodPost, "/api/v1/projectLists:save", `{"name":"p","dir":"web"}`, nil)
	if body := readBody(t, resp); resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, "invalid_request") {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	if len(s.lists.calls) != 0 {
		t.Fatalf("calls %q", s.lists.calls)
	}
}

func TestProjectOutputFollowsItsSchema(t *testing.T) {
	outputs := map[string]ProjectOutput{}
	_, outputs["check"] = projectCheckAnswer(setup.ProjectCheckResult{Name: "p", State: setup.ListBroken,
		Repos:    []setup.CheckedRepo{{Name: "a", Location: "/a", Problems: []string{"x"}}},
		Services: []setup.CheckedService{{Name: "db", Kind: config.ServiceKindCompose, Repo: "a", Detail: "d", Problems: []string{"x"}}},
		Tests:    []setup.CheckedTest{{Repo: "a", Test: "t", Services: []string{}, Problem: "x"}},
	}, nil, "list.json")
	_, outputs["apply"] = projectApplyAnswer(setup.WriteResult{Path: "/p", Action: setup.ProjectCreated}, nil, []byte(`{"name":"p"}`))
	_, outputs["save"] = projectSaveAnswer(setup.WriteResult{Path: "/p", Action: setup.ProjectReplaced}, nil, "p")
	_, outputs["error"] = projectSaveAnswer(setup.WriteResult{}, &setup.ProjectError{Code: setup.NoList, Err: errors.New("x")}, "p")
	for name, out := range outputs {
		s, got := schemaAndOutput(t, "project-output.schema.json", out)
		props := s["properties"].(map[string]any)
		for key := range got {
			if _, ok := props[key]; !ok {
				t.Errorf("%s: the output has %q, which the schema does not declare", name, key)
			}
		}
		for _, key := range []string{"repos", "services", "tests"} {
			items, _ := got[key].([]any)
			if len(items) == 0 {
				continue
			}
			declared := props[key].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
			for field := range items[0].(map[string]any) {
				if _, ok := declared[field]; !ok {
					t.Errorf("%s: an item of %s has %q, which the schema does not declare", name, key, field)
				}
			}
		}
	}
	s, _ := schemaAndOutput(t, "project-output.schema.json", nil)
	codes := s["properties"].(map[string]any)["error"].(map[string]any)["properties"].(map[string]any)["code"].(map[string]any)["enum"].([]any)
	for _, code := range ProjectCodes {
		if !slices.Contains(codes, any(code)) {
			t.Errorf("error code %q is not in the schema", code)
		}
	}
}

func TestClientProjectLists(t *testing.T) {
	var path string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		body = nil
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"ok":false,"error":{"code":"list_exists","message":"x"},"next":"n"}`))
	}))
	defer srv.Close()
	c := Client{Addr: strings.TrimPrefix(srv.URL, "http://"), Token: token}
	calls := []struct {
		name     string
		call     func() (ProjectOutput, error)
		wantPath string
		wantBody map[string]any
	}{
		{"check", func() (ProjectOutput, error) {
			return c.CheckProjectList(context.Background(), ProjectCheckRequest{List: "{}", File: "l.json"})
		}, "/api/v1/projectLists:check", map[string]any{"list": "{}", "file": "l.json"}},
		{"apply", func() (ProjectOutput, error) {
			return c.ApplyProjectList(context.Background(), ProjectApplyRequest{List: "{}", Replace: true})
		}, "/api/v1/projectLists:apply", map[string]any{"list": "{}", "replace": true}},
		{"save", func() (ProjectOutput, error) {
			return c.SaveProjectList(context.Background(), ProjectSaveRequest{Name: "p", Dir: "/wt"})
		}, "/api/v1/projectLists:save", map[string]any{"name": "p", "dir": "/wt", "replace": false}},
	}
	for _, tt := range calls {
		out, err := tt.call()
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if path != tt.wantPath || !reflect.DeepEqual(body, tt.wantBody) || out.Error == nil || out.Error.Code != "list_exists" {
			t.Fatalf("%s: %s %v, output %+v", tt.name, path, body, out)
		}
	}
}
