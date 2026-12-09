package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/setup"
)

const scanNext = "These are guesses from the build files. Check them against the project's README, scripts and CI, add what they miss (integration tests, linters, builds), write the proposal to a file outside .redpact/ and run `redpact setup check <file>`."

func TestSetupScanRoute(t *testing.T) {
	const settings = "/repo/.redpact/settings.json"
	tests := []struct {
		name       string
		body       string
		fake       fakeSetup
		wantStatus int
		wantCall   string
		want       string
	}{
		{
			name: "guesses", body: `{"dir":"/repo/sub"}`,
			fake: fakeSetup{scanned: setup.ScanResult{Root: "/repo", SettingsPath: settings, Candidates: []setup.Test{
				{Name: "go", Command: "go test ./..."}, {Name: "web", Dir: "web", Command: "npm test"},
			}}},
			wantStatus: 200, wantCall: "scan /repo/sub",
			want: `{"ok":true,"repo":"/repo","settings":{"path":"` + settings + `","found":false},
				"candidates":[{"name":"go","command":"go test ./..."},{"name":"web","dir":"web","command":"npm test"}],
				"next":"New settings run in a container by default. Set workspace.image to choose the image or workspace to null to run on the host. ` + scanNext + `"}`,
		},
		{
			name: "finds nothing in a repository with settings", body: `{"dir":"/repo"}`,
			fake:       fakeSetup{scanned: setup.ScanResult{Root: "/repo", SettingsPath: settings, SettingsFound: true}},
			wantStatus: 200, wantCall: "scan /repo",
			want: `{"ok":true,"repo":"/repo","settings":{"path":"` + settings + `","found":true},"candidates":[],"next":"` + scanNext + `"}`,
		},
		{
			name: "outside a worktree", body: `{"dir":"/tmp"}`,
			fake:       fakeSetup{err: &setup.Error{Code: setup.NoWorktree, Err: errors.New("not a git repository")}},
			wantStatus: 404, wantCall: "scan /tmp",
			want: `{"ok":false,"error":{"code":"no_worktree","message":"not a git repository"},"next":"Run redpact inside the git repository you are setting up."}`,
		},
		{
			name: "a broken disk", body: `{"dir":"/repo"}`,
			fake:       fakeSetup{err: errors.New("disk")},
			wantStatus: 500, wantCall: "scan /repo",
			want: `{"ok":false,"error":{"code":"internal","message":"disk"}}`,
		},
		{name: "a relative dir", body: `{"dir":"repo"}`, wantStatus: 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			*s.setup = tt.fake
			resp := s.do(t, http.MethodPost, "/api/setup/scan", tt.body, nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status %d, want %d: %s", resp.StatusCode, tt.wantStatus, body)
			}
			var wantCalls []string
			if tt.wantCall != "" {
				wantCalls = []string{tt.wantCall}
			}
			if !reflect.DeepEqual(s.setup.calls, wantCalls) {
				t.Fatalf("calls %q, want %q", s.setup.calls, wantCalls)
			}
			if tt.want == "" {
				return
			}
			var got any
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatal(err)
			}
			sameJSON(t, got, tt.want)
		})
	}
}

func TestProjectScanRoute(t *testing.T) {
	scanned := setup.ProjectScanResult{
		Repos:      []setup.ScannedRepo{{Name: "channel-api", Root: "/src/channel-api", Compose: []string{"docker-compose.yml"}}},
		Candidates: []setup.Candidate{{Name: "mysql", From: "channel-api/docker-compose.yml", Image: "mysql:8.4"}},
		Draft:      []byte(`{"name":"channel-api"}`),
		Warnings:   []string{"w"},
	}
	tests := []struct {
		name       string
		body       string
		lists      fakeLists
		wantStatus int
		wantCall   string
		want       string
	}{
		{
			name: "a draft", body: `{"dirs":["/src/channel-api","/src/web"]}`, lists: fakeLists{scan: scanned},
			wantStatus: 200, wantCall: "scan /src/channel-api /src/web",
			want: `{"ok":true,"repos":[{"name":"channel-api","root":"/src/channel-api","compose":["docker-compose.yml"]}],
				"candidates":[{"name":"mysql","from":"channel-api/docker-compose.yml","image":"mysql:8.4"}],"draft":{"name":"channel-api"},"warnings":["w"],
				"next":"The draft lists the Compose services found. Add the repositories' apps and the services no Compose file defines, drop what the tests do not need, write it to a file outside .redpact/ and run ` + "`redpact project check <file>`" + `."}`,
		},
		{
			name: "outside a worktree", body: `{"dirs":["/tmp"]}`,
			lists:      fakeLists{err: &setup.ProjectError{Code: setup.ProjectNoWorktree, Err: errors.New("x")}},
			wantStatus: 400, wantCall: "scan /tmp",
			want: `{"ok":false,"error":{"code":"no_worktree","message":"x"},"next":"Pass folders inside the git repositories of the project, or run redpact inside one."}`,
		},
		{
			name: "a broken disk", body: `{"dirs":["/src/web"]}`, lists: fakeLists{err: errors.New("disk")},
			wantStatus: 500, wantCall: "scan /src/web",
			want: `{"ok":false,"error":{"code":"internal","message":"disk"}}`,
		},
		{name: "a relative dir", body: `{"dirs":["/src/web","web"]}`, wantStatus: 400},
		{name: "no dirs", body: `{"dirs":[]}`, wantStatus: 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			*s.lists = tt.lists
			resp := s.do(t, http.MethodPost, "/api/project-lists/scan", tt.body, nil)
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
			if tt.want == "" {
				return
			}
			var got any
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatal(err)
			}
			sameJSON(t, got, tt.want)
		})
	}
}

