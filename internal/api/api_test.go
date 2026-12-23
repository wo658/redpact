package api

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/checkout"
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/runner"
)

const token = "secret-token"

type server struct {
	*httptest.Server
	runs       *fakeRuns
	reports    *fakeReports
	diagrams   *fakeDiagrams
	deliveries *fakeDeliveries
	questions  *fakeQuestions
	skills     *fakeSkills
	setup      *fakeSetup
	environ    *fakeEnvironment
	secrets    *memSecrets
	// signIns is the sign-in service; a test sets its Terminal.
	signIns   *agent.SignInService
	docker    fakeDocker
	bus       *checkout.Bus
	shutdowns int
	done      chan struct{}
	now       time.Time
	// revealed is the last folder shown; revealErr makes showing fail.
	revealed  string
	revealErr error
	adder     *fakeAdder
	// machine is config.json; machineErr makes reading it fail.
	machine      config.Local
	machineErr   error
	updates      *fakeUpdates
	releaser     *fakeReleaser
	lists        *fakeLists
	vault        *fakeVault
	explorer     *fakeExplorer
	services     *fakeSessionServices
	worktrees    *fakeWorktrees
	baseApps     *fakeBaseApps
	worktreeApps *fakeWorktreeApps
}

// fakeSettings reads the server's machine settings.
type fakeSettings struct{ s *server }

func (f fakeSettings) Local() (config.Local, error) { return f.s.machine, f.s.machineErr }

func newServer(t *testing.T, web fstest.MapFS) *server {
	t.Helper()
	s := &server{runs: &fakeRuns{}, reports: &fakeReports{}, diagrams: &fakeDiagrams{}, deliveries: &fakeDeliveries{}, questions: &fakeQuestions{}, skills: &fakeSkills{}, setup: &fakeSetup{}, environ: &fakeEnvironment{}, secrets: &memSecrets{values: map[string]string{}}, adder: &fakeAdder{}, updates: &fakeUpdates{}, releaser: &fakeReleaser{}, lists: &fakeLists{}, vault: &fakeVault{values: map[string]string{}}, explorer: &fakeExplorer{}, services: &fakeSessionServices{}, worktrees: &fakeWorktrees{}, baseApps: &fakeBaseApps{}, worktreeApps: &fakeWorktreeApps{}, bus: checkout.NewBus(100), done: make(chan struct{}), now: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)}
	s.signIns = &agent.SignInService{Secrets: s.secrets}
	cfg := Config{
		Version: "1.2.3",
		Token:   token,
		Runs:    s.runs,
		Checkouts: fakeCheckouts{
			"aaaaaaaaaaaa": {ID: "aaaaaaaaaaaa", Path: "/wt/a", RepoID: "r1", Repo: "/repo", LastRunID: new("r1")},
			// A worktree added but never tested.
			"cccccccccccc": {ID: "cccccccccccc", Path: "/wt/c", RepoID: "r1", Repo: "/repo"},
		},
		Adder:       s.adder,
		Home:        "/home/me",
		Events:      s.bus,
		Repos:       fakeRepos{},
		Reports:     s.reports,
		Diagrams:    s.diagrams,
		Deliveries:  s.deliveries,
		Questions:   s.questions,
		Skills:      s.skills,
		Setup:       s.setup,
		Environ:     []string{"PATH=/bin"},
		Environment: s.environ,
		SignIns:     s.signIns,
		Shutdown:    func() { s.shutdowns++ },
		Web:         web,
		Done:        s.done,
		Heartbeat:   time.Hour,
		Now:         func() time.Time { return s.now },
		Docker:      dockerFunc(func(context.Context) (docker.Host, error) { return s.docker.host, s.docker.err }),
		Reveal: func(_ context.Context, dir string) error {
			s.revealed = dir
			return s.revealErr
		},
		Settings:     fakeSettings{s},
		Updates:      s.updates,
		Releaser:     s.releaser,
		Lists:        s.lists,
		LocalValues:  s.vault,
		Explorer:     s.explorer,
		Services:     s.services,
		Worktrees:    s.worktrees,
		BaseApps:     s.baseApps,
		WorktreeApps: s.worktreeApps,
	}
	s.Server = httptest.NewUnstartedServer(nil)
	s.Config.Handler = New(cfg, func() int {
		_, port, _ := strings.Cut(s.Listener.Addr().String(), ":")
		p, _ := strconv.Atoi(port)
		return p
	}())
	s.Start()
	t.Cleanup(func() {
		select {
		case <-s.done:
		default:
			close(s.done)
		}
		s.Close()
	})
	return s
}

