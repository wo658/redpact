// Package api is the runtime's HTTP API, event stream and web UI, and the
// Client the CLI uses to find, start and talk to the per-user runtime.
package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/checkout"
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/setup"
)

// cookieName holds the session token in the browser.
const cookieName = "redpact_token"

const browserCookieName = "redpact_browser"

// signInCodeTTL is how long `redpact open` has to hand its one-time code
// to the browser.
const signInCodeTTL = time.Minute

// cookieMaxAge keeps a browser signed in across runtime restarts; the token
// it holds stays the same. 400 days is the most browsers
// accept.
const cookieMaxAge = 400 * 24 * 60 * 60

// Runs starts and reads runs.
type Runs interface {
	Submit(ctx context.Context, req runner.RecordRequest) (evidence.Run, error)
	Retest(ctx context.Context, checkoutID string) (evidence.Run, error)
	Run(id string) (evidence.Run, error)
	Log(id, test string) ([]byte, error)
}

// Checkouts reads known checkouts.
type Checkouts interface {
	List() []evidence.Checkout
	Get(id string) (evidence.Checkout, bool)
}

// Adder adds a worktree by path.
type Adder interface {
	Add(ctx context.Context, dir string) (evidence.Checkout, error)
	// Remove forgets a worktree added by path that no run named.
	Remove(id string) error
}

// Config is what the API serves.
type Config struct {
	Explorations func(string) ([]evidence.Exploration, error)
	Version      string
	Token        string
	Runs         Runs
	Checkouts    Checkouts
	// Adder adds a worktree by path, before its first run.
	Adder Adder
	// Home is the user's home folder, for paths that start with ~.
	Home    string
	Events  *checkout.Bus
	Repos   Repos
	Reports Reports
	// Diagrams keeps projects' architecture diagrams.
	Diagrams Diagrams
	// Deliveries is the merge manager.
	Deliveries Deliveries
	// Questions answers questions through ask and setup agents.
	Questions Questions
	// Skills installs the connector skill from the web UI.
	Skills Skills
	// SignIns keeps the agents' Claude setup token.
	SignIns *agent.SignInService
	// Setup guesses, checks and writes a worktree's settings.
	Setup Setup
	// Environ is the environment a settings check runs its tests with.
	Environ []string
	// Environment is the machine's state for the web UI's banner.
	Environment Environment
	// Shutdown asks the runtime to stop after its current runs.
	Shutdown func()
	// Web is the built UI; without index.html a build hint is shown.
	Web fs.FS
	// Done closes when the runtime stops, ending event streams.
	Done <-chan struct{}
	// Heartbeat is how often idle event streams send a comment.
	Heartbeat time.Duration
	// Docker finds the Docker engine; an error means none is usable.
	Docker DockerFinder
	// Reveal shows a folder in the system's file manager.
	Reveal func(ctx context.Context, dir string) error
	// Now is the clock for sign-in codes; nil means time.Now.
	Now func() time.Time
	// Settings reads config.json and the local values, which the API
	// lists by name only.
	Settings Settings
	// Updates checks for and installs newer published builds.
	Updates Updates
	// Releaser removes worktrees' workspace volumes on request.
	Releaser Releaser
	// Lists drafts, checks, keeps and saves projects' service lists.
	Lists Lists
	// LocalValues sets and removes repositories' local values for
	// `redpact env`.
	LocalValues LocalValues
	// Explorer keeps `redpact explore` sessions.
	Explorer Explorer
	// Services lists worktrees' running session services for
	// `redpact status`.
	Services SessionServices
	// Worktrees reads worktrees' settings and roots for `redpact status`,
	// `redpact result`, `redpact test` and `redpact project diagram`.
	Worktrees Worktrees
}

// Settings is the data folder's machine settings and local values;
// store.Store is one.
type Settings interface {
	Local() (config.Local, error)
	LoadEnv(repoID string) (map[string]string, error)
}

// DockerFinder finds the Docker engine; *docker.Finder is one.
type DockerFinder interface {
	Host(ctx context.Context) (docker.Host, error)
}

// DockerHost is the Docker engine the runtime uses and where published
// container ports are reached.
type DockerHost struct {
	Source   string `json:"source"`
	Addr     string `json:"addr"`
	PortHost string `json:"portHost"`
}

type handler struct {
	Config
	hosts          []string
	browserSession string

	mu sync.Mutex
	// codes are unused sign-in codes and when they expire.
	codes map[string]time.Time
}

