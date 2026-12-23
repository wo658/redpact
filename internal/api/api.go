// Package api is the runtime's HTTP API, event stream and web UI, and the
// Client the CLI uses to find, start and talk to the per-user runtime.
package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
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

// cookieName holds the session token in the browser, and browserCookieName
// the session a plain visit to the page gets. Browsers share cookies across
// the ports of a host, so each name carries the runtime's port: a dev and a
// release runtime side by side would otherwise overwrite each other's.
const (
	cookieName        = "redpact_token"
	browserCookieName = "redpact_browser"
)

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
	// Skills says where the entry skill is installed, for the web UI.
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
	// Now is the clock for sign-in codes and the events handlers publish;
	// nil means time.Now.
	Now func() time.Time
	// Settings reads config.json, which the API lists naming its secrets
	// only.
	Settings Settings
	// Updates checks for and installs newer published builds.
	Updates Updates
	// Releaser removes worktrees' workspace volumes on request.
	Releaser Releaser
	// BaseApps keeps repositories' apps running at their base branch.
	BaseApps BaseApps
	// WorktreeApps runs worktrees' apps from their own files.
	WorktreeApps WorktreeApps
	// Lists drafts, checks, keeps and saves projects' service lists.
	Lists Lists
	// LocalValues lists, sets and removes repositories' local values for
	// `redpact env` and the web UI. Only the web UI reads a value, one at
	// a time.
	LocalValues LocalValues
	// Explorer keeps `redpact explore` sessions.
	Explorer Explorer
	// Services lists worktrees' session services for `redpact status` and
	// starts stopped ones for the web UI.
	Services SessionServices
	// Worktrees reads worktrees' settings and roots for `redpact status`,
	// `redpact result`, `redpact test` and `redpact project diagram`.
	Worktrees Worktrees
}

// Settings is the data folder's machine settings; store.Store is one.
type Settings interface {
	Local() (config.Local, error)
}

// DockerFinder finds the Docker engine; *docker.Finder is one.
type DockerFinder interface {
	Host(ctx context.Context) (docker.Host, error)
}

