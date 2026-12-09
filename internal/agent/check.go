package agent

import (
	"context"

	"github.com/wo658/redpact/internal/proc"
)

// Auth asks the Claude CLI whether it is logged in.
type Auth interface {
	Login(ctx context.Context) (proc.ClaudeLogin, error)
}

// Check is whether the agents Redpact starts can sign in.
type Check struct {
	State `tstype:",extends"`
	CLI   proc.ClaudeLogin `json:"cli"`
	Ready bool             `json:"ready"`
	Error string           `json:"error,omitempty"`
}

// Check tells whether agents can sign in: the CLI must be installed, and
// either a token is stored or the CLI is logged in itself. A CLI that
// cannot be asked is reported in Error, not as a failure of the check.
func (s *SignInService) Check(ctx context.Context) (Check, error) {
	state, err := s.State()
	if err != nil {
		return Check{}, err
	}
	out := Check{State: state}
	if s.Auth == nil {
		return out, nil
	}
	cli, err := s.Auth.Login(ctx)
	if err != nil {
		out.Error = err.Error()
		return out, nil
	}
	out.CLI = cli
	out.Ready = cli.Installed && (state.TokenStored || cli.LoggedIn)
	return out, nil
}