// New returns the handler for a runtime listening on 127.0.0.1:port.
func New(cfg Config, port int) http.Handler {
	if cfg.Heartbeat <= 0 {
		cfg.Heartbeat = 15 * time.Second
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	h := &handler{
		Config:         cfg,
		browserSession: rand.Text(),
		hosts:          []string{fmt.Sprintf("127.0.0.1:%d", port), fmt.Sprintf("localhost:%d", port)},
		codes:          map[string]time.Time{},
	}

	api := http.NewServeMux()
	api.HandleFunc("GET /api/health", h.health)
	api.HandleFunc("POST /api/shutdown", h.shutdown)
	api.HandleFunc("GET /api/update", h.updateView)
	api.HandleFunc("POST /api/update", h.applyUpdate)
	api.HandleFunc("POST /api/sign-in-codes", h.signInCode)
	api.HandleFunc("POST /api/runs", h.createRun)
	api.HandleFunc("POST /api/test-plans", h.planTests)
	api.HandleFunc("GET /api/runs/{id}", h.getRun)
	api.HandleFunc("GET /api/runs/{id}/answer", h.runAnswer)
	api.HandleFunc("GET /api/runs/{id}/logs/{test}", h.getLog)
	api.HandleFunc("GET /api/checkouts", h.listCheckouts)
	api.HandleFunc("POST /api/checkouts", h.addCheckout)
	api.HandleFunc("GET /api/checkouts/{id}", h.getCheckout)
	api.HandleFunc("DELETE /api/checkouts/{id}", h.removeCheckout)
	api.HandleFunc("POST /api/checkouts/{id}/runs", h.retest)
	api.HandleFunc("GET /api/checkouts/{id}/changes", h.checkoutChanges)
	api.HandleFunc("GET /api/checkouts/{id}/tree", h.checkoutTree)
	api.HandleFunc("GET /api/checkouts/{id}/files", h.checkoutFile)
	api.HandleFunc("POST /api/checkouts/{id}/reveal", h.reveal)
	api.HandleFunc("GET /api/repos", h.listRepos)
	api.HandleFunc("GET /api/repos/{repo}/graph", h.repoGraph)
	api.HandleFunc("GET /api/repos/{repo}/work", h.work)
	api.HandleFunc("GET /api/repos/{repo}/tests", h.repoTests)
	api.HandleFunc("GET /api/repos/{repo}/local-values", h.localValues)
	api.HandleFunc("GET /api/machine", h.machineSettings)
	api.HandleFunc("GET /api/repos/{repo}/commits/{sha}/changes", h.commitChanges)
	api.HandleFunc("GET /api/repos/{repo}/commits/{sha}/tree", h.commitTree)
	api.HandleFunc("GET /api/repos/{repo}/commits/{sha}/files", h.commitFile)
	api.HandleFunc("POST /api/checkouts/{id}/delivery", h.requestDelivery)
	api.HandleFunc("GET /api/checkouts/{id}/delivery/options", h.deliveryOptions)
	api.HandleFunc("POST /api/checkouts/{id}/fix", h.fixDelivery)
	api.HandleFunc("POST /api/checkouts/{id}/questions", h.askQuestion)
	api.HandleFunc("POST /api/checkouts/{id}/setup-questions", h.askSetup)
	api.HandleFunc("POST /api/checkouts/{id}/setup/check", h.checkSetup)
	api.HandleFunc("POST /api/checkouts/{id}/setup/apply", h.applySetup)
	api.HandleFunc("POST /api/setup/scan", h.scanSetupIn)
	api.HandleFunc("POST /api/setup/check", h.checkSetupIn)
	api.HandleFunc("POST /api/setup/apply", h.applySetupIn)
	api.HandleFunc("POST /api/project-lists/scan", h.scanLists)
	api.HandleFunc("POST /api/project-lists/check", h.checkList)
	api.HandleFunc("POST /api/project-lists/apply", h.applyList)
	api.HandleFunc("POST /api/project-lists/save", h.saveList)
	api.HandleFunc("GET /api/agents", h.listAgents)
	api.HandleFunc("GET /api/agents/limits", h.agentLimits)
	api.HandleFunc("GET /api/agents/sign-in", h.signInState)
	api.HandleFunc("PUT /api/agents/sign-in/token", h.storeToken)
	api.HandleFunc("DELETE /api/agents/sign-in/token", h.clearToken)
	api.HandleFunc("GET /api/agents/sign-in/check", h.signInCheck)
	api.HandleFunc("GET /api/agents/sign-in/login", h.loginState)
	api.HandleFunc("POST /api/agents/sign-in/login", h.startLogin)
	api.HandleFunc("DELETE /api/agents/sign-in/login", h.cancelLogin)
	api.HandleFunc("POST /api/agents/sign-in/login/code", h.submitCode)
	api.HandleFunc("GET /api/agents/{id}/output", h.agentOutput)
	api.HandleFunc("POST /api/agents/{id}/stop", h.stopAgent)
	api.HandleFunc("POST /api/reports", h.submitReport)
	api.HandleFunc("GET /api/reports/{id}", h.getReport)
	api.HandleFunc("POST /api/reports/{id}/change-requests", h.requestChanges)
	api.HandleFunc("GET /api/projects", h.listProjects)
	api.HandleFunc("GET /api/projects/{project}/stack", h.projectStack)
	api.HandleFunc("GET /api/projects/{project}/inbox", h.projectInbox)
	api.HandleFunc("GET /api/projects/{project}/diagram", h.getDiagram)
	api.HandleFunc("GET /api/projects/{project}/diagram/page", h.diagramPage)
	api.HandleFunc("POST /api/diagrams", h.submitDiagram)
	api.HandleFunc("GET /api/docker", h.docker)
	api.HandleFunc("GET /api/environment", h.environment)
	api.HandleFunc("GET /api/skills", h.listSkills)
	api.HandleFunc("POST /api/skills/install", h.installSkill)
	api.HandleFunc("POST /api/releases", h.release)
	api.HandleFunc("POST /api/local-values/list", h.listLocalValues)
	api.HandleFunc("POST /api/local-values/set", h.setLocalValue)
	api.HandleFunc("POST /api/local-values/unset", h.unsetLocalValue)
	api.HandleFunc("POST /api/status", h.status)
	api.HandleFunc("POST /api/results", h.result)
	api.HandleFunc("POST /api/explorations/state", h.explorationState)
	api.HandleFunc("POST /api/explorations/start", h.startExploration)
	api.HandleFunc("POST /api/explorations/requests", h.addExploredRequest)
	api.HandleFunc("POST /api/explorations/finish", h.finishExploration)
	api.HandleFunc("GET /api/events", h.events)
	api.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "no such endpoint")
	})

	mux := http.NewServeMux()
	mux.Handle("/api/", h.authorized(api))
	mux.HandleFunc("/", h.web)
	return h.localOnly(mux)
}

