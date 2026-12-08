package agent

import "context"

// CLILogin is what the Claude CLI says of its own login.
type CLILogin struct {
	Installed bool   `json:"installed"`
	LoggedIn  bool   `json:"loggedIn"`
	Method    string `json:"method,omitempty"`
}

// Auth asks the Claude CLI whether it is logged in.
type Auth interface {
	CLILogin(ctx context.Context) (CLILogin, error)
}

// Check is whether the agents Redpact starts can sign in.
type Check struct {
	State
	CLI   CLILogin `json:"cli"`
	Ready bool     `json:"ready"`
	Error string   `json:"error,omitempty"`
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
	cli, err := s.Auth.CLILogin(ctx)
	if err != nil {
		out.Error = err.Error()
		return out, nil
	}
	out.CLI = cli
	out.Ready = cli.Installed && (state.TokenStored || cli.LoggedIn)
	return out, nil
}
