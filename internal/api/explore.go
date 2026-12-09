package api

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"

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

// ExploreRequest names the worktree's folder and what to do in it: Title
// starts a session, Request adds one and Result with Note finishes it.
type ExploreRequest struct {
	Dir     string             `json:"dir"`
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
	req, ok := h.exploreRequest(w, r)
	if !ok {
		return
	}
	active, err := h.Explorer.Active(r.Context(), req.Dir)
	status, out := exploreAnswer(err)
	if err == nil {
		out.Active = &active
	}
	writeJSON(w, status, out)
}

func (h *handler) startExploration(w http.ResponseWriter, r *http.Request) {
	req, ok := h.exploreRequest(w, r)
	if !ok {
		return
	}
	status, out := exploreAnswer(h.Explorer.Start(context.WithoutCancel(r.Context()), req.Dir, req.Title))
	writeJSON(w, status, out)
}

func (h *handler) addExploredRequest(w http.ResponseWriter, r *http.Request) {
	req, ok := h.exploreRequest(w, r)
	if !ok {
		return
	}
	if req.Request == nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "request is missing")
		return
	}
	status, out := exploreAnswer(h.Explorer.Add(context.WithoutCancel(r.Context()), req.Dir, *req.Request))
	writeJSON(w, status, out)
}

func (h *handler) finishExploration(w http.ResponseWriter, r *http.Request) {
	req, ok := h.exploreRequest(w, r)
	if !ok {
		return
	}
	status, out := exploreAnswer(h.Explorer.Finish(context.WithoutCancel(r.Context()), req.Dir, req.Result, req.Note))
	writeJSON(w, status, out)
}

func (h *handler) exploreRequest(w http.ResponseWriter, r *http.Request) (ExploreRequest, bool) {
	var req ExploreRequest
	if !decode(w, r, &req) {
		return req, false
	}
	if !filepath.IsAbs(req.Dir) {
		writeError(w, http.StatusBadRequest, "invalid_request", "dir must be an absolute path")
		return req, false
	}
	if h.Explorer == nil {
		writeJSON(w, http.StatusServiceUnavailable, ExploreOutput{Error: &Problem{Code: "internal", Message: "this runtime cannot keep explorations"}})
		return req, false
	}
	return req, true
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

func (c Client) explore(ctx context.Context, path string, req ExploreRequest) (ExploreOutput, error) {
	var out ExploreOutput
	err := c.answer(ctx, http.MethodPost, path, req, &out, exploreAnswered(&out))
	return out, err
}

// ExplorationState says whether the worktree holding dir has an open
// session. A refusal is an answer, not an error: its Error says why; so
// for the other exploration requests.
func (c Client) ExplorationState(ctx context.Context, dir string) (ExploreOutput, error) {
	return c.explore(ctx, "/api/agent/explorations/state", ExploreRequest{Dir: dir})
}

// StartExploration opens a session on the worktree holding dir.
func (c Client) StartExploration(ctx context.Context, dir, title string) (ExploreOutput, error) {
	return c.explore(ctx, "/api/agent/explorations/start", ExploreRequest{Dir: dir, Title: title})
}

// AddExploredRequest records a request already sent in the open session.
func (c Client) AddExploredRequest(ctx context.Context, dir string, entry evidence.Exchange) (ExploreOutput, error) {
	return c.explore(ctx, "/api/agent/explorations/requests", ExploreRequest{Dir: dir, Request: &entry})
}

// FinishExploration closes the open session with a result.
func (c Client) FinishExploration(ctx context.Context, dir, result, note string) (ExploreOutput, error) {
	return c.explore(ctx, "/api/agent/explorations/finish", ExploreRequest{Dir: dir, Result: result, Note: note})
}