func (s *server) do(t *testing.T, method, path, body string, header map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, s.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	for k, v := range header {
		if v == "" {
			req.Header.Del(k)
			continue
		}
		req.Header.Set(k, v)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSecurity(t *testing.T) {
	s := newServer(t, nil)
	_, port, _ := strings.Cut(s.Listener.Addr().String(), ":")
	tests := []struct {
		name   string
		header map[string]string
		want   int
	}{
		{name: "bearer token", want: http.StatusOK},
		{name: "localhost host", header: map[string]string{"Host": "localhost:" + port}, want: http.StatusOK},
		{name: "foreign host", header: map[string]string{"Host": "evil.example:" + port}, want: http.StatusForbidden},
		{name: "wrong port", header: map[string]string{"Host": "127.0.0.1:1"}, want: http.StatusForbidden},
		{name: "fetch metadata alone", header: map[string]string{"Authorization": "", "Sec-Fetch-Site": "same-origin"}, want: http.StatusUnauthorized},
		{name: "other local port", header: map[string]string{"Authorization": "", "Sec-Fetch-Site": "same-site"}, want: http.StatusUnauthorized},
		{name: "external fetch", header: map[string]string{"Authorization": "", "Sec-Fetch-Site": "cross-site"}, want: http.StatusUnauthorized},
		{name: "foreign origin", header: map[string]string{"Authorization": "", "Sec-Fetch-Site": "same-origin", "Origin": "https://example.org"}, want: http.StatusForbidden},
		{name: "no token", header: map[string]string{"Authorization": ""}, want: http.StatusUnauthorized},
		{name: "wrong token", header: map[string]string{"Authorization": "Bearer nope"}, want: http.StatusUnauthorized},
		{name: "cookie", header: map[string]string{"Authorization": "", "Cookie": s.tokenCookie() + "=" + token}, want: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", s.URL+"/api/v1/runtime", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			for k, v := range tt.header {
				switch {
				case k == "Host":
					req.Host = v
				case v == "":
					req.Header.Del(k)
				default:
					req.Header.Set(k, v)
				}
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tt.want {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tt.want)
			}
		})
	}
}

// Every route under /api needs the token, whichever service answers it,
// and none is asked before.
func TestEveryRouteNeedsTheToken(t *testing.T) {
	routes := []struct{ method, path string }{
		{"GET", "/api/v1/schemas"}, {"GET", "/api/v1/repos"}, {"GET", "/api/v1/reports/" + reportID},
		{"GET", "/api/v1/projects/community/diagram"}, {"GET", "/api/v1/projects/community/diagram:render"},
		{"GET", "/api/v1/checkouts/aaaaaaaaaaaa/status"}, {"POST", "/api/v1/checkouts/aaaaaaaaaaaa:release"},
		{"POST", "/api/v1/checkouts/aaaaaaaaaaaa/runs"}, {"POST", "/api/v1/checkouts/aaaaaaaaaaaa:checkSettings"},
		{"GET", "/api/v1/repos/r1/localValues"}, {"GET", "/api/v1/repos/r1/localValues/A"}, {"PATCH", "/api/v1/repos/r1/localValues/A"},
		{"POST", "/api/v1/agent/checkouts/aaaaaaaaaaaa:submitReport"}, {"POST", "/api/v1/projectLists:check"},
	}
	s := newServer(t, nil)
	for _, r := range routes {
		resp := s.do(t, r.method, r.path, `{"value":"v"}`, map[string]string{"Authorization": ""})
		if body := readBody(t, resp); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s = %d %s, want 401", r.method, r.path, resp.StatusCode, body)
		}
	}
	if len(s.diagrams.calls) != 0 || len(s.reports.calls) != 0 || s.releaser.got != "" || len(s.services.started) != 0 || len(s.worktrees.asked) != 0 || len(s.setup.calls) != 0 || len(s.vault.values) != 0 {
		t.Fatal("a service was asked without the token")
	}
}

func TestSignIn(t *testing.T) {
	s := newServer(t, nil)
	noAuth := map[string]string{"Authorization": ""}

	// The long-lived token never travels in a URL.
	if resp := s.do(t, "GET", "/?token="+token, "", noAuth); len(resp.Cookies()) != 0 {
		t.Fatalf("?token= set cookies %+v; only a sign-in code may", resp.Cookies())
	}
	if resp := s.do(t, "POST", "/api/v1/signInCodes", "", noAuth); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("code without the token: status %d, want 401", resp.StatusCode)
	}

	code := s.signInCode(t)
	resp := s.do(t, "GET", "/?code="+code, "", noAuth)
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
		t.Fatalf("status %d, location %q; want a redirect to /", resp.StatusCode, resp.Header.Get("Location"))
	}
	cookie := resp.Cookies()
	if len(cookie) != 1 || cookie[0].Name != s.tokenCookie() || cookie[0].Value != token || !cookie[0].HttpOnly ||
		cookie[0].SameSite != http.SameSiteStrictMode || cookie[0].MaxAge < 365*24*60*60 {
		t.Fatalf("cookies = %+v, want an HttpOnly, SameSite=Strict cookie that lasts at least a year", cookie)
	}
	if resp := s.do(t, "GET", "/?code="+code, "", noAuth); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("reused code: status %d, want 401", resp.StatusCode)
	}

	late := s.signInCode(t)
	s.now = s.now.Add(signInCodeTTL + time.Second)
	if resp := s.do(t, "GET", "/?code="+late, "", noAuth); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expired code: status %d, want 401", resp.StatusCode)
	}
	if resp := s.do(t, "GET", "/?code=wrong", "", noAuth); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong code: status %d, want 401", resp.StatusCode)
	}
}

