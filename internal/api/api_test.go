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
	machine    config.Local
	machineErr error
	// localValues are local values by repository ID.
	localValues map[string]map[string]string
	updates     *fakeUpdates
}

// fakeSettings reads the server's machine settings and local values.
type fakeSettings struct{ s *server }

func (f fakeSettings) Local() (config.Local, error) { return f.s.machine, f.s.machineErr }

func (f fakeSettings) LoadEnv(repoID string) (map[string]string, error) {
	return f.s.localValues[repoID], nil
}

func newServer(t *testing.T, web fstest.MapFS) *server {
	t.Helper()
	s := &server{runs: &fakeRuns{}, reports: &fakeReports{}, diagrams: &fakeDiagrams{}, deliveries: &fakeDeliveries{}, questions: &fakeQuestions{}, skills: &fakeSkills{}, setup: &fakeSetup{}, environ: &fakeEnvironment{}, secrets: &memSecrets{values: map[string]string{}}, adder: &fakeAdder{}, updates: &fakeUpdates{}, bus: checkout.NewBus(100), done: make(chan struct{}), now: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)}
	s.signIns = &agent.SignInService{Secrets: s.secrets}
	cfg := Config{
		Version:     "1.2.3",
		Token:       token,
		Runs:        s.runs,
		Checkouts:   fakeCheckouts{"aaaaaaaaaaaa": {ID: "aaaaaaaaaaaa", Path: "/wt/a"}},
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
		Settings: fakeSettings{s},
		Updates:  s.updates,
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
			req, _ := http.NewRequest("GET", s.URL+"/api/health", nil)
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

func TestSignIn(t *testing.T) {
	s := newServer(t, nil)
	noAuth := map[string]string{"Authorization": ""}

	// The long-lived token never travels in a URL.
	if resp := s.do(t, "GET", "/?token="+token, "", noAuth); len(resp.Cookies()) != 0 {
		t.Fatalf("?token= set cookies %+v; only a sign-in code may", resp.Cookies())
	}
	if resp := s.do(t, "POST", "/api/sign-in-codes", "", noAuth); resp.StatusCode != http.StatusUnauthorized {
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
	resp := s.do(t, "POST", "/api/sign-in-codes", "", nil)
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
			if resp := s.do(t, "POST", "/api/shutdown", "", header); resp.StatusCode != tt.want {
				t.Fatalf("status %d, want %d", resp.StatusCode, tt.want)
			}
		})
	}
}

func TestHealthAndShutdown(t *testing.T) {
	s := newServer(t, nil)
	if body := readBody(t, s.do(t, "GET", "/api/health", "", nil)); strings.TrimSpace(body) != `{"version":"1.2.3"}` {
		t.Fatalf("health = %s", body)
	}
	if resp := s.do(t, "POST", "/api/shutdown", "", nil); resp.StatusCode != http.StatusAccepted || s.shutdowns != 1 {
		t.Fatalf("shutdown: status %d, calls %d; want 202 and one call", resp.StatusCode, s.shutdowns)
	}
}

func TestCreateRun(t *testing.T) {
	s := newServer(t, nil)
	resp := s.do(t, "POST", "/api/runs", `{"dir": "/wt/a/sub", "names": ["unit"], "scope": "change", "env": ["PATH=/bin"]}`, nil)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202: %s", resp.StatusCode, readBody(t, resp))
	}
	var run evidence.Run
	if err := json.NewDecoder(resp.Body).Decode(&run); err != nil {
		t.Fatal(err)
	}
	if run.ID != "r1" {
		t.Fatalf("run = %+v, want the queued run", run)
	}
	want := runner.RecordRequest{Dir: "/wt/a/sub", Names: []string{"unit"}, Scope: config.Change, Env: []string{"PATH=/bin"}}
	if !reflect.DeepEqual(s.runs.submitted, want) {
		t.Fatalf("submitted %+v, want %+v", s.runs.submitted, want)
	}
	// A client that names no scope gets a full run, as before scopes.
	s.do(t, "POST", "/api/runs", `{"dir": "/wt"}`, nil)
	if s.runs.submitted.Scope != config.Full {
		t.Fatalf("scope = %q, want full when none is named", s.runs.submitted.Scope)
	}

	tests := []struct {
		name     string
		body     string
		err      error
		wantCode int
		wantErr  string
	}{
		{name: "bad json", body: `{`, wantCode: 400, wantErr: "invalid_request"},
		{name: "relative dir", body: `{"dir": "sub"}`, wantCode: 400, wantErr: "invalid_request"},
		{name: "unknown scope", body: `{"dir": "/wt", "scope": "named"}`, wantCode: 400, wantErr: "invalid_request"},
		{name: "settings problem", body: `{"dir": "/wt"}`, err: &runner.Error{Code: runner.SettingsInvalid, Err: errors.New("bad")}, wantCode: 422, wantErr: "settings_invalid"},
		{name: "closing", body: `{"dir": "/wt"}`, err: runner.ErrClosed, wantCode: 503, wantErr: "shutting_down"},
		{name: "unexpected", body: `{"dir": "/wt"}`, err: errors.New("boom"), wantCode: 500, wantErr: "internal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s.runs.err = tt.err
			resp := s.do(t, "POST", "/api/runs", tt.body, nil)
			var body struct {
				Error struct{ Code, Message string }
			}
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != tt.wantCode || body.Error.Code != tt.wantErr {
				t.Fatalf("status %d, error %+v; want %d %s", resp.StatusCode, body.Error, tt.wantCode, tt.wantErr)
			}
		})
	}
}

