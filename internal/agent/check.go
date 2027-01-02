package agent

import (
	"context"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/proc"
)

// Auth asks an agent CLI whether it is logged in.
type Auth interface {
	Login(ctx context.Context, h evidence.Harness) (proc.CLILogin, error)
}

// Check is whether the agents Redpact starts can sign in.
type Check struct {
	State `tstype:",extends"`
	CLI   proc.CLILogin `json:"cli"`
	Ready bool          `json:"ready"`
	Error string        `json:"error,omitempty"`
}

// Check tells whether agents can sign in: the active CLI must be installed,
// and either logged in itself or (on Claude) have a stored token. A CLI that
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
	cli, err := s.Auth.Login(ctx, state.Harness)
	if err != nil {
		out.Error = err.Error()
		return out, nil
	}
	out.CLI = cli
	out.Ready = cli.Installed && (cli.LoggedIn || (state.Harness == evidence.HarnessClaude && state.TokenStored))
	return out, nil
}
