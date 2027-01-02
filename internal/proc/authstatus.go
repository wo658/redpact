package proc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/evidence"
)

// authTimeout bounds a CLI's auth status check, which takes a few seconds.
const authTimeout = 20 * time.Second

// CLILogin is what an agent CLI's auth status command says, without the
// account's email or organization.
type CLILogin struct {
	Installed bool   `json:"installed"`
	LoggedIn  bool   `json:"loggedIn"`
	Method    string `json:"method,omitempty"`
}

// AuthStatus asks an agent CLI whether it is logged in.
type AuthStatus struct {
	// Path overrides the CLI binary lookup for tests; "" finds h on PATH.
	Path string
	// Env is the CLI's whole environment.
	Env []string
}

// Login asks h whether it is logged in, spending no usage. A CLI that is not
// there is reported as not installed rather than as an error.
func (a AuthStatus) Login(ctx context.Context, h evidence.Harness) (CLILogin, error) {
	if h == "" {
		h = evidence.HarnessClaude
	}
	path := a.Path
	if path == "" {
		found, err := exec.LookPath(string(h))
		if err != nil {
			return CLILogin{}, nil
		}
		path = found
	}
	ctx, cancel := context.WithTimeout(ctx, authTimeout)
	defer cancel()
	switch h {
	case evidence.HarnessClaude:
		return a.claudeLogin(ctx, path)
	case evidence.HarnessCodex:
		return a.codexLogin(ctx, path)
	case evidence.HarnessAntigravity:
		return a.agyLogin(ctx, path)
	default:
		return CLILogin{}, fmt.Errorf("unsupported agent cli %q", h)
	}
}

func (a AuthStatus) claudeLogin(ctx context.Context, path string) (CLILogin, error) {
	cmd := exec.CommandContext(ctx, path, "auth", "status", "--json")
	cmd.Env = a.Env
	// The CLI exits 1 when logged out but still prints its status.
	out, runErr := cmd.Output()
	if errors.Is(runErr, fs.ErrNotExist) {
		return CLILogin{}, nil
	}
	var status struct {
		LoggedIn   *bool  `json:"loggedIn"`
		AuthMethod string `json:"authMethod"`
	}
	if err := json.Unmarshal(out, &status); err != nil || status.LoggedIn == nil {
		if runErr != nil {
			return CLILogin{}, fmt.Errorf("claude auth status: %w", runErr)
		}
		return CLILogin{}, errors.New("claude auth status printed no login state")
	}
	login := CLILogin{Installed: true, LoggedIn: *status.LoggedIn}
	if login.LoggedIn {
		login.Method = status.AuthMethod
	}
	return login, nil
}

func (a AuthStatus) codexLogin(ctx context.Context, path string) (CLILogin, error) {
	cmd := exec.CommandContext(ctx, path, "login", "status")
	cmd.Env = a.Env
	out, runErr := cmd.Output()
	if errors.Is(runErr, fs.ErrNotExist) {
		return CLILogin{}, nil
	}
	if runErr == nil {
		login := CLILogin{Installed: true, LoggedIn: true}
		if after, ok := strings.CutPrefix(strings.TrimSpace(string(out)), "Logged in using "); ok {
			// Keep only the method name (e.g. "ChatGPT"), never trailing details.
			if fields := strings.Fields(after); len(fields) > 0 {
				login.Method = fields[0]
			}
		}
		return login, nil
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) && exitErr.ExitCode() == 1 {
		return CLILogin{Installed: true, LoggedIn: false}, nil
	}
	return CLILogin{}, fmt.Errorf("codex login status: %w", runErr)
}

func (a AuthStatus) agyLogin(ctx context.Context, path string) (CLILogin, error) {
	cmd := exec.CommandContext(ctx, path, "login", "--status")
	cmd.Env = a.Env
	_, runErr := cmd.Output()
	if errors.Is(runErr, fs.ErrNotExist) {
		return CLILogin{}, nil
	}
	if runErr == nil {
		return CLILogin{Installed: true, LoggedIn: true}, nil
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) && exitErr.ExitCode() == 1 {
		return CLILogin{Installed: true, LoggedIn: false}, nil
	}
	return CLILogin{}, fmt.Errorf("agy login --status: %w", runErr)
}