func (s *server) signInCode(t *testing.T) string {
	t.Helper()
	resp := s.do(t, "POST", "/api/v1/signInCodes", "", nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("sign-in code: status %d, body %s", resp.StatusCode, readBody(t, resp))
	}
	var out struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || len(out.Code) < 32 {
		t.Fatalf("sign-in code = %q, %v; want a long random code", out.Code, err)
	}
	return out.Code
}

func TestRejectsOtherOrigins(t *testing.T) {
	s := newServer(t, nil)
	cookie := map[string]string{"Authorization": "", "Cookie": s.tokenCookie() + "=" + token}
	tests := []struct {
		name   string
		origin string
		want   int
	}{
		{"no origin", "", http.StatusAccepted},
		{"own origin", s.URL, http.StatusAccepted},
		{"another site", "https://evil.example", http.StatusForbidden},
		{"another local port", "http://127.0.0.1:1", http.StatusForbidden},
		{"opaque origin", "null", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			header := map[string]string{}
			for k, v := range cookie {
				header[k] = v
			}
			header["Origin"] = tt.origin
			if resp := s.do(t, "POST", "/api/v1/runtime:shutdown", "", header); resp.StatusCode != tt.want {
				t.Fatalf("status %d, want %d", resp.StatusCode, tt.want)
			}
		})
	}
}

func TestHealthAndShutdown(t *testing.T) {
	s := newServer(t, nil)
	if body := readBody(t, s.do(t, "GET", "/api/v1/runtime", "", nil)); strings.TrimSpace(body) != `{"version":"1.2.3"}` {
		t.Fatalf("health = %s", body)
	}
	if resp := s.do(t, "POST", "/api/v1/runtime:shutdown", "", nil); resp.StatusCode != http.StatusAccepted || s.shutdowns != 1 {
		t.Fatalf("shutdown: status %d, calls %d; want 202 and one call", resp.StatusCode, s.shutdowns)
	}
}

// A checkout's runs collection creates a run in its worktree from names, a
// scope and the environment `redpact test` sends; an empty body runs the
// whole default list. Retesting is the checkout's own custom method.
func TestCheckoutRuns(t *testing.T) {
	tests := []struct {
		name          string
		path          string
		body          string
		err           error
		wantCode      int
		wantErr       string
		wantRetested  string
		wantSubmitted *runner.RecordRequest
	}{
		{name: "an empty object runs the default list", body: `{}`, wantCode: 202, wantSubmitted: &runner.RecordRequest{Dir: "/wt/a", Scope: config.ScopeFull}},
		{name: "no body runs the default list", body: ``, wantCode: 202, wantSubmitted: &runner.RecordRequest{Dir: "/wt/a", Scope: config.ScopeFull}},
		{name: "retest", path: "/api/v1/checkouts/aaaaaaaaaaaa:retest", body: `{}`, wantCode: 202, wantRetested: "aaaaaaaaaaaa"},
		{name: "retest without a body", path: "/api/v1/checkouts/aaaaaaaaaaaa:retest", body: ``, wantCode: 202, wantRetested: "aaaaaaaaaaaa"},
		{
			name: "names, scope and env run in the worktree", body: `{"names": ["unit"], "scope": "change", "env": ["PATH=/bin"]}`, wantCode: 202,
			wantSubmitted: &runner.RecordRequest{Dir: "/wt/a", Names: []string{"unit"}, Scope: config.ScopeChange, Env: []string{"PATH=/bin"}},
		},
		{name: "a scope alone", body: `{"scope": "full"}`, wantCode: 202, wantSubmitted: &runner.RecordRequest{Dir: "/wt/a", Scope: config.ScopeFull}},
		// Clients from before scopes asked for the whole default list.
		{name: "names without a scope", body: `{"names": ["unit"]}`, wantCode: 202, wantSubmitted: &runner.RecordRequest{Dir: "/wt/a", Names: []string{"unit"}, Scope: config.ScopeFull}},
		{name: "env alone is not a retest", body: `{"env": ["A=1"]}`, wantCode: 202, wantSubmitted: &runner.RecordRequest{Dir: "/wt/a", Scope: config.ScopeFull, Env: []string{"A=1"}}},
		{name: "bad json", body: `{`, wantCode: 400, wantErr: "invalid_request"},
		{name: "unknown scope", body: `{"scope": "named"}`, wantCode: 400, wantErr: "invalid_request"},
		{name: "settings problem", body: `{"scope": "change"}`, err: &runner.Error{Code: runner.SettingsInvalid, Err: errors.New("bad")}, wantCode: 422, wantErr: "settings_invalid"},
		{name: "closing", body: `{"scope": "change"}`, err: runner.ErrClosed, wantCode: 503, wantErr: "shutting_down"},
		{name: "unexpected", body: `{"scope": "change"}`, err: errors.New("boom"), wantCode: 500, wantErr: "internal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			s.runs.err = tt.err
			path := tt.path
			if path == "" {
				path = "/api/v1/checkouts/aaaaaaaaaaaa/runs"
			}
			resp := s.do(t, "POST", path, tt.body, nil)
			var body struct {
				evidence.Run
				Error struct{ Code, Message string }
			}
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != tt.wantCode || body.Error.Code != tt.wantErr {
				t.Fatalf("status %d, error %+v; want %d %q", resp.StatusCode, body.Error, tt.wantCode, tt.wantErr)
			}
			if tt.wantErr == "" && body.ID == "" {
				t.Fatalf("answer %+v, want the queued run", body.Run)
			}
			if s.runs.retested != tt.wantRetested {
				t.Fatalf("retested %q, want %q", s.runs.retested, tt.wantRetested)
			}
			if tt.wantSubmitted != nil && !reflect.DeepEqual(s.runs.submitted, *tt.wantSubmitted) {
				t.Fatalf("submitted %+v, want %+v", s.runs.submitted, *tt.wantSubmitted)
			}
			if tt.wantSubmitted == nil && tt.err == nil && !reflect.DeepEqual(s.runs.submitted, runner.RecordRequest{}) {
				t.Fatalf("submitted %+v, want no run", s.runs.submitted)
			}
		})
	}
}