func TestScanOutputsFollowTheirSchemas(t *testing.T) {
	_, setupOut := setupScanAnswer(setup.ScanResult{Root: "/r", SettingsPath: "/p", Candidates: []setup.Test{{Name: "n", Dir: "d", Command: "c"}}}, nil)
	s, got := schemaAndOutput(t, "setup-output.schema.json", setupOut)
	declared(t, "setup scan", s, got)
	_, projectOut := projectScanAnswer(setup.ProjectScanResult{Repos: []setup.ScannedRepo{{Name: "a", Root: "/a", Compose: []string{"compose.yml"}}},
		Candidates: []setup.Candidate{{Name: "db", From: "a/compose.yml", Image: "x", Problem: "p"}}, Draft: []byte(`{}`), Warnings: []string{"w"}}, nil)
	s, got = schemaAndOutput(t, "project-output.schema.json", projectOut)
	declared(t, "project scan", s, got)
	if !strings.Contains(s["description"].(string), "scan") {
		t.Errorf("the schema's description does not name `redpact project scan`")
	}
}

func TestClientScans(t *testing.T) {
	var path string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		body = nil
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"ok":false,"error":{"code":"no_worktree","message":"x"},"next":"n"}`))
	}))
	defer srv.Close()
	c := Client{Addr: strings.TrimPrefix(srv.URL, "http://"), Token: token}
	ctx := context.Background()

	setupOut, err := c.ScanSetup(ctx, "/wt/a")
	if err != nil || path != "/api/setup/scan" || !reflect.DeepEqual(body, map[string]any{"dir": "/wt/a"}) || setupOut.Error == nil || setupOut.Error.Code != "no_worktree" {
		t.Fatalf("setup scan: %s %v, answer %+v, error %v", path, body, setupOut, err)
	}
	projectOut, err := c.ScanProjects(ctx, ProjectScanRequest{Dirs: []string{"/a", "/b"}})
	if err != nil || path != "/api/project-lists/scan" || !reflect.DeepEqual(body, map[string]any{"dirs": []any{"/a", "/b"}}) || projectOut.Error == nil || projectOut.Next != "n" {
		t.Fatalf("project scan: %s %v, answer %+v, error %v", path, body, projectOut, err)
	}
}

// Passed tells the CLI's exit code: 0 for an answer with nothing failing.
func TestOutputsPassed(t *testing.T) {
	tests := []struct {
		name string
		got  bool
		want bool
	}{
		{"a setup scan", SetupOutput{OK: true}.Passed(), true},
		{"a passing setup check", SetupOutput{OK: true, State: "passed"}.Passed(), true},
		{"a failing setup check", SetupOutput{OK: true, State: "failing"}.Passed(), false},
		{"a setup refusal", SetupOutput{Error: &Problem{Code: "no_worktree"}}.Passed(), false},
		{"a project scan", ProjectOutput{OK: true}.Passed(), true},
		{"a passing list check", ProjectOutput{OK: true, State: "passed"}.Passed(), true},
		{"a broken list check", ProjectOutput{OK: true, State: "broken"}.Passed(), false},
		{"a project refusal", ProjectOutput{Error: &Problem{Code: "internal"}}.Passed(), false},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s: Passed = %v, want %v", tt.name, tt.got, tt.want)
		}
	}
}