// localOnly rejects requests addressed to another host name, so a web page
// that rebinds its DNS name to 127.0.0.1 cannot reach the API.
func (h *handler) localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, host := range h.hosts {
			if r.Host == host {
				next.ServeHTTP(w, r)
				return
			}
		}
		writeError(w, http.StatusForbidden, "forbidden_host", "requests must be addressed to "+h.hosts[0])
	})
}

// authorized needs the token and refuses requests a page of another origin
// sent. SameSite=Strict already keeps the cookie off them; the Origin check
// also covers a request that carries the token some other way.
func (h *handler) authorized(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" && !h.ownOrigin(origin) {
			writeError(w, http.StatusForbidden, "forbidden_origin", "requests from other web pages are not accepted")
			return
		}
		if !h.validToken(requestToken(r)) && !h.browserSignedIn(r) {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing or wrong token; run `redpact open`")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// The local browser cookie is scoped to API calls made by the runtime UI.
func (h *handler) browserSignedIn(r *http.Request) bool {
	c, err := r.Cookie(browserCookieName)
	return err == nil && r.Header.Get("Sec-Fetch-Site") == "same-origin" &&
		subtle.ConstantTimeCompare([]byte(c.Value), []byte(h.browserSession)) == 1
}

func (h *handler) ownOrigin(origin string) bool {
	for _, host := range h.hosts {
		if origin == "http://"+host {
			return true
		}
	}
	return false
}

// signInCode gives `redpact open` a one-time code to put in the browser's
// URL, so the token itself never lands in browser history or process lists.
func (h *handler) signInCode(w http.ResponseWriter, r *http.Request) {
	if !h.validToken(requestToken(r)) {
		writeError(w, http.StatusUnauthorized, "unauthorized", "a runtime token is required to issue a sign-in code")
		return
	}
	secret := make([]byte, 16)
	if _, err := rand.Read(secret); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	code := hex.EncodeToString(secret)
	now := h.Now()
	expires := now.Add(signInCodeTTL)
	h.mu.Lock()
	for c, until := range h.codes {
		if now.After(until) {
			delete(h.codes, c)
		}
	}
	h.codes[code] = expires
	h.mu.Unlock()
	writeJSON(w, http.StatusCreated, map[string]any{"code": code, "expiresAt": expires.UTC()})
}

// useCode reports whether code is a live sign-in code, and spends it.
func (h *handler) useCode(code string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	until, ok := h.codes[code]
	delete(h.codes, code)
	return ok && !h.Now().After(until)
}

func requestToken(r *http.Request) string {
	if auth, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return auth
	}
	if c, err := r.Cookie(cookieName); err == nil {
		return c.Value
	}
	return ""
}