// Every route of a checkout the runtime does not know answers not_found
// before it reads a body or asks a service.
func TestUnknownCheckout(t *testing.T) {
	const at, agent = "/api/v1/checkouts/bbbbbbbbbbbb", "/api/v1/agent/checkouts/bbbbbbbbbbbb"
	routes := []struct{ method, path string }{
		{"GET", at}, {"GET", at + "/status"}, {"POST", at + "/services:start"}, {"GET", at + "/app"}, {"POST", at + "/app:start"}, {"POST", at + "/app:stop"}, {"POST", at + "/runs"}, {"POST", at + ":retest"},
		{"POST", at + ":planTests"}, {"POST", at + ":reveal"}, {"POST", at + ":release"},
		{"POST", at + ":checkSettings"}, {"POST", at + ":applySettings"},
		{"POST", agent + ":submitReport"}, {"POST", agent + ":uploadDiagram"},
		{"GET", agent + "/exploration"}, {"POST", agent + "/exploration:start"},
		{"POST", agent + "/exploration:addRequest"}, {"POST", agent + "/exploration:finish"},
	}
	s := newServer(t, nil)
	for _, r := range routes {
		resp := s.do(t, r.method, r.path, `{"title":"t","request":{"method":"GET"}}`, nil)
		if body := readBody(t, resp); resp.StatusCode != http.StatusNotFound || !strings.Contains(body, `{"code":"not_found","message":"unknown checkout"}`) {
			t.Errorf("%s %s = %d %s, want not_found", r.method, r.path, resp.StatusCode, body)
		}
	}
	if s.runs.retested != "" || s.releaser.got != "" || len(s.explorer.calls) != 0 || len(s.worktrees.asked) != 0 || s.revealed != "" {
		t.Fatal("a route asked a service about an unknown checkout")
	}
}

func TestReadRuns(t *testing.T) {
	s := newServer(t, nil)
	if body := readBody(t, s.do(t, "GET", "/api/v1/runs/r1", "", nil)); !strings.Contains(body, `"name":"unit"`) {
		t.Fatalf("run = %s, want its tests", body)
	}
	if resp := s.do(t, "GET", "/api/v1/runs/missing", "", nil); resp.StatusCode != 404 {
		t.Fatalf("missing run: status %d, want 404", resp.StatusCode)
	}
	resp := s.do(t, "GET", "/api/v1/runs/r1/logs/unit", "", nil)
	if resp.Header.Get("Content-Type") != "text/plain; charset=utf-8" || readBody(t, resp) != "log of r1/unit" {
		t.Fatalf("log: content type %q", resp.Header.Get("Content-Type"))
	}
}

func TestCheckouts(t *testing.T) {
	s := newServer(t, nil)
	if body := readBody(t, s.do(t, "GET", "/api/v1/checkouts", "", nil)); !strings.HasPrefix(body, `[{"id":"aaaaaaaaaaaa"`) {
		t.Fatalf("checkouts = %s", body)
	}
	if resp := s.do(t, "GET", "/api/v1/checkouts/aaaaaaaaaaaa", "", nil); resp.StatusCode != 200 {
		t.Fatalf("checkout: status %d", resp.StatusCode)
	}
}