type handler struct {
	Config
	hosts          []string
	browserSession string
	tokenCookie    string
	browserCookie  string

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
		browserSession: browserSession(cfg.Token),
		tokenCookie:    fmt.Sprintf("%s_%d", cookieName, port),
		browserCookie:  fmt.Sprintf("%s_%d", browserCookieName, port),
		hosts:          []string{fmt.Sprintf("127.0.0.1:%d", port), fmt.Sprintf("localhost:%d", port)},
		codes:          map[string]time.Time{},
	}

	// Routes follow Google's API design guide. Every path starts with
	// /api/v1. Collections are plural lowerCamelCase and use the standard
	// methods: List GET coll, Get GET coll/{id}, Create POST coll, Update
	// PATCH coll/{id}, Delete DELETE coll/{id}. Anything else is a custom
	// method, POST resource:verb (GET for one that only reads); resource
	// serves those on a wildcard segment, which ServeMux cannot match with a
	// suffix. /api/v1/agent/ only labels what the agent working in a
	// worktree asks; it grants nothing of its own. Old paths have no
	// aliases and fall through to the catch-all's 404.
	api := http.NewServeMux()
	api.HandleFunc("GET /api/v1/runtime", h.health)
	api.HandleFunc("POST /api/v1/runtime:shutdown", h.shutdown)
	api.HandleFunc("GET /api/v1/runtime/update", h.updateView)
	api.HandleFunc("POST /api/v1/runtime:update", h.applyUpdate)
	api.HandleFunc("POST /api/v1/runtime/update:check", h.checkUpdate)
	api.HandleFunc("POST /api/v1/signInCodes", h.signInCode)
	api.HandleFunc("GET /api/v1/machineSettings", h.machineSettings)
	api.HandleFunc("GET /api/v1/environment", h.environment)
	api.HandleFunc("GET /api/v1/schemas", h.listSchemas)
	api.HandleFunc("GET /api/v1/schemas/{name}", h.getSchema)
	api.HandleFunc("GET /api/v1/events", h.events)

	api.HandleFunc("GET /api/v1/checkouts", h.listCheckouts)
	api.HandleFunc("POST /api/v1/checkouts", h.addCheckout)
	resource(api, "/api/v1/checkouts/{id}", map[string]http.HandlerFunc{
		"GET":                 h.getCheckout,
		"DELETE":              h.removeCheckout,
		"POST :retest":        h.retest,
		"POST :planTests":     h.planTests,
		"POST :reveal":        h.reveal,
		"POST :deliver":       h.requestDelivery,
		"POST :fix":           h.fixDelivery,
		"POST :checkSettings": h.checkSetup,
		"POST :applySettings": h.applySetup,
		"POST :release":       h.release,
	})
	api.HandleFunc("POST /api/v1/checkouts/{id}/runs", h.createRun)
	api.HandleFunc("GET /api/v1/checkouts/{id}/status", h.status)
	api.HandleFunc("POST /api/v1/checkouts/{id}/services:start", h.startServices)
	api.HandleFunc("GET /api/v1/checkouts/{id}/app", h.worktreeApp(WorktreeApps.Get))
	api.HandleFunc("POST /api/v1/checkouts/{id}/app:start", h.worktreeApp(WorktreeApps.Start))
	api.HandleFunc("POST /api/v1/checkouts/{id}/app:stop", h.worktreeApp(WorktreeApps.Stop))
	api.HandleFunc("GET /api/v1/checkouts/{id}/changes", h.checkoutChanges)
	api.HandleFunc("GET /api/v1/checkouts/{id}/tree", h.checkoutTree)
	api.HandleFunc("GET /api/v1/checkouts/{id}/files/{path...}", h.checkoutFile)
	api.HandleFunc("GET /api/v1/checkouts/{id}/deliveryOptions", h.deliveryOptions)
	api.HandleFunc("POST /api/v1/checkouts/{id}/questions", h.askQuestion)
	api.HandleFunc("POST /api/v1/checkouts/{id}/setupQuestions", h.askSetup)

	api.HandleFunc("GET /api/v1/repos", h.listRepos)
	api.HandleFunc("GET /api/v1/repos/{repo}/graph", h.repoGraph)
	api.HandleFunc("GET /api/v1/repos/{repo}/work", h.work)
	api.HandleFunc("GET /api/v1/repos/{repo}/tests", h.repoTests)
	api.HandleFunc("GET /api/v1/repos/{repo}/base", h.repoBase)
	api.HandleFunc("POST /api/v1/repos/{repo}/base", h.setRepoBase)
	api.HandleFunc("DELETE /api/v1/repos/{repo}/base", h.clearRepoBase)
	api.HandleFunc("GET /api/v1/repos/{repo}/localValues", h.listLocalValues)
	api.HandleFunc("GET /api/v1/repos/{repo}/baseApp", h.getBaseApp)
	api.HandleFunc("POST /api/v1/repos/{repo}/baseApp:start", h.startBaseApp)
	api.HandleFunc("POST /api/v1/repos/{repo}/baseApp:stop", h.stopBaseApp)
	api.HandleFunc("GET /api/v1/repos/{repo}/localValues/{name}", h.getLocalValue)
	// PATCH creates a value that is missing, so a name is set in one call.
	api.HandleFunc("PATCH /api/v1/repos/{repo}/localValues/{name}", h.setLocalValue)
	api.HandleFunc("DELETE /api/v1/repos/{repo}/localValues/{name}", h.unsetLocalValue)
	api.HandleFunc("GET /api/v1/repos/{repo}/commits/{sha}/changes", h.commitChanges)
	api.HandleFunc("GET /api/v1/repos/{repo}/commits/{sha}/resolution", h.commitResolution)
	api.HandleFunc("GET /api/v1/repos/{repo}/commits/{sha}/tree", h.commitTree)
	api.HandleFunc("GET /api/v1/repos/{repo}/commits/{sha}/files/{path...}", h.commitFile)
	api.HandleFunc("GET /api/v1/repos/{repo}/images/{blob}", h.repoImage)

	api.HandleFunc("GET /api/v1/runs/{id}", h.getRun)
	api.HandleFunc("GET /api/v1/runs/{id}/testOutput", h.runAnswer)
	api.HandleFunc("GET /api/v1/runs/{id}/logs/{test}", h.getLog)
	api.HandleFunc("GET /api/v1/reports/{id}", h.getReport)
	api.HandleFunc("POST /api/v1/reports/{id}/changeRequests", h.requestChanges)

	api.HandleFunc("GET /api/v1/projects", h.listProjects)
	api.HandleFunc("GET /api/v1/projects/{project}/stack", h.projectStack)
	api.HandleFunc("GET /api/v1/projects/{project}/inbox", h.projectInbox)
	api.HandleFunc("GET /api/v1/projects/{project}/diagram", h.getDiagram)
	api.HandleFunc("GET /api/v1/projects/{project}/diagram:render", h.diagramPage)
	api.HandleFunc("POST /api/v1/projectLists:scan", h.scanLists)
	api.HandleFunc("POST /api/v1/projectLists:check", h.checkList)
	api.HandleFunc("POST /api/v1/projectLists:apply", h.applyList)
	api.HandleFunc("POST /api/v1/projectLists:save", h.saveList)

	api.HandleFunc("GET /api/v1/agents", h.listAgents)
	api.HandleFunc("GET /api/v1/agents/{id}/output", h.agentOutput)
	resource(api, "/api/v1/agents/{id}", map[string]http.HandlerFunc{"POST :stop": h.stopAgent})
	api.HandleFunc("GET /api/v1/agentLimits", h.agentLimits)
	api.HandleFunc("GET /api/v1/agentSignIn", h.signInState)
	api.HandleFunc("GET /api/v1/agentSignIn:check", h.signInCheck)
	api.HandleFunc("PUT /api/v1/agentSignIn/token", h.storeToken)
	api.HandleFunc("DELETE /api/v1/agentSignIn/token", h.clearToken)
	api.HandleFunc("GET /api/v1/agentSignIn/login", h.loginState)
	api.HandleFunc("POST /api/v1/agentSignIn/login", h.startLogin)
	api.HandleFunc("DELETE /api/v1/agentSignIn/login", h.cancelLogin)
	api.HandleFunc("POST /api/v1/agentSignIn/login:submitCode", h.submitCode)
	api.HandleFunc("GET /api/v1/skills", h.listSkills)

	resource(api, "/api/v1/agent/checkouts/{id}", map[string]http.HandlerFunc{
		"POST :submitReport":  h.result,
		"POST :uploadDiagram": h.submitDiagram,
	})
	api.HandleFunc("GET /api/v1/agent/checkouts/{id}/exploration", h.explorationState)
	api.HandleFunc("POST /api/v1/agent/checkouts/{id}/exploration:start", h.startExploration)
	api.HandleFunc("POST /api/v1/agent/checkouts/{id}/exploration:addRequest", h.addExploredRequest)
	api.HandleFunc("POST /api/v1/agent/checkouts/{id}/exploration:finish", h.finishExploration)
	api.HandleFunc("/api/", noSuchEndpoint)

	mux := http.NewServeMux()
	mux.Handle("/api/", h.authorized(api))
	mux.HandleFunc("/", h.web)
	return h.localOnly(mux)
}