func TestReadRuns(t *testing.T) {
	s := newServer(t, nil)
	if body := readBody(t, s.do(t, "GET", "/api/runs/r1", "", nil)); !strings.Contains(body, `"name":"unit"`) {
		t.Fatalf("run = %s, want its tests", body)
	}
	if resp := s.do(t, "GET", "/api/runs/missing", "", nil); resp.StatusCode != 404 {
		t.Fatalf("missing run: status %d, want 404", resp.StatusCode)
	}
	resp := s.do(t, "GET", "/api/runs/r1/logs/unit", "", nil)
	if resp.Header.Get("Content-Type") != "text/plain; charset=utf-8" || readBody(t, resp) != "log of r1/unit" {
		t.Fatalf("log: content type %q", resp.Header.Get("Content-Type"))
	}
}

func TestCheckouts(t *testing.T) {
	s := newServer(t, nil)
	if body := readBody(t, s.do(t, "GET", "/api/checkouts", "", nil)); !strings.HasPrefix(body, `[{"id":"aaaaaaaaaaaa"`) {
		t.Fatalf("checkouts = %s", body)
	}
	if resp := s.do(t, "GET", "/api/checkouts/aaaaaaaaaaaa", "", nil); resp.StatusCode != 200 {
		t.Fatalf("checkout: status %d", resp.StatusCode)
	}
	if resp := s.do(t, "GET", "/api/checkouts/bbbbbbbbbbbb", "", nil); resp.StatusCode != 404 {
		t.Fatalf("unknown checkout: status %d, want 404", resp.StatusCode)
	}
	if resp := s.do(t, "POST", "/api/checkouts/aaaaaaaaaaaa/runs", "{}", nil); resp.StatusCode != 202 || s.runs.retested != "aaaaaaaaaaaa" {
		t.Fatalf("retest: status %d, retested %q", resp.StatusCode, s.runs.retested)
	}
}

func TestEvents(t *testing.T) {
	s := newServer(t, nil)
	s.bus.Publish(evidence.Event{Type: evidence.RunQueued, RunID: "r1"})
	s.bus.Publish(evidence.Event{Type: evidence.RunQueued, RunID: "r2"})

	t.Run("resume one run", func(t *testing.T) {
		resp := s.do(t, "GET", "/api/events?run=r1", "", map[string]string{"Last-Event-ID": "0"})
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
		resp := s.do(t, "GET", "/api/events", "", nil)
		r := bufio.NewReader(resp.Body)
		s.bus.Publish(evidence.Event{Type: evidence.RunStarted, RunID: "r3"})
		if _, data := nextEvent(t, r); !strings.Contains(data, `"runId":"r3"`) {
			t.Fatalf("event %s, want only the new one", data)
		}
	})

	t.Run("streams end on shutdown", func(t *testing.T) {
		resp := s.do(t, "GET", "/api/events", "", nil)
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
	return evidence.Run{Info: evidence.Info{ID: "r1", Status: evidence.Queued}}, nil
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
			resp := s.do(t, "GET", "/api/events", "", map[string]string{"Last-Event-ID": last})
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

func TestDocker(t *testing.T) {
	s := newServer(t, nil)
	for _, tt := range []struct {
		host docker.Host
		want string
	}{
		{host: docker.Host{Source: `context "colima"`, Addr: "unix:///c.sock"}, want: `{"source":"context \"colima\"","addr":"unix:///c.sock","portHost":"localhost"}`},
		{host: docker.Host{Source: "DOCKER_HOST", Addr: "tcp://build:2375"}, want: `{"source":"DOCKER_HOST","addr":"tcp://build:2375","portHost":"build"}`},
	} {
		s.docker = fakeDocker{host: tt.host}
		resp := s.do(t, "GET", "/api/docker", "", nil)
		if body := strings.TrimSpace(readBody(t, resp)); resp.StatusCode != http.StatusOK || body != tt.want {
			t.Fatalf("docker = %d %s, want %s", resp.StatusCode, body, tt.want)
		}
	}

	s.docker = fakeDocker{err: errors.New("no Docker host answered:\n  default socket (unix:///var/run/docker.sock): refused")}
	resp := s.do(t, "GET", "/api/docker", "", nil)
	body := strings.TrimSpace(readBody(t, resp))
	if resp.StatusCode != http.StatusServiceUnavailable || body != `{"error":{"code":"docker_unavailable","message":"no Docker host answered:\n  default socket (unix:///var/run/docker.sock): refused"}}` {
		t.Fatalf("docker = %d %s", resp.StatusCode, body)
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
	if resp := s.do(t, "GET", "/api/health", "", session); resp.StatusCode != http.StatusOK {
		t.Fatalf("browser session: status %d", resp.StatusCode)
	}
	if resp := s.do(t, "POST", "/api/sign-in-codes", "", session); resp.StatusCode != http.StatusUnauthorized {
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
		req := httptest.NewRequest("GET", "/api/health", nil)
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
