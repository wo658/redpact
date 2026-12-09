package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/diagram"
	"github.com/wo658/redpact/internal/evidence"
)

// commandRuntime answers what a command's client calls: it registers /wt
// as checkout abc of repository r1, refuses /tmp as no repository, /nogit
// as a git that cannot run and /broken with a server error, and answers
// every other route with status and body.
type commandRuntime struct {
	status int
	body   string
	paths  []string
	accept string
	// sent is the body of the last request past the checkout; nil when it
	// had none.
	sent map[string]any
}

func (f *commandRuntime) start(t *testing.T) Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.paths = append(f.paths, r.Method+" "+r.URL.Path)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path != "/api/v1/checkouts" {
			f.accept, f.sent = r.Header.Get("Accept"), body
			w.WriteHeader(f.status)
			_, _ = w.Write([]byte(f.body))
			return
		}
		switch body["dir"] {
		case "/wt":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"abc","repoId":"r1","repo":"/repo","path":"/wt"}`))
		case "/nogit":
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":{"code":"git_missing","message":"git cannot run"}}`))
		case "/broken":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":{"code":"internal","message":"disk"}}`))
		default:
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"code":"not_repository","message":"no git repository at /tmp"}}`))
		}
	}))
	t.Cleanup(srv.Close)
	return Client{Addr: strings.TrimPrefix(srv.URL, "http://"), Token: token}
}

// clientCommand is one client method a command prints the answer of.
type clientCommand struct {
	name string
	call func(c Client, dir string) (any, error)
	// path is the route asked after the checkout; sent the body it gets,
	// which never names the folder.
	path string
	sent string
	// worktree says the folder is resolved to its checkout first, and
	// next is the command's next step outside a repository.
	worktree bool
	next     string
}

func clientCommands() []clientCommand {
	ctx := context.Background()
	return []clientCommand{
		{
			name: "status", path: "GET /api/v1/checkouts/abc/status", sent: `null`, worktree: true, next: "Run redpact inside a git worktree.",
			call: func(c Client, dir string) (any, error) { return c.Status(ctx, dir) },
		},
		{
			name: "release", path: "POST /api/v1/checkouts/abc:release", sent: `null`, worktree: true,
			next: "Run redpact release inside the worktree whose volume you want to release.",
			call: func(c Client, dir string) (any, error) { return c.Release(ctx, dir) },
		},
		{
			name: "result", path: "POST /api/v1/agent/checkouts/abc:submitReport", sent: `{"file":"notes.md","submit":true,"summary":"s"}`, worktree: true,
			next: "Run redpact inside a git worktree.",
			call: func(c Client, dir string) (any, error) {
				return c.Result(ctx, ResultRequest{Dir: dir, Summary: "s", File: "notes.md", Submit: true})
			},
		},
		{
			name: "env list", path: "GET /api/v1/repos/r1/localValues", sent: `null`, worktree: true,
			next: "Run redpact env inside the repository the values are for.",
			call: func(c Client, dir string) (any, error) { return c.LocalValueNames(ctx, dir) },
		},
		{
			name: "env unset", path: "DELETE /api/v1/repos/r1/localValues/A", sent: `null`, worktree: true,
			next: "Run redpact env inside the repository the values are for.",
			call: func(c Client, dir string) (any, error) { return c.UnsetLocalValue(ctx, dir, "A") },
		},
		{
			name: "setup check", path: "POST /api/v1/checkouts/abc:checkSettings", sent: `{"file":"p.json","settings":"{}"}`, worktree: true,
			next: "Run redpact inside the git repository you are setting up.",
			call: func(c Client, dir string) (any, error) {
				return c.CheckSetup(ctx, SetupCheckRequest{Dir: dir, Settings: "{}", File: "p.json"}, nil)
			},
		},
		{
			name: "setup apply", path: "POST /api/v1/checkouts/abc:applySettings", sent: `{"acceptFailed":false,"replace":true,"settings":"{}"}`, worktree: true,
			next: "Run redpact inside the git repository you are setting up.",
			call: func(c Client, dir string) (any, error) {
				return c.ApplySetup(ctx, SetupApplyRequest{Dir: dir, Settings: "{}", Replace: true})
			},
		},
		{
			name: "project diagram", path: "POST /api/v1/agent/checkouts/abc:uploadDiagram", sent: `{"file":"arch.html","html":"x"}`, worktree: true,
			next: "Run redpact inside one of the project's repositories.",
			call: func(c Client, dir string) (any, error) {
				return c.Diagram(ctx, DiagramRequest{Dir: dir, HTML: "x", File: "arch.html"})
			},
		},
		{
			name: "explore state", path: "GET /api/v1/agent/checkouts/abc/exploration", sent: `null`, worktree: true,
			call: func(c Client, dir string) (any, error) { return c.ExplorationState(ctx, dir) },
		},
		{
			name: "explore start", path: "POST /api/v1/agent/checkouts/abc/exploration:start", sent: `{"title":"one"}`, worktree: true,
			call: func(c Client, dir string) (any, error) { return c.StartExploration(ctx, dir, "one") },
		},
		{
			name: "explore request", path: "POST /api/v1/agent/checkouts/abc/exploration:addRequest", worktree: true,
			sent: `{"request":{"durationMs":3,"method":"GET","path":"/","request":"","response":"","status":"200"}}`,
			call: func(c Client, dir string) (any, error) {
				return c.AddExploredRequest(ctx, dir, evidence.Exchange{Method: "GET", Path: "/", Status: "200", DurationMS: 3})
			},
		},
		{
			name: "explore finish", path: "POST /api/v1/agent/checkouts/abc/exploration:finish", sent: `{"note":"n","result":"pass"}`, worktree: true,
			call: func(c Client, dir string) (any, error) { return c.FinishExploration(ctx, dir, "pass", "n") },
		},
		{
			name: "project scan", path: "POST /api/v1/projectLists:scan", sent: `{"dirs":["/a","/b"]}`,
			call: func(c Client, _ string) (any, error) {
				return c.ScanProjects(ctx, ProjectScanRequest{Dirs: []string{"/a", "/b"}})
			},
		},
		{
			name: "project check", path: "POST /api/v1/projectLists:check", sent: `{"file":"l.json","list":"{}"}`,
			call: func(c Client, _ string) (any, error) {
				return c.CheckProjectList(ctx, ProjectCheckRequest{List: "{}", File: "l.json"})
			},
		},
		{
			name: "project apply", path: "POST /api/v1/projectLists:apply", sent: `{"list":"{}","replace":true}`,
			call: func(c Client, _ string) (any, error) {
				return c.ApplyProjectList(ctx, ProjectApplyRequest{List: "{}", Replace: true})
			},
		},
		{
			name: "project save", path: "POST /api/v1/projectLists:save", sent: `{"dir":"/wt","name":"p","replace":false}`,
			call: func(c Client, _ string) (any, error) {
				return c.SaveProjectList(ctx, ProjectSaveRequest{Name: "p", Dir: "/wt"})
			},
		},
	}
}

// Every command's client prints what the runtime answered, a refusal
// included, and refuses a folder outside a repository, or a missing git,
// itself with the command's own next step.
func TestClientCommands(t *testing.T) {
	cases := []struct {
		name     string
		dir      string
		status   int
		body     string
		worktree bool
		// wantAsked says the command's route was asked; wantCode is the
		// answer's error code, "" for ok; wantNext is "command" for the
		// command's own next.
		wantAsked bool
		wantCode  string
		wantNext  string
		wantErr   bool
	}{
		{name: "an answer", dir: "/wt", status: 200, body: `{"ok":true}`, wantAsked: true},
		{name: "a refusal is an answer", dir: "/wt", status: 409, body: `{"ok":false,"error":{"code":"busy","message":"x"}}`, wantAsked: true, wantCode: "busy"},
		{name: "so is the router's", dir: "/wt", status: 401, body: `{"error":{"code":"unauthorized","message":"no"}}`, wantAsked: true, wantCode: "unauthorized"},
		{name: "no JSON is an error", dir: "/wt", status: 502, body: `bad gateway`, wantAsked: true, wantErr: true},
		{name: "a folder outside a repository", dir: "/tmp", worktree: true, wantCode: "no_worktree", wantNext: "command"},
		{name: "a git that cannot run", dir: "/nogit", worktree: true, wantCode: "git_missing", wantNext: GitMissingNext},
		{name: "a runtime that cannot register the folder", dir: "/broken", worktree: true, wantErr: true},
	}
	for _, cmd := range clientCommands() {
		for _, tc := range cases {
			if tc.worktree && !cmd.worktree {
				continue
			}
			t.Run(cmd.name+"/"+tc.name, func(t *testing.T) {
				rt := &commandRuntime{status: tc.status, body: tc.body}
				out, err := cmd.call(rt.start(t), tc.dir)
				var wantPaths []string
				if cmd.worktree {
					wantPaths = append(wantPaths, "POST /api/v1/checkouts")
				}
				if tc.wantAsked {
					wantPaths = append(wantPaths, cmd.path)
				}
				if !slices.Equal(rt.paths, wantPaths) {
					t.Fatalf("asked %q, want %q", rt.paths, wantPaths)
				}
				if tc.wantAsked {
					if sent, _ := json.Marshal(rt.sent); string(sent) != cmd.sent {
						t.Errorf("sent %s, want %s", sent, cmd.sent)
					}
				}
				if tc.wantErr {
					if err == nil {
						t.Fatalf("no error: %+v", out)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				var got struct {
					OK    bool     `json:"ok"`
					Error *Problem `json:"error"`
					Next  string   `json:"next"`
				}
				data, _ := json.Marshal(out)
				_ = json.Unmarshal(data, &got)
				wantNext := tc.wantNext
				if wantNext == "command" {
					wantNext = cmd.next
				}
				if _, explore := out.(ExploreOutput); explore {
					// `redpact explore` prints a refusal's message alone.
					wantNext = ""
				}
				switch {
				case tc.wantCode == "" && (!got.OK || got.Error != nil):
					t.Fatalf("answer %s, want ok", data)
				case tc.wantCode != "" && (got.Error == nil || got.Error.Code != tc.wantCode || got.Error.Message == ""):
					t.Fatalf("answer %s, want %s with its message", data, tc.wantCode)
				case got.Next != wantNext:
					t.Fatalf("next %q, want %q", got.Next, wantNext)
				}
			})
		}
	}
}

// A page the runtime would refuse is refused before it is sent, so one
// too large for the request limit still gets the command's answer.
func TestClientDiagramKeepsAPageTooLarge(t *testing.T) {
	rt := &commandRuntime{}
	out, err := rt.start(t).Diagram(context.Background(), DiagramRequest{Dir: "/wt", HTML: strings.Repeat("a", diagram.MaxBytes+1), File: "huge.html"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rt.paths) != 0 || out.Error == nil || out.Error.Code != "too_large" || !strings.Contains(out.Next, "smaller") {
		t.Fatalf("asked %q, answer %+v; want too_large before any request", rt.paths, out)
	}
}