func (h *handler) validToken(t string) bool {
	return t != "" && subtle.ConstantTimeCompare([]byte(t), []byte(h.Token)) == 1
}

func (h *handler) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"version": h.Version})
}

func (h *handler) docker(w http.ResponseWriter, r *http.Request) {
	host, err := h.Docker.Host(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "docker_unavailable", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, DockerHost{Source: host.Source, Addr: host.Addr, PortHost: host.PortHost()})
}

// Environment checks the machine the way `redpact doctor` does, at most
// once in a while unless asked fresh.
type Environment interface {
	State(ctx context.Context, fresh bool) setup.Environment
}

func (h *handler) environment(w http.ResponseWriter, r *http.Request) {
	fresh, _ := strconv.ParseBool(r.URL.Query().Get("fresh"))
	writeJSON(w, http.StatusOK, h.Environment.State(r.Context(), fresh))
}

func (h *handler) shutdown(w http.ResponseWriter, r *http.Request) {
	h.Shutdown()
	writeJSON(w, http.StatusAccepted, struct{}{})
}

type createRunRequest struct {
	Dir   string   `json:"dir"`
	Names []string `json:"names"`
	// Scope is change or full; names, when given, win.
	Scope config.Scope `json:"scope"`
	Env   []string     `json:"env"`
}

func (h *handler) createRun(w http.ResponseWriter, r *http.Request) {
	var req createRunRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if !filepath.IsAbs(req.Dir) {
		writeError(w, http.StatusBadRequest, "invalid_request", "dir must be an absolute path")
		return
	}
	switch req.Scope {
	case "":
		// Clients from before scopes asked for the whole default list.
		req.Scope = config.Full
	case config.Change, config.Full:
	default:
		writeError(w, http.StatusBadRequest, "invalid_request", "scope must be change or full; pass names to run named tests")
		return
	}
	// The run belongs to the runtime, not to this request.
	run, err := h.Runs.Submit(context.WithoutCancel(r.Context()), runner.RecordRequest{Dir: req.Dir, Names: req.Names, Scope: req.Scope, Env: req.Env})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, run)
}

func (h *handler) getRun(w http.ResponseWriter, r *http.Request) {
	run, err := h.Runs.Run(r.PathValue("id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (h *handler) listCheckouts(w http.ResponseWriter, r *http.Request) {
	list := h.Checkouts.List()
	if list == nil {
		list = []evidence.Checkout{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *handler) getCheckout(w http.ResponseWriter, r *http.Request) {
	c, ok := h.Checkouts.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "unknown checkout")
		return
	}
	if h.Explorations != nil {
		sessions, err := h.Explorations(c.ID)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, struct {
			evidence.Checkout
			Explorations []evidence.Exploration `json:"explorations,omitempty"`
		}{c, sessions})
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (h *handler) retest(w http.ResponseWriter, r *http.Request) {
	run, err := h.Runs.Retest(context.WithoutCancel(r.Context()), r.PathValue("id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, run)
}

// reveal shows the checkout's worktree in the file manager of the machine
// the runtime runs on, which is the user's own.
func (h *handler) reveal(w http.ResponseWriter, r *http.Request) {
	c, ok := h.Checkouts.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "unknown checkout")
		return
	}
	if h.Reveal == nil {
		writeError(w, http.StatusNotImplemented, "not_supported", "this runtime cannot open folders")
		return
	}
	if err := h.Reveal(r.Context(), c.Path); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": c.Path})
}

// events streams server-sent events. A Last-Event-ID header (or the
// lastEventId query parameter) replays the kept events after that id;
// without it only new events are sent.
func (h *handler) events(w http.ResponseWriter, r *http.Request) {
	after, replay := 0, false
	last := r.Header.Get("Last-Event-ID")
	if last == "" {
		last = r.URL.Query().Get("lastEventId")
	}
	if last != "" {
		n, err := strconv.Atoi(last)
		if err != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "invalid_request", "Last-Event-ID must be a number")
			return
		}
		after, replay = n, true
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "internal", "streaming is not supported")
		return
	}
	backlog, live, cancel := h.Events.Subscribe(after, replay, r.URL.Query().Get("run"))
	defer cancel()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, ": connected\n\n")
	for _, e := range backlog {
		writeEvent(w, e)
	}
	flusher.Flush()

	ticker := time.NewTicker(h.Heartbeat)
	defer ticker.Stop()
	for {
		select {
		case e, ok := <-live:
			if !ok {
				// Dropped for falling behind; the client resumes.
				return
			}
			writeEvent(w, e)
			flusher.Flush()
		case <-ticker.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case <-r.Context().Done():
			return
		case <-h.Done:
			return
		}
	}
}

