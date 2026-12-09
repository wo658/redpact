package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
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
			name: "save needs an absolute folder", path: "/api/v1/projectLists:save", body: `{"name":"p","dir":"web"}`, wantStatus: 400,
			want: `{"error":{"code":"invalid_request","message":"dir must be an absolute path"}}`,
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
			var wantCalls []string
			if tt.wantCall != "" {
				wantCalls = []string{tt.wantCall}
			}
			if !reflect.DeepEqual(s.lists.calls, wantCalls) {
				t.Fatalf("calls %q, want %q", s.lists.calls, wantCalls)
			}
			var got any
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatal(err)
			}
			sameJSON(t, got, tt.want)
		})
	}
}