func TestEvents(t *testing.T) {
	s := newServer(t, nil)
	s.bus.Publish(evidence.Event{Type: evidence.RunQueued, RunID: "r1"})
	s.bus.Publish(evidence.Event{Type: evidence.RunQueued, RunID: "r2"})

	t.Run("resume one run", func(t *testing.T) {
		resp := s.do(t, "GET", "/api/v1/events?run=r1", "", map[string]string{"Last-Event-ID": "0"})
		if resp.Header.Get("Content-Type") != "text/event-stream" {
			t.Fatalf("content type = %q", resp.Header.Get("Content-Type"))
		}
		r := bufio.NewReader(resp.Body)
		if id, data := nextEvent(t, r); id != "1" || !strings.Contains(data, `"runId":"r1"`) {
			t.Fatalf("first event %s %s, want r1's backlog", id, data)
		}
		s.bus.Publish(evidence.Event{Type: evidence.TestLog, RunID: "r2"})
		s.bus.Publish(evidence.Event{Type: evidence.TestLog, RunID: "r1", Text: "hi"})
		if id, data := nextEvent(t, r); id != "4" || !strings.Contains(data, `"text":"hi"`) {
			t.Fatalf("live event %s %s, want r1's log", id, data)
		}
	})

	t.Run("new subscribers get no backlog", func(t *testing.T) {
		resp := s.do(t, "GET", "/api/v1/events", "", nil)
		r := bufio.NewReader(resp.Body)
		s.bus.Publish(evidence.Event{Type: evidence.RunStarted, RunID: "r3"})
		if _, data := nextEvent(t, r); !strings.Contains(data, `"runId":"r3"`) {
			t.Fatalf("event %s, want only the new one", data)
		}
	})

	t.Run("browsers are told to come back soon", func(t *testing.T) {
		resp := s.do(t, "GET", "/api/v1/events", "", nil)
		r := bufio.NewReader(resp.Body)
		for {
			line, err := r.ReadString('\n')
			if err != nil || line == "\n" {
				t.Fatal("the stream opened without a retry delay")
			}
			if line == "retry: 500\n" {
				return
			}
		}
	})

	t.Run("streams end on shutdown", func(t *testing.T) {
		resp := s.do(t, "GET", "/api/v1/events", "", nil)
		close(s.done)
		done := make(chan struct{})
		go func() {
			_, _ = io.Copy(io.Discard, resp.Body)
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("stream still open after shutdown")
		}
	})
}

// nextEvent reads one SSE event, skipping comments.
func nextEvent(t *testing.T, r *bufio.Reader) (id, data string) {
	t.Helper()
	deadline := time.AfterFunc(2*time.Second, func() { t.Error("timed out waiting for an event") })
	defer deadline.Stop()
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("stream ended: %v", err)
		}
		line = strings.TrimRight(line, "\n")
		switch {
		case strings.HasPrefix(line, "id: "):
			id = strings.TrimPrefix(line, "id: ")
		case strings.HasPrefix(line, "data: "):
			data = strings.TrimPrefix(line, "data: ")
		case line == "" && data != "":
			return id, data
		}
	}
}

func TestWeb(t *testing.T) {
	t.Run("not built", func(t *testing.T) {
		s := newServer(t, fstest.MapFS{})
		resp := s.do(t, "GET", "/", "", map[string]string{"Authorization": ""})
		if body := readBody(t, resp); resp.StatusCode != 200 || !strings.Contains(body, "install.sh") || !strings.Contains(body, "npm --prefix web run build") {
			t.Fatalf("status %d, body %q; want the release installer and the build hint", resp.StatusCode, body)
		}
	})
	t.Run("built", func(t *testing.T) {
		s := newServer(t, fstest.MapFS{
			"index.html":    {Data: []byte("<html>app</html>")},
			"assets/app.js": {Data: []byte("console.log(1)")},
		})
		for path, want := range map[string]string{"/": "<html>app</html>", "/runs/x": "<html>app</html>", "/assets/app.js": "console.log(1)"} {
			resp := s.do(t, "GET", path, "", map[string]string{"Authorization": ""})
			if body := readBody(t, resp); body != want {
				t.Errorf("GET %s = %q, want %q", path, body, want)
			}
		}
		// A report page runs scripts in a frame; the app's
		// frame-src keeps that frame from being sent to another site.
		if got := s.do(t, "GET", "/", "", map[string]string{"Authorization": ""}).Header.Get("Content-Security-Policy"); got != "frame-src 'self'; frame-ancestors 'self'" {
			t.Errorf("Content-Security-Policy = %q, want frame-src 'self'", got)
		}
		if resp := s.do(t, "GET", "/api/nope", "", nil); resp.StatusCode != 404 {
			t.Fatalf("unknown API path: status %d, want 404", resp.StatusCode)
		}
	})
}

type fakeRuns struct {
	// run and log, when set, are what Run and Log answer.
	run       *evidence.Run
	log       []byte
	err       error
	submitted runner.RecordRequest
	retested  string
}

func (f *fakeRuns) Submit(_ context.Context, req runner.RecordRequest) (evidence.Run, error) {
	f.submitted = req
	if f.err != nil {
		return evidence.Run{}, f.err
	}
	return evidence.Run{Info: evidence.Info{ID: "r1", Status: evidence.StatusQueued}}, nil
}

func (f *fakeRuns) Retest(_ context.Context, checkout string) (evidence.Run, error) {
	f.retested = checkout
	return evidence.Run{Info: evidence.Info{ID: "r2"}}, nil
}

func (f *fakeRuns) Run(id string) (evidence.Run, error) {
	if id != "r1" {
		return evidence.Run{}, runner.ErrNotFound
	}
	if f.run != nil {
		return *f.run, nil
	}
	return evidence.Run{Info: evidence.Info{ID: "r1"}, Tests: []evidence.Test{{Name: "unit"}}}, nil
}