func writeEvent(w http.ResponseWriter, e checkout.Entry) {
	data, err := json.Marshal(e.Event)
	if err != nil {
		return
	}
	fmt.Fprintf(w, "id: %d\ndata: %s\n\n", e.ID, data)
}

// web serves the UI, falling back to index.html for client routes, and
// swaps a one-time ?code= for the cookie that holds the token.
func (h *handler) web(w http.ResponseWriter, r *http.Request) {
	if code := r.URL.Query().Get("code"); code != "" {
		if !h.useCode(code) {
			h.signInHelp(w)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     cookieName,
			Value:    h.Token,
			Path:     "/",
			MaxAge:   cookieMaxAge,
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
		})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.Web == nil {
		notBuilt(w)
		return
	}
	if _, err := fs.Stat(h.Web, "index.html"); err != nil {
		notBuilt(w)
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	if info, err := fs.Stat(h.Web, name); err != nil || info.IsDir() {
		name = "index.html"
	}
	if name == "index.html" && strings.Contains(r.Header.Get("Accept"), "text/html") {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodGet && r.Header.Get("Sec-Fetch-Mode") == "navigate" &&
			r.Header.Get("Sec-Fetch-Dest") == "document" && (r.Header.Get("Origin") == "" || h.ownOrigin(r.Header.Get("Origin"))) {
			http.SetCookie(w, &http.Cookie{
				Name: browserCookieName, Value: h.browserSession, Path: "/api/",
				HttpOnly: true, SameSite: http.SameSiteStrictMode,
			})
		} else if !h.validToken(requestToken(r)) {
			h.signInHelp(w)
			return
		}
	}
	// A work report runs its own scripts in a frame; frames
	// may hold only this origin's pages, so a report cannot send its frame,
	// and what it read, to another site.
	w.Header().Set("Content-Security-Policy", "frame-src 'self'; frame-ancestors 'self'")
	http.ServeFileFS(w, r, h.Web, name)
}

func (h *handler) signInHelp(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(http.StatusUnauthorized)
	if h.Web != nil {
		if page, err := fs.ReadFile(h.Web, "signin.html"); err == nil {
			_, _ = w.Write(page)
			return
		}
	}
	fmt.Fprint(w, "<p>Sign in from Terminal with <code>redpact open</code>.</p>")
}

func notBuilt(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, `<!doctype html><title>Redpact</title>
<p>The runtime is running, but this binary has no web UI. Builds from
<code>go install</code> leave it out.</p>
<p>Install a release binary, which includes it:<br>
<code>curl -fsSL https://raw.githubusercontent.com/wo658/redpact/main/install.sh | sh</code></p>
<p>Or, from a checkout, build it with <code>npm --prefix web run build</code> and then
<code>go build -tags webdist ./cmd/redpact</code>.</p>
`)
}

// writeAppError maps errors from the runtime to API errors.
func writeAppError(w http.ResponseWriter, err error) {
	var rerr *runner.Error
	switch {
	case errors.As(err, &rerr):
		writeError(w, http.StatusUnprocessableEntity, string(rerr.Code), rerr.Err.Error())
	case errors.Is(err, runner.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, runner.ErrClosed):
		writeError(w, http.StatusServiceUnavailable, "shutting_down", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}
