package proc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"time"
)

// authTimeout bounds `claude auth status`, which takes a few seconds.
const authTimeout = 20 * time.Second

// ClaudeLogin is what `claude auth status` says, without the account's
// email or organization.
type ClaudeLogin struct {
	Installed bool   `json:"installed"`
	LoggedIn  bool   `json:"loggedIn"`
	Method    string `json:"method,omitempty"`
}

// AuthStatus asks the Claude CLI whether it is logged in.
type AuthStatus struct {
	// Path is the CLI; "" finds claude on PATH.
	Path string
	// Env is the CLI's whole environment.
	Env []string
}

// Login runs `claude auth status`, which spends no usage. A CLI that is not
// there is reported as not installed rather than as an error.
func (a AuthStatus) Login(ctx context.Context) (ClaudeLogin, error) {
	path := a.Path
	if path == "" {
		found, err := exec.LookPath("claude")
		if err != nil {
			return ClaudeLogin{}, nil
		}
		path = found
	}
	ctx, cancel := context.WithTimeout(ctx, authTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "auth", "status", "--json")
	cmd.Env = a.Env
	// The CLI exits 1 when logged out but still prints its status.
	out, runErr := cmd.Output()
	if errors.Is(runErr, fs.ErrNotExist) {
		return ClaudeLogin{}, nil
	}
	var status struct {
		LoggedIn   *bool  `json:"loggedIn"`
		AuthMethod string `json:"authMethod"`
	}
	if err := json.Unmarshal(out, &status); err != nil || status.LoggedIn == nil {
		if runErr != nil {
			return ClaudeLogin{}, fmt.Errorf("claude auth status: %w", runErr)
		}
		return ClaudeLogin{}, errors.New("claude auth status printed no login state")
	}
	login := ClaudeLogin{Installed: true, LoggedIn: *status.LoggedIn}
	if login.LoggedIn {
		login.Method = status.AuthMethod
	}
	return login, nil
}