func (f *fakeRuns) Log(id, test string) ([]byte, error) {
	if f.log != nil {
		return f.log, nil
	}
	return []byte("log of " + id + "/" + test), nil
}

type fakeCheckouts map[string]evidence.Checkout

func (f fakeCheckouts) List() []evidence.Checkout {
	var out []evidence.Checkout
	for _, c := range f {
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b evidence.Checkout) int { return strings.Compare(a.ID, b.ID) })
	return out
}

func (f fakeCheckouts) Get(id string) (evidence.Checkout, bool) {
	c, ok := f[id]
	return c, ok
}

func TestEventsRejectsBadLastEventID(t *testing.T) {
	s := newServer(t, nil)
	for _, last := range []string{"-1", "x", "1.5", "99999999999999999999"} {
		t.Run(last, func(t *testing.T) {
			resp := s.do(t, "GET", "/api/v1/events", "", map[string]string{"Last-Event-ID": last})
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("status %d, want 400", resp.StatusCode)
			}
		})
	}
}

type fakeDocker struct {
	host docker.Host
	err  error
}

type dockerFunc func(context.Context) (docker.Host, error)

func (f dockerFunc) Host(ctx context.Context) (docker.Host, error) { return f(ctx) }

// Routes no client calls are gone and answer the router's own 404: a report
// goes in through the agent's submitReport, the machine check names the
// Docker engine, a scan runs in the CLI's process, settings checks, runs and
// status are asked of a checkout, local values of a repository, and every
// route moved under /api/v1 with no alias left at its old path.
func TestRemovedRoutes(t *testing.T) {
	s := newServer(t, nil)
	for _, tt := range []struct{ method, path, body string }{
		{"POST", "/api/reports", `{"dir":"/wt/a","summary":"s"}`},
		{"GET", "/api/docker", ""},
		{"POST", "/api/setup/scan", `{"dir":"/wt/a"}`},
		{"POST", "/api/setup/check", `{"dir":"/wt/a","settings":"{}"}`},
		{"POST", "/api/setup/apply", `{"dir":"/wt/a","settings":"{}"}`},
		{"POST", "/api/runs", `{"dir":"/wt/a","scope":"full"}`},
		{"POST", "/api/test-plans", `{"dir":"/wt/a","scope":"full"}`},
		{"POST", "/api/status", `{"dir":"/wt/a"}`},
		{"POST", "/api/local-values/list", `{"dir":"/wt/a"}`},
		{"POST", "/api/local-values/set", `{"dir":"/wt/a","name":"A","value":"v"}`},
		{"POST", "/api/local-values/unset", `{"dir":"/wt/a","name":"A"}`},
		{"POST", "/api/results", `{"dir":"/wt/a","summary":"s"}`},
		{"POST", "/api/explorations/state", `{"dir":"/wt/a"}`},
		{"POST", "/api/explorations/start", `{"dir":"/wt/a","title":"t"}`},
		{"POST", "/api/explorations/requests", `{"dir":"/wt/a","request":{"method":"GET","path":"/"}}`},
		{"POST", "/api/explorations/finish", `{"dir":"/wt/a","result":"pass"}`},
		{"POST", "/api/diagrams", `{"dir":"/wt/a","page":"x"}`},
		// The routes before the version prefix and Google API style names.
		{"GET", "/api/health", ""},
		{"POST", "/api/shutdown", ""},
		{"GET", "/api/update", ""},
		{"POST", "/api/update", ""},
		{"POST", "/api/update/check", ""},
		{"POST", "/api/sign-in-codes", ""},
		{"GET", "/api/machine", ""},
		{"GET", "/api/environment", ""},
		{"GET", "/api/events", ""},
		{"GET", "/api/runs/r1", ""},
		{"GET", "/api/runs/r1/answer", ""},
		{"GET", "/api/runs/r1/logs/unit", ""},
		{"GET", "/api/checkouts", ""},
		{"POST", "/api/checkouts", `{"dir":"/wt/a"}`},
		{"GET", "/api/checkouts/aaaaaaaaaaaa", ""},
		{"DELETE", "/api/checkouts/aaaaaaaaaaaa", ""},
		{"POST", "/api/checkouts/aaaaaaaaaaaa/runs", `{}`},
		{"POST", "/api/checkouts/aaaaaaaaaaaa/test-plans", `{"scope":"full"}`},
		{"GET", "/api/checkouts/aaaaaaaaaaaa/status", ""},
		{"GET", "/api/checkouts/aaaaaaaaaaaa/changes", ""},
		{"GET", "/api/checkouts/aaaaaaaaaaaa/tree", ""},
		{"GET", "/api/checkouts/aaaaaaaaaaaa/files?path=w.txt", ""},
		{"POST", "/api/checkouts/aaaaaaaaaaaa/reveal", `{}`},
		{"POST", "/api/checkouts/aaaaaaaaaaaa/delivery", `{}`},
		{"GET", "/api/checkouts/aaaaaaaaaaaa/delivery/options", ""},
		{"POST", "/api/checkouts/aaaaaaaaaaaa/fix", `{}`},
		{"POST", "/api/checkouts/aaaaaaaaaaaa/questions", `{"message":"m"}`},
		{"POST", "/api/checkouts/aaaaaaaaaaaa/setup-questions", `{"message":"m"}`},
		{"POST", "/api/checkouts/aaaaaaaaaaaa/setup/check", `{"settings":"{}"}`},
		{"POST", "/api/checkouts/aaaaaaaaaaaa/setup/apply", `{"settings":"{}"}`},
		{"POST", "/api/releases", `{"dir":"/wt/a"}`},
		{"GET", "/api/repos", ""},
		{"GET", "/api/repos/r1/graph", ""},
		{"GET", "/api/repos/r1/work", ""},
		{"GET", "/api/repos/r1/tests", ""},
		{"GET", "/api/repos/r1/local-values", ""},
		{"PUT", "/api/repos/r1/local-values/A", `{"value":"v"}`},
		{"DELETE", "/api/repos/r1/local-values/A", ""},
		{"GET", "/api/repos/r1/commits/" + strings.Repeat("a", 40) + "/changes", ""},
		{"GET", "/api/repos/r1/commits/" + strings.Repeat("a", 40) + "/tree", ""},
		{"GET", "/api/repos/r1/commits/" + strings.Repeat("a", 40) + "/files?path=a.txt", ""},
		{"GET", "/api/reports/aaaaaaaaaaaa", ""},
		{"POST", "/api/reports/aaaaaaaaaaaa/change-requests", `{"body":"b"}`},
		{"GET", "/api/projects", ""},
		{"GET", "/api/projects/r1/stack", ""},
		{"GET", "/api/projects/r1/inbox", ""},
		{"GET", "/api/projects/r1/diagram", ""},
		{"GET", "/api/projects/r1/diagram/page", ""},
		{"POST", "/api/project-lists/scan", `{}`},
		{"POST", "/api/project-lists/check", `{}`},
		{"POST", "/api/project-lists/apply", `{}`},
		{"POST", "/api/project-lists/save", `{}`},
		{"GET", "/api/agents?checkout=aaaaaaaaaaaa", ""},
		{"GET", "/api/agents/a1/output", ""},
		{"POST", "/api/agents/a1/stop", `{}`},
		{"GET", "/api/agents/limits", ""},
		{"GET", "/api/agents/sign-in", ""},
		{"PUT", "/api/agents/sign-in/token", `{"token":"t"}`},
		{"DELETE", "/api/agents/sign-in/token", ""},
		{"GET", "/api/agents/sign-in/check", ""},
		{"GET", "/api/agents/sign-in/login", ""},
		{"POST", "/api/agents/sign-in/login", ""},
		{"DELETE", "/api/agents/sign-in/login", ""},
		{"POST", "/api/agents/sign-in/login/code", `{"code":"c"}`},
		{"GET", "/api/skills", ""},
		{"POST", "/api/skills/install", `{}`},
		{"POST", "/api/agent/results", `{"dir":"/wt/a","summary":"s"}`},
		{"POST", "/api/agent/explorations/state", `{"dir":"/wt/a"}`},
		{"POST", "/api/agent/explorations/start", `{"dir":"/wt/a","title":"t"}`},
		{"POST", "/api/agent/explorations/requests", `{"dir":"/wt/a","request":{"method":"GET","path":"/"}}`},
		{"POST", "/api/agent/explorations/finish", `{"dir":"/wt/a","result":"pass"}`},
		{"POST", "/api/agent/diagrams", `{"dir":"/wt/a","html":"x"}`},
		// Under the new prefix, the old shapes are gone too.
		{"PUT", "/api/v1/repos/r1/localValues/A", `{"value":"v"}`},
		{"POST", "/api/v1/agent/checkouts/aaaaaaaaaaaa/exploration", ""},
	} {
		resp := s.do(t, tt.method, tt.path, tt.body, nil)
		if body := readBody(t, resp); resp.StatusCode != http.StatusNotFound || !strings.Contains(body, "no such endpoint") {
			t.Errorf("%s %s = %d %s, want no such endpoint", tt.method, tt.path, resp.StatusCode, body)
		}
	}
}

