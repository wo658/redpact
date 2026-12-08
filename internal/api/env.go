package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wo658/redpact/internal/setup"
)

// LocalValues keeps the local values of the repository that holds a
// folder; setup.VaultService is one.
type LocalValues interface {
	Set(ctx context.Context, dir, name, value string) (repo string, err error)
	Unset(ctx context.Context, dir, name string) (repo string, removed bool, err error)
	Names(ctx context.Context, dir string) (repo string, names []string, err error)
}

// EnvOutput is the answer to listing, setting or removing local values.
// The runtime sends it and `redpact env` prints it as it is
// (schema/env-output.schema.json). It names values but never holds one.
type EnvOutput struct {
	OK    bool      `json:"ok"`
	Repo  string    `json:"repo,omitempty"`
	Names *[]string `json:"names,omitempty"`
	Error *Problem  `json:"error,omitempty"`
	Next  string    `json:"next,omitempty"`
}

// EnvRequest names the folder whose repository's values to list, and the
// value to remove.
type EnvRequest struct {
	Dir  string `json:"dir"`
	Name string `json:"name,omitempty"`
}

// EnvSetRequest keeps a value for the repository holding Dir. Value
// crosses only the loopback, token-guarded API: the runtime stores it and
// leaves it out of every answer and log.
type EnvSetRequest struct {
	Dir   string `json:"dir"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

// EnvCodes are the error codes a local-value request answers with.
var EnvCodes = []string{string(setup.VaultNoWorktree), string(setup.InvalidName), string(setup.EmptyValue), "internal"}

var envNext = map[setup.VaultCode]string{
	setup.VaultNoWorktree: "Run redpact env inside the repository the values are for.",
	setup.InvalidName:     "Use a name such as DATABASE_URL: letters, digits and _, not starting with a digit.",
	setup.EmptyValue:      "Pass a non-empty value, or remove the name with `redpact env unset <name>`.",
}

func (h *handler) listLocalValues(w http.ResponseWriter, r *http.Request) {
	var req EnvRequest
	if !decode(w, r, &req) || !h.localValuesReady(w, req.Dir) {
		return
	}
	repo, names, err := h.LocalValues.Names(r.Context(), req.Dir)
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
	var req EnvSetRequest
	// A decoding error may quote the body, and so the value.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "the request must be a JSON object with dir, name and value")
		return
	}
	if !h.localValuesReady(w, req.Dir) {
		return
	}
	// Once stored, the value is kept whether or not the client waits.
	ctx := context.WithoutCancel(r.Context())
	if _, err := h.LocalValues.Set(ctx, req.Dir, req.Name, req.Value); err != nil {
		status, out := envRefusal(err, req.Value)
		writeJSON(w, status, out)
		return
	}
	h.answerNames(ctx, w, req.Dir, req.Value, fmt.Sprintf("Every test of this repository gets %s from now on, with its value hidden in logs.", req.Name))
}

func (h *handler) unsetLocalValue(w http.ResponseWriter, r *http.Request) {
	var req EnvRequest
	if !decode(w, r, &req) || !h.localValuesReady(w, req.Dir) {
		return
	}
	ctx := context.WithoutCancel(r.Context())
	_, removed, err := h.LocalValues.Unset(ctx, req.Dir, req.Name)
	if err != nil {
		status, out := envRefusal(err, "")
		writeJSON(w, status, out)
		return
	}
	next := fmt.Sprintf("Removed %s; tests no longer get it.", req.Name)
	if !removed {
		next = fmt.Sprintf("%s was not set; nothing changed.", req.Name)
	}
	h.answerNames(ctx, w, req.Dir, "", next)
}

// answerNames answers a change with the names after it; secret is the
// value just set, kept out of the answer.
func (h *handler) answerNames(ctx context.Context, w http.ResponseWriter, dir, secret, next string) {
	repo, names, err := h.LocalValues.Names(ctx, dir)
	if err != nil {
		status, out := envRefusal(err, secret)
		writeJSON(w, status, out)
		return
	}
	writeJSON(w, http.StatusOK, envDone(repo, names, next))
}

func (h *handler) localValuesReady(w http.ResponseWriter, dir string) bool {
	if !filepath.IsAbs(dir) {
		writeError(w, http.StatusBadRequest, "invalid_request", "dir must be an absolute path")
		return false
	}
	if h.LocalValues == nil {
		writeJSON(w, http.StatusServiceUnavailable, EnvOutput{Error: &Problem{Code: "internal", Message: "this runtime cannot keep local values"}})
		return false
	}
	return true
}

// envDone is the answer naming a repository's values, sorted.
func envDone(repo string, names []string, next string) EnvOutput {
	names = slices.Clone(names)
	if names == nil {
		names = []string{}
	}
	return EnvOutput{OK: true, Repo: repo, Names: &names, Next: next}
}

// envRefusal is the answer to a request that could not be done. An error
// from below may quote the value being set, so secret is cut out of the
// message whatever it says.
func envRefusal(err error, secret string) (int, EnvOutput) {
	var refused *setup.VaultError
	if !errors.As(err, &refused) {
		return http.StatusInternalServerError, EnvOutput{Error: &Problem{Code: "internal", Message: hide(err.Error(), secret)}}
	}
	return http.StatusBadRequest, EnvOutput{Error: &Problem{Code: string(refused.Code), Message: hide(refused.Err.Error(), secret)}, Next: envNext[refused.Code]}
}

// hide replaces secret in text.
func hide(text, secret string) string {
	if secret == "" {
		return text
	}
	return strings.ReplaceAll(text, secret, "[hidden]")
}

func envAnswered(out *EnvOutput) func() bool {
	return func() bool { return out.OK || out.Error != nil }
}

// LocalValueNames lists the names of the local values of the repository
// holding dir. A refusal is an answer, not an error: its Error says why;
// so for SetLocalValue and UnsetLocalValue.
func (c Client) LocalValueNames(ctx context.Context, dir string) (EnvOutput, error) {
	var out EnvOutput
	err := c.answer(ctx, http.MethodPost, "/api/local-values/list", EnvRequest{Dir: dir}, &out, envAnswered(&out))
	return out, err
}

// SetLocalValue keeps a value for the repository holding req.Dir. Neither
// the answer nor an error holds the value.
func (c Client) SetLocalValue(ctx context.Context, req EnvSetRequest) (EnvOutput, error) {
	var out EnvOutput
	err := c.answer(ctx, http.MethodPost, "/api/local-values/set", req, &out, envAnswered(&out))
	return out, err
}

// UnsetLocalValue removes a value from the repository holding dir.
func (c Client) UnsetLocalValue(ctx context.Context, dir, name string) (EnvOutput, error) {
	var out EnvOutput
	err := c.answer(ctx, http.MethodPost, "/api/local-values/unset", EnvRequest{Dir: dir, Name: name}, &out, envAnswered(&out))
	return out, err
}
