package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/runner"
)

// Explorer keeps the exploratory sessions of the worktree that holds a
// folder; runner.Explorer is one. The runtime only keeps the record: the
// CLI sends the requests it records.
type Explorer interface {
	Active(ctx context.Context, dir string) (bool, error)
	Start(ctx context.Context, dir, title string) error
	Add(ctx context.Context, dir string, entry evidence.Exchange) error
	Finish(ctx context.Context, dir, result, note string) error
}

// ExploreOutput is the answer to an exploration request. `redpact explore`
// prints the response it explored, not this; a refusal's message is what
// it writes to stderr.
type ExploreOutput struct {
	OK bool `json:"ok"`
	// Active says whether the worktree has an open session; only a state
	// request answers it.
	Active *bool    `json:"active,omitempty"`
	Error  *Problem `json:"error,omitempty"`
}

// ExploreRequest says what to do in the worktree holding Dir: Title starts
// a session, Request adds one and Result with Note finishes it.
type ExploreRequest struct {
	// Dir finds the checkout, which the route names; it is not sent.
	Dir     string             `json:"-"`
	Title   string             `json:"title,omitempty"`
	Request *evidence.Exchange `json:"request,omitempty"`
	Result  string             `json:"result,omitempty"`
	Note    string             `json:"note,omitempty"`
}

var exploreStatus = map[runner.ExploreCode]int{
	runner.ExploreActive:    http.StatusConflict,
	runner.ExploreNotActive: http.StatusConflict,
}

func (h *handler) explorationState(w http.ResponseWriter, r *http.Request) {
	dir, ok := h.exploredDir(w, r)
	if !ok {
		return
	}
	active, err := h.Explorer.Active(r.Context(), dir)
	status, out := exploreAnswer(err)
	if err == nil {
		out.Active = &active
	}
	writeJSON(w, status, out)
}

func (h *handler) startExploration(w http.ResponseWriter, r *http.Request) {
	req, dir, ok := h.exploreRequest(w, r)
	if !ok {
		return
	}
	status, out := exploreAnswer(h.Explorer.Start(context.WithoutCancel(r.Context()), dir, req.Title))
	writeJSON(w, status, out)
}

func (h *handler) addExploredRequest(w http.ResponseWriter, r *http.Request) {
	req, dir, ok := h.exploreRequest(w, r)
	if !ok {
		return
	}
	if req.Request == nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "request is missing")
		return
	}
	status, out := exploreAnswer(h.Explorer.Add(context.WithoutCancel(r.Context()), dir, *req.Request))
	writeJSON(w, status, out)
}

func (h *handler) finishExploration(w http.ResponseWriter, r *http.Request) {
	req, dir, ok := h.exploreRequest(w, r)
	if !ok {
		return
	}
	status, out := exploreAnswer(h.Explorer.Finish(context.WithoutCancel(r.Context()), dir, req.Result, req.Note))
	writeJSON(w, status, out)
}

// exploreRequest decodes what to do and finds the checkout's folder.
func (h *handler) exploreRequest(w http.ResponseWriter, r *http.Request) (ExploreRequest, string, bool) {
	var req ExploreRequest
	if !decode(w, r, &req) {
		return req, "", false
	}
	dir, ok := h.exploredDir(w, r)
	return req, dir, ok
}

// exploredDir is the folder of the checkout the path names, when this
// runtime keeps explorations.
func (h *handler) exploredDir(w http.ResponseWriter, r *http.Request) (string, bool) {
	c, ok := h.checkoutAt(w, r)
	if !ok {
		return "", false
	}
	if h.Explorer == nil {
		writeJSON(w, http.StatusServiceUnavailable, ExploreOutput{Error: &Problem{Code: "internal", Message: "this runtime cannot keep explorations"}})
		return "", false
	}
	return c.Path, true
}

// exploreAnswer turns an exploration request's error into its HTTP status
// and answer.
func exploreAnswer(err error) (int, ExploreOutput) {
	if err == nil {
		return http.StatusOK, ExploreOutput{OK: true}
	}
	var refused *runner.ExploreError
	if !errors.As(err, &refused) {
		return http.StatusInternalServerError, ExploreOutput{Error: &Problem{Code: "internal", Message: err.Error()}}
	}
	status, ok := exploreStatus[refused.Code]
	if !ok {
		status = http.StatusBadRequest
	}
	return status, ExploreOutput{Error: &Problem{Code: string(refused.Code), Message: refused.Error()}}
}

func exploreAnswered(out *ExploreOutput) func() bool {
	return func() bool { return out.OK || out.Error != nil }
}

// explore asks the exploration of the checkout holding req.Dir; method is
// GET for its state, which sends no body, and POST with a verb otherwise.
func (c Client) explore(ctx context.Context, method, verb string, req ExploreRequest) (ExploreOutput, error) {
	co, problem, err := c.checkoutOf(ctx, req.Dir)
	if err != nil {
		return ExploreOutput{}, err
	}
	if problem != nil {
		return ExploreOutput{Error: problem}, nil
	}
	path := "/api/v1/agent/checkouts/" + url.PathEscape(co.ID) + "/exploration" + verb
	var body any
	if method != http.MethodGet {
		body = req
	}
	var out ExploreOutput
	err = c.answer(ctx, method, path, body, &out, exploreAnswered(&out))
	return out, err
}

// ExplorationState says whether the worktree holding dir has an open
// session. A refusal is an answer, not an error: its Error says why; so
// for the other exploration requests.
func (c Client) ExplorationState(ctx context.Context, dir string) (ExploreOutput, error) {
	return c.explore(ctx, http.MethodGet, "", ExploreRequest{Dir: dir})
}

// StartExploration opens a session on the worktree holding dir.
func (c Client) StartExploration(ctx context.Context, dir, title string) (ExploreOutput, error) {
	return c.explore(ctx, http.MethodPost, ":start", ExploreRequest{Dir: dir, Title: title})
}

// AddExploredRequest records a request already sent in the open session.
func (c Client) AddExploredRequest(ctx context.Context, dir string, entry evidence.Exchange) (ExploreOutput, error) {
	return c.explore(ctx, http.MethodPost, ":addRequest", ExploreRequest{Dir: dir, Request: &entry})
}

// FinishExploration closes the open session with a result.
func (c Client) FinishExploration(ctx context.Context, dir, result, note string) (ExploreOutput, error) {
	return c.explore(ctx, http.MethodPost, ":finish", ExploreRequest{Dir: dir, Result: result, Note: note})
}