func TestBrowserSignInHelp(t *testing.T) {
	s := newServer(t, fstest.MapFS{"index.html": {Data: []byte("app")}, "signin.html": {Data: []byte("built sign-in entry")}})
	for _, path := range []string{"/runs/x", "/?code=expired"} {
		resp := s.do(t, "GET", path, "", map[string]string{"Authorization": "", "Accept": "text/html"})
		body := readBody(t, resp)
		if body != "built sign-in entry" {
			t.Errorf("GET %s lacks branded agent handoff", path)
		}
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s = %d %q, want browser sign-in instructions", path, resp.StatusCode, body)
		}
	}
	headers := map[string]string{"Authorization": "", "Accept": "text/html", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "document"}
	resp := s.do(t, "GET", "/runs/x", "", headers)
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK || body != "app" {
		t.Errorf("direct browser visit = %d %q, want app", resp.StatusCode, body)
	}
	cookies := resp.Cookies()
	if len(cookies) != 1 || cookies[0].Value == token || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("want a separate HttpOnly, SameSite=Strict browser session")
	}
	session := map[string]string{"Authorization": "", "Cookie": cookies[0].Name + "=" + cookies[0].Value, "Sec-Fetch-Site": "same-origin"}
	if resp := s.do(t, "GET", "/api/v1/runtime", "", session); resp.StatusCode != http.StatusOK {
		t.Fatalf("browser session: status %d", resp.StatusCode)
	}
	if resp := s.do(t, "POST", "/api/v1/signInCodes", "", session); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("browser session issuing runtime credentials: status %d", resp.StatusCode)
	}
	headers["Sec-Fetch-Dest"] = "iframe"
	if resp := s.do(t, "GET", "/", "", headers); len(resp.Cookies()) != 0 {
		t.Fatal("embedded document received a session")
	}
}