// browserSession derives the browser's session from the runtime token, which
// stays the same across restarts, so a tab left open keeps working after the
// runtime restarts. The token itself never reaches the browser this way.
func browserSession(token string) string {
	if token == "" {
		return rand.Text()
	}
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte("redpact browser session"))
	return hex.EncodeToString(mac.Sum(nil))
}

// noSuchEndpoint is the router's own answer for a path or method it does
// not serve.
func noSuchEndpoint(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, "not_found", "no such endpoint")
}

// resource serves the methods of one resource on a pattern that ends in a
// wildcard. Keys are a standard method ("GET", "DELETE") or a custom one
// ("POST :verb"), whose verb follows the segment's last colon; the handler
// reads the wildcard without it. Every other method or verb answers as the
// catch-all does, so a custom method never reaches Get by accident.
func resource(mux *http.ServeMux, pattern string, methods map[string]http.HandlerFunc) {
	name := strings.TrimSuffix(pattern[strings.LastIndex(pattern, "{")+1:], "}")
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		key := r.Method
		if id, verb, ok := cutVerb(r.PathValue(name)); ok {
			key += " :" + verb
			r.SetPathValue(name, id)
		}
		handle, ok := methods[key]
		if !ok {
			noSuchEndpoint(w, r)
			return
		}
		handle(w, r)
	})
}

