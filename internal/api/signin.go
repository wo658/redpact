package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/evidence"
)

// maxTokenBody bounds a token request; a setup token is far shorter.
const maxTokenBody = 64 << 10

func (h *handler) signInState(w http.ResponseWriter, r *http.Request) {
	h.writeSignIn(w, nil, "")
}

// storeToken stores a setup token in config.json. It is never logged and
// never repeated: not in the answer, an error or an event.
func (h *handler) storeToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	// The decoder's own message could quote part of the body.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTokenBody)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", `send {"token": "<the token from claude setup-token>"}`)
		return
	}
	h.writeSignIn(w, h.SignIns.StoreToken(req.Token), req.Token)
}

func (h *handler) clearToken(w http.ResponseWriter, r *http.Request) {
	h.writeSignIn(w, h.SignIns.ClearToken(), "")
}

// setHarness sets which coding agent CLI Redpact starts on this machine.
func (h *handler) setHarness(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Harness evidence.Harness `json:"harness"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTokenBody)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", `send {"harness": "claude" | "codex" | "agy"}`)
		return
	}
	err := h.SignIns.SetHarness(req.Harness)
	if errors.Is(err, agent.ErrUnsupported) {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	h.writeSignIn(w, err, "")
}

// writeSignIn answers with the sign-in state after a change, or with the
// change's error. secret, when set, is scrubbed from the error as a last
// guard; the services already leave it out.
func (h *handler) writeSignIn(w http.ResponseWriter, err error, secret string) {
	if err == nil {
		var state agent.State
		state, err = h.SignIns.State()
		if err == nil {
			writeJSON(w, http.StatusOK, state)
			return
		}
	}
	msg := err.Error()
	if secret != "" {
		msg = strings.ReplaceAll(msg, secret, "[token]")
	}
	if errors.Is(err, agent.ErrInvalid) {
		writeError(w, http.StatusBadRequest, "invalid_token", msg)
		return
	}
	writeError(w, http.StatusInternalServerError, "config_error", msg)
}

func (h *handler) loginState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.SignIns.Login())
}

// startLogin runs `claude setup-token`; the web UI follows it with
// loginState until it shows the sign-in URL.
func (h *handler) startLogin(w http.ResponseWriter, r *http.Request) {
	l, err := h.SignIns.StartLogin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "login_unavailable", err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, l)
}

// submitCode types the code from the sign-in page into the CLI. The code is
// never logged or repeated.
func (h *handler) submitCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTokenBody)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", `send {"code": "<the code from the sign-in page>"}`)
		return
	}
	l, err := h.SignIns.SubmitCode(req.Code)
	switch {
	case errors.Is(err, agent.ErrNoLogin):
		writeError(w, http.StatusConflict, "no_login", err.Error())
	case errors.Is(err, agent.ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid_code", err.Error())
	case err != nil:
		writeError(w, http.StatusInternalServerError, "login_failed", err.Error())
	default:
		writeJSON(w, http.StatusOK, l)
	}
}

func (h *handler) cancelLogin(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.SignIns.CancelLogin())
}

func (h *handler) agentLimits(w http.ResponseWriter, r *http.Request) {
	harness := evidence.HarnessClaude
	if h.SignIns != nil {
		harness = h.SignIns.Harness()
	}
	view := LimitsView{
		Harness:              harness,
		TimeoutMinutes:       int(agent.DefaultTimeout.Minutes()),
		Unreadable:           agent.Unreadable(),
		DataFolderUnreadable: true,
	}
	for _, role := range agent.Roles {
		view.Roles = append(view.Roles, agent.LimitsFor(harness, role))
	}
	writeJSON(w, http.StatusOK, view)
}
