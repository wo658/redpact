package api

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/wo658/redpact/internal/runner"
	"github.com/wo658/redpact/internal/setup"
)

// LocalValues keeps each repository's local values by repository ID;
// setup.VaultService is one.
type LocalValues interface {
	Set(repoID, name, value string) error
	Unset(repoID, name string) (removed bool, err error)
	// Hints is the end of each value by its name, empty for a short one.
	Hints(repoID string) (map[string]string, error)
	Value(repoID, name string) (string, error)
}

// EnvOutput is what `redpact env` prints after listing, setting or removing
// local values. Agents may read it, so it names values and holds nothing of
// them: the hints the runtime sends with the names (LocalValueList) are for
// the web UI and dropped here.
type EnvOutput struct {
	OK    bool      `json:"ok"`
	Repo  string    `json:"repo,omitempty"`
	Names *[]string `json:"names,omitempty"`
	Error *Problem  `json:"error,omitempty"`
}

// EnvSetRequest is a value for the repository holding Dir. Only Value
// leaves the shell, in the body of a request to the loopback,
// token-guarded API: the runtime stores it and leaves it out of every
// answer and log.
type EnvSetRequest struct {
	Dir   string
	Name  string
	Value string
}

// EnvCodes are the error codes a local-value request answers with.
var EnvCodes = []string{string(setup.VaultNoWorktree), string(runner.GitMissing), string(setup.NoValue), string(setup.InvalidName), string(setup.EmptyValue), "internal"}

var envRefusals = refusals{other: http.StatusBadRequest, codes: map[string]refusal{
	string(setup.VaultNoWorktree): {},
	string(runner.GitMissing):     {http.StatusServiceUnavailable},
	string(setup.NoValue):         {http.StatusNotFound},
	string(setup.InvalidName):     {},
	string(setup.EmptyValue):      {},
}}

func (h *handler) listLocalValues(w http.ResponseWriter, r *http.Request) {
	id, repo, ok := h.localValuesRepo(w, r)
	if !ok {
		return
	}
	h.answerList(w, id, repo, "")
}

// getLocalValue answers with one value, for the person who asked the web
// UI to show or copy it. No other answer holds a value, and no client
// method asks for this one: the CLI prints where agents read.
func (h *handler) getLocalValue(w http.ResponseWriter, r *http.Request) {
	id, _, ok := h.localValuesRepo(w, r)
	if !ok {
		return
	}
	name := r.PathValue("name")
	value, err := h.LocalValues.Value(id, name)
	if err != nil {
		status, out := envRefusal(err, "")
		writeJSON(w, status, out)
		return
	}
	writeJSON(w, http.StatusOK, LocalValue{OK: true, Name: name, Value: value})
}

func (h *handler) setLocalValue(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Value string `json:"value"`
	}
	// A decoding error may quote the body, and so the value.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "the request must be a JSON object with value")
		return
	}
	id, repo, ok := h.localValuesRepo(w, r)
	if !ok {
		return
	}
	name := r.PathValue("name")
	if err := h.LocalValues.Set(id, name, req.Value); err != nil {
		status, out := envRefusal(err, req.Value)
		writeJSON(w, status, out)
		return
	}
	h.answerList(w, id, repo, req.Value)
}

func (h *handler) unsetLocalValue(w http.ResponseWriter, r *http.Request) {
	id, repo, ok := h.localValuesRepo(w, r)
	if !ok {
		return
	}
	name := r.PathValue("name")
	if _, err := h.LocalValues.Unset(id, name); err != nil {
		status, out := envRefusal(err, "")
		writeJSON(w, status, out)
		return
	}
	h.answerList(w, id, repo, "")
}

// answerList answers with the names and hints a repository has now; secret
// is a value just set, kept out of the answer.
func (h *handler) answerList(w http.ResponseWriter, id, repo, secret string) {
	hints, err := h.LocalValues.Hints(id)
	if err != nil {
		status, out := envRefusal(err, secret)
		writeJSON(w, status, out)
		return
	}
	names := slices.AppendSeq([]string{}, maps.Keys(hints))
	slices.Sort(names)
	writeJSON(w, http.StatusOK, LocalValueList{OK: true, Repo: repo, Names: names, Hints: hints})
}

