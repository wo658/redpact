// Package signin keeps how the agents Redpact starts sign in to Claude: the
// CLI's own login or a stored setup token.
package signin

import (
	"sync"

	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/evidence"
)

// ErrInvalid is a token whose shape is wrong.
var ErrInvalid = agent.ErrInvalid

// Secrets is config.json's secrets. Its errors never contain a value.
type Secrets interface {
	Secret(name string) (string, error)
	SetSecret(name, value string) error
}

// State is how agents sign in. It never holds the token.
type State struct {
	Way         evidence.SignIn `json:"way"`
	TokenStored bool            `json:"tokenStored"`
}

// Service reads and changes the stored token. Use it through a pointer.
type Service struct {
	Secrets Secrets
	// Terminal runs `claude setup-token` for a sign-in from the browser.
	Terminal Terminal
	// Auth asks the CLI whether it is logged in; nil skips the question.
	Auth Auth

	// mu keeps two writes of config.json from losing each other's change.
	mu sync.Mutex

	// lmu guards run, the last sign-in from the browser.
	lmu sync.Mutex
	run *loginRun
}

// State returns how agents sign in. They run on Claude only for now, so a
// stored token is what they use.
func (s *Service) State() (State, error) {
	token, err := s.Secrets.Secret(agent.TokenVar)
	if err != nil {
		return State{}, err
	}
	return State{Way: agent.SignInOf(evidence.Claude, token), TokenStored: token != ""}, nil
}

// StoreToken stores token after checking only its shape; nothing calls an
// API with it.
func (s *Service) StoreToken(token string) error {
	if err := agent.CheckToken(token); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Secrets.SetSecret(agent.TokenVar, token)
}

// ClearToken removes the stored token, so agents use the CLI's own login.
func (s *Service) ClearToken() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Secrets.SetSecret(agent.TokenVar, "")
}

// Token returns the stored token for an agent start, read each time so a
// change applies to the next agent. A config.json that cannot be read
// gives "": the CLI then uses its own login, and State reports the error.
func (s *Service) Token() string {
	token, err := s.Secrets.Secret(agent.TokenVar)
	if err != nil {
		return ""
	}
	return token
}