// A browser tab opened on the runtime keeps working when the runtime
// restarts, and a dev and a release runtime on other ports do not overwrite
// each other's session: browsers share cookies across the ports of a host.
func TestBrowserSessionSurvivesRestartAndOtherPorts(t *testing.T) {
	cfg := Config{Token: token, Web: fstest.MapFS{"index.html": {Data: []byte("app")}}}
	open := func(h http.Handler, port int) *http.Cookie {
		t.Helper()
		req := httptest.NewRequest("GET", "/", nil)
		req.Host = fmt.Sprintf("127.0.0.1:%d", port)
		req.Header.Set("Accept", "text/html")
		req.Header.Set("Sec-Fetch-Mode", "navigate")
		req.Header.Set("Sec-Fetch-Dest", "document")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		cookies := rec.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatalf("port %d: want one session cookie, got %v", port, cookies)
		}
		return cookies[0]
	}
	health := func(h http.Handler, port int, c *http.Cookie) int {
		req := httptest.NewRequest("GET", "/api/v1/runtime", nil)
		req.Host = fmt.Sprintf("127.0.0.1:%d", port)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		req.AddCookie(c)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	release := open(New(cfg, 23357), 23357)
	if got := health(New(cfg, 23357), 23357, release); got != http.StatusOK {
		t.Errorf("after a restart the open tab gets %d, want 200", got)
	}
	dev := open(New(cfg, 23358), 23358)
	if dev.Name == release.Name {
		t.Errorf("runtimes on two ports both set cookie %q", dev.Name)
	}
}

// tokenCookie is the name of the token cookie for this server's port.
func (s *server) tokenCookie() string {
	_, port, _ := strings.Cut(s.Listener.Addr().String(), ":")
	return cookieName + "_" + port
}

// A custom method shares its resource's path segment: the router matches
// the segment, and the verb after its last colon picks the handler, which
// reads the resource's id without it. Anything else answers as the router's
// catch-all does.
func TestResourceMethods(t *testing.T) {
	mux := http.NewServeMux()
	answer := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, name+" "+r.PathValue("id"))
		}
	}
	resource(mux, "/things/{id}", map[string]http.HandlerFunc{
		"GET":          answer("get"),
		"DELETE":       answer("delete"),
		"POST :retest": answer("retest"),
		"POST :fix":    answer("fix"),
	})
	mux.HandleFunc("/", noSuchEndpoint)
	tests := []struct {
		name, method, path string
		status             int
		body               string
	}{
		{"get keeps working", "GET", "/things/a1", 200, "get a1"},
		{"delete keeps working", "DELETE", "/things/a1", 200, "delete a1"},
		{"a verb", "POST", "/things/a1:retest", 200, "retest a1"},
		{"another verb", "POST", "/things/a1:fix", 200, "fix a1"},
		{"an escaped colon", "POST", "/things/a1%3Aretest", 200, "retest a1"},
		{"an id with a colon splits at the last", "POST", "/things/a:b:fix", 200, "fix a:b"},
		{"a missing verb", "POST", "/things/a1", 404, "no such endpoint"},
		{"an unknown verb", "POST", "/things/a1:nope", 404, "no such endpoint"},
		{"an empty verb", "POST", "/things/a1:", 404, "no such endpoint"},
		{"a verb with the wrong method", "GET", "/things/a1:retest", 404, "no such endpoint"},
		{"delete with a verb", "DELETE", "/things/a1:retest", 404, "no such endpoint"},
		{"a method the resource lacks", "PUT", "/things/a1", 404, "no such endpoint"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
			if rec.Code != tt.status || !strings.Contains(rec.Body.String(), tt.body) {
				t.Fatalf("%s %s = %d %s, want %d %q", tt.method, tt.path, rec.Code, rec.Body.String(), tt.status, tt.body)
			}
			if tt.status == http.StatusNotFound && !strings.Contains(rec.Body.String(), `"not_found"`) {
				t.Fatalf("%s %s = %s, want the router's not_found", tt.method, tt.path, rec.Body.String())
			}
		})
	}
}