// localValuesRepo answers the ID and main worktree of the request's
// repository. Only a repository the runtime knows a checkout of has
// values to change, so a mistyped ID is not kept as a new one. Every
// request about local values passes here, so none of their answers is
// cached.
func (h *handler) localValuesRepo(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	w.Header().Set("Cache-Control", "no-store")
	if h.LocalValues == nil {
		writeJSON(w, http.StatusServiceUnavailable, EnvOutput{Error: &Problem{Code: "internal", Message: "this runtime cannot keep local values"}})
		return "", "", false
	}
	id := r.PathValue("repo")
	for _, c := range h.Checkouts.List() {
		if c.Repo != "" && c.RepoID == id {
			return id, c.Repo, true
		}
	}
	writeJSON(w, http.StatusNotFound, EnvOutput{Error: &Problem{Code: "not_found", Message: "no repository " + id + " is known to this runtime"}})
	return "", "", false
}

// envRefusal is the answer to a request that could not be done. An error
// from below may quote the value being set, so secret is cut out of the
// message whatever it says.
func envRefusal(err error, secret string) (int, EnvOutput) {
	status, problem := coded(envRefusals, err, func(e *setup.VaultError) (string, error) { return string(e.Code), e.Err })
	problem.Message = hide(problem.Message, secret)
	return status, EnvOutput{Error: problem}
}

// hide replaces secret in text.
func hide(text, secret string) string {
	if secret == "" {
		return text
	}
	return strings.ReplaceAll(text, secret, "[hidden]")
}

// LocalValueNames lists the names of the local values of the repository
// holding dir. A refusal is an answer, not an error: its Error says why;
// so for SetLocalValue and UnsetLocalValue.
func (c Client) LocalValueNames(ctx context.Context, dir string) (EnvOutput, error) {
	path, out, err := c.localValuesPath(ctx, dir)
	if path == "" {
		return out, err
	}
	return ask[EnvOutput](ctx, c, http.MethodGet, path, nil)
}

// SetLocalValue keeps a value for the repository holding req.Dir. Neither
// the answer nor an error holds the value.
func (c Client) SetLocalValue(ctx context.Context, req EnvSetRequest) (EnvOutput, error) {
	// The name goes in the path, so a bad one is refused before the value
	// is sent anywhere.
	if err := setup.CheckName(req.Name); err != nil {
		_, out := envRefusal(err, "")
		return out, nil
	}
	path, out, err := c.localValuesPath(ctx, req.Dir)
	if path == "" {
		return out, err
	}
	body := struct {
		Value string `json:"value"`
	}{req.Value}
	return ask[EnvOutput](ctx, c, http.MethodPatch, path+"/"+url.PathEscape(req.Name), body)
}

// UnsetLocalValue removes a value from the repository holding dir.
func (c Client) UnsetLocalValue(ctx context.Context, dir, name string) (EnvOutput, error) {
	if err := setup.CheckName(name); err != nil {
		_, out := envRefusal(err, "")
		return out, nil
	}
	path, out, err := c.localValuesPath(ctx, dir)
	if path == "" {
		return out, err
	}
	return ask[EnvOutput](ctx, c, http.MethodDelete, path+"/"+url.PathEscape(name), nil)
}

// localValuesPath is the localValues collection of the repository holding
// dir; without one, out is the refusal to show, or err why not.
func (c Client) localValuesPath(ctx context.Context, dir string) (string, EnvOutput, error) {
	co, refused, err := c.checkoutOf(ctx, dir)
	if err != nil || refused != nil {
		return "", EnvOutput{Error: refused}, err
	}
	return "/api/v1/repos/" + url.PathEscape(co.RepoID) + "/localValues", EnvOutput{}, nil
}
