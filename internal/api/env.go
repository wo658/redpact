package api

import (
	"context"
	"encoding/json"
	"fmt"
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
	Names(repoID string) ([]string, error)
}

// EnvOutput is the answer to listing, setting or removing local values.
// The runtime sends it and `redpact env` prints it as it is. It names
// values but never holds one.
type EnvOutput struct {
	OK    bool      `json:"ok"`
	Repo  string    `json:"repo,omitempty"`
	Names *[]string `json:"names,omitempty"`
	Error *Problem  `json:"error,omitempty"`
	// Hint says what the person does next, in a sentence: people run
	// these commands, never agents.
	Hint string `json:"hint,omitempty"`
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
var EnvCodes = []string{string(setup.VaultNoWorktree), string(runner.GitMissing), "not_found", string(setup.InvalidName), string(setup.EmptyValue), "internal"}

// envHelp says what to do about a refused local value. People run these
// commands, never agents, so no manual covers them.
var envHelp = []ErrorCode{
	{Code: string(setup.VaultNoWorktree), Do: "run redpact env inside the repository the values are for"},
	{Code: string(setup.InvalidName), Do: "use a name such as DATABASE_URL: letters, digits and _, not starting with a digit"},
	{Code: string(setup.EmptyValue), Do: "pass a non-empty value, or remove the name with `redpact env unset <name>`"},
}

var envRefusals = refusals{manual: envHelp, other: http.StatusBadRequest, codes: map[string]refusal{
	string(setup.VaultNoWorktree): {},
	string(runner.GitMissing):     {http.StatusServiceUnavailable},
	string(setup.InvalidName):     {},
	string(setup.EmptyValue):      {},
}}

func (h *handler) listLocalValues(w http.ResponseWriter, r *http.Request) {
	id, repo, ok := h.localValuesRepo(w, r)
	if !ok {
		return
	}
	names, err := h.LocalValues.Names(id)
	if err != nil {
		status, out := envRefusal(err, "")
		writeJSON(w, status, out)
		return
	}
	next := "Every test of this repository gets these values; set one with `redpact env set <name>`."
	if len(names) == 0 {
		next = "No local values yet. Set one with `redpact env set <name>`."
	}
	writeJSON(w, http.StatusOK, envDone(repo, names, next))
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
	h.answerNames(w, id, repo, req.Value, fmt.Sprintf("Every test of this repository gets %s from now on, with its value hidden in logs.", name))
}

func (h *handler) unsetLocalValue(w http.ResponseWriter, r *http.Request) {
	id, repo, ok := h.localValuesRepo(w, r)
	if !ok {
		return
	}
	name := r.PathValue("name")
	removed, err := h.LocalValues.Unset(id, name)
	if err != nil {
		status, out := envRefusal(err, "")
		writeJSON(w, status, out)
		return
	}
	next := fmt.Sprintf("Removed %s; tests no longer get it.", name)
	if !removed {
		next = fmt.Sprintf("%s was not set; nothing changed.", name)
	}
	h.answerNames(w, id, repo, "", next)
}

// answerNames answers a change with the names after it; secret is the
// value just set, kept out of the answer.
func (h *handler) answerNames(w http.ResponseWriter, id, repo, secret, next string) {
	names, err := h.LocalValues.Names(id)
	if err != nil {
		status, out := envRefusal(err, secret)
		writeJSON(w, status, out)
		return
	}
	writeJSON(w, http.StatusOK, envDone(repo, names, next))
}

// localValuesRepo answers the ID and main worktree of the request's
// repository. Only a repository the runtime knows a checkout of has
// values to change, so a mistyped ID is not kept as a new one.
func (h *handler) localValuesRepo(w http.ResponseWriter, r *http.Request) (string, string, bool) {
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
	writeJSON(w, http.StatusNotFound, EnvOutput{Error: &Problem{Code: "not_found", Message: "no repository " + id + " is known to this runtime"}, Hint: "Run redpact env inside a worktree of the repository."})
	return "", "", false
}

// envDone is the answer naming a repository's values, sorted.
func envDone(repo string, names []string, next string) EnvOutput {
	names = slices.Clone(names)
	if names == nil {
		names = []string{}
	}
	return EnvOutput{OK: true, Repo: repo, Names: &names, Hint: next}
}

// envRefusal is the answer to a request that could not be done. An error
// from below may quote the value being set, so secret is cut out of the
// message whatever it says.
func envRefusal(err error, secret string) (int, EnvOutput) {
	status, problem, _ := coded(envRefusals, err, func(e *setup.VaultError) (string, error) { return string(e.Code), e.Err })
	problem.Message = hide(problem.Message, secret)
	return status, EnvOutput{Error: problem, Hint: envRefusals.help(problem)}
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
		return "", EnvOutput{Error: refused, Hint: envRefusals.help(refused)}, err
	}
	return "/api/v1/repos/" + url.PathEscape(co.RepoID) + "/localValues", EnvOutput{}, nil
}