// cutVerb splits a segment at its last colon; ids may hold colons, verbs
// never do.
func cutVerb(segment string) (id, verb string, ok bool) {
	i := strings.LastIndex(segment, ":")
	if i < 0 {
		return segment, "", false
	}
	return segment[:i], segment[i+1:], true
}

// checkoutAt is the checkout the path names, or false once the answer
// says it is unknown.
func (h *handler) checkoutAt(w http.ResponseWriter, r *http.Request) (evidence.Checkout, bool) {
	c, ok := h.Checkouts.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "unknown checkout")
	}
	return c, ok
}

// decodeAt reads the request body into v and finds the checkout the path
// names, answering when either fails.
func (h *handler) decodeAt(w http.ResponseWriter, r *http.Request, v any) (evidence.Checkout, bool) {
	if !decode(w, r, v) {
		return evidence.Checkout{}, false
	}
	return h.checkoutAt(w, r)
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
		if !h.validToken(h.requestToken(r)) && !h.browserSignedIn(r) {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing or wrong token; run `redpact open`")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// The local browser cookie is scoped to API calls made by the runtime UI.
func (h *handler) browserSignedIn(r *http.Request) bool {
	c, err := r.Cookie(h.browserCookie)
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
	if !h.validToken(h.requestToken(r)) {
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

func (h *handler) requestToken(r *http.Request) string {
	if auth, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return auth
	}
	if c, err := r.Cookie(h.tokenCookie); err == nil {
		return c.Value
	}
	return ""
}

func (h *handler) validToken(t string) bool {
	return t != "" && subtle.ConstantTimeCompare([]byte(t), []byte(h.Token)) == 1
}

func (h *handler) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, Health{Version: h.Version})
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
	c, ok := h.checkoutAt(w, r)
	if !ok {
		return
	}
	if h.Explorations != nil {
		sessions, err := h.Explorations(c.ID)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, CheckoutView{Checkout: c, Explorations: sessions})
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// reveal shows the checkout's worktree in the file manager of the machine
// the runtime runs on, which is the user's own.
func (h *handler) reveal(w http.ResponseWriter, r *http.Request) {
	c, ok := h.checkoutAt(w, r)
	if !ok {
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
	// A replaced runtime is back within a second; browsers wait three by default.
	fmt.Fprint(w, "retry: 500\n: connected\n\n")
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
			Name:     h.tokenCookie,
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
				Name: h.browserCookie, Value: h.browserSession, Path: "/api/",
				HttpOnly: true, SameSite: http.SameSiteStrictMode,
			})
		} else if !h.validToken(h.requestToken(r)) {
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
	writeJSON(w, status, ErrorBody{Error: Problem{Code: code, Message: message}})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}
