package agent

import (
	"fmt"
	"sync"

	"github.com/wo658/redpact/internal/evidence"
)

// Secrets is config.json's secrets. Its errors never contain a value.
type Secrets interface {
	Secret(name string) (string, error)
	SetSecret(name, value string) error
}

// AgentConfig reads and changes agent.cli in config.json.
type AgentConfig interface {
	AgentCLI() (string, error)
	SetAgentCLI(cli string) error
}

// State is which CLI agents run on and how they sign in. It never holds the
// token.
type State struct {
	Harness     evidence.Harness `json:"harness"`
	Way         evidence.SignIn  `json:"way"`
	TokenStored bool             `json:"tokenStored"`
}

// SignInService reads and changes the active agent CLI and stored Claude
// setup token. Use it through a pointer.
type SignInService struct {
	Secrets Secrets
	// Agent reads and writes agent.cli in config.json; nil uses Claude.
	Agent AgentConfig
	// Terminal runs `claude setup-token` for a sign-in from the browser.
	Terminal Terminal
	// Auth asks the active CLI whether it is logged in; nil skips the question.
	Auth Auth

	// mu keeps two writes of config.json from losing each other's change.
	mu sync.Mutex

	// lmu guards run, the last sign-in from the browser.
	lmu sync.Mutex
	run *loginRun
}

// Harness returns the configured agent CLI, defaulting to Claude when unset
// or unreadable.
func (s *SignInService) Harness() evidence.Harness {
	h, err := s.harness()
	if err != nil {
		return evidence.HarnessClaude
	}
	return h
}

func (s *SignInService) harness() (evidence.Harness, error) {
	if s.Agent == nil {
		return evidence.HarnessClaude, nil
	}
	cli, err := s.Agent.AgentCLI()
	if err != nil {
		return "", err
	}
	if cli == "" {
		return evidence.HarnessClaude, nil
	}
	return evidence.Harness(cli), nil
}

// SetHarness stores h as agent.cli in config.json.
func (s *SignInService) SetHarness(h evidence.Harness) error {
	if !ValidHarness(h) {
		return fmt.Errorf("%w: harness %q", ErrUnsupported, h)
	}
	if s.Agent == nil {
		return fmt.Errorf("%w: agent selection is not configured", ErrUnsupported)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Agent.SetAgentCLI(string(h))
}

// State returns the active CLI and how agents sign in on it.
func (s *SignInService) State() (State, error) {
	h, err := s.harness()
	if err != nil {
		return State{}, err
	}
	token, err := s.Secrets.Secret(TokenVar)
	if err != nil {
		return State{}, err
	}
	return State{Harness: h, Way: SignInOf(h, token), TokenStored: token != ""}, nil
}

// StoreToken stores token after checking only its shape; nothing calls an
// API with it.
func (s *SignInService) StoreToken(token string) error {
	if err := CheckToken(token); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Secrets.SetSecret(TokenVar, token)
}

// ClearToken removes the stored token, so agents use the CLI's own login.
func (s *SignInService) ClearToken() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Secrets.SetSecret(TokenVar, "")
}

// Token returns the stored token for an agent start, read each time so a
// change applies to the next agent. A config.json that cannot be read
// gives "": the CLI then uses its own login, and State reports the error.
func (s *SignInService) Token() string {
	token, err := s.Secrets.Secret(TokenVar)
	if err != nil {
		return ""
	}
	return token
}
