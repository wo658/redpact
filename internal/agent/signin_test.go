package agent

import (
	"errors"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

const tok = "sk-ant-oat01-secret-value"

// fakeSecrets is config.json's secrets in memory.
type fakeSecrets struct {
	values map[string]string
	err    error
}

func (f *fakeSecrets) Secret(name string) (string, error) {
	return f.values[name], f.err
}

func (f *fakeSecrets) SetSecret(name, value string) error {
	if f.err != nil {
		return f.err
	}
	if value == "" {
		delete(f.values, name)
		return nil
	}
	f.values[name] = value
	return nil
}

// fakeAgentConfig is config.json's agent.cli in memory.
type fakeAgentConfig struct {
	cli string
	err error
}

func (f *fakeAgentConfig) AgentCLI() (string, error) { return f.cli, f.err }

func (f *fakeAgentConfig) SetAgentCLI(cli string) error {
	if f.err != nil {
		return f.err
	}
	f.cli = cli
	return nil
}

func TestState(t *testing.T) {
	tests := []struct {
		name   string
		cli    string
		stored map[string]string
		want   State
	}{
		{name: "nothing stored", stored: map[string]string{}, want: State{Harness: evidence.HarnessClaude, Way: evidence.SignInLogin}},
		{name: "another secret only", stored: map[string]string{"DB_PASSWORD": "p"}, want: State{Harness: evidence.HarnessClaude, Way: evidence.SignInLogin}},
		{name: "token stored", stored: map[string]string{TokenVar: tok}, want: State{Harness: evidence.HarnessClaude, Way: evidence.SignInToken, TokenStored: true}},
		{name: "codex uses login even when claude token is stored", cli: "codex", stored: map[string]string{TokenVar: tok}, want: State{Harness: evidence.HarnessCodex, Way: evidence.SignInLogin, TokenStored: true}},
		{name: "agy uses login", cli: "agy", stored: map[string]string{}, want: State{Harness: evidence.HarnessAntigravity, Way: evidence.SignInLogin}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &SignInService{Secrets: &fakeSecrets{values: tt.stored}, Agent: &fakeAgentConfig{cli: tt.cli}}
			got, err := s.State()
			if err != nil || got != tt.want {
				t.Fatalf("State = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestSetHarness(t *testing.T) {
	cfg := &fakeAgentConfig{}
	s := &SignInService{Secrets: &fakeSecrets{values: map[string]string{}}, Agent: cfg}
	if err := s.SetHarness(evidence.HarnessAntigravity); err != nil {
		t.Fatal(err)
	}
	if got := s.Harness(); got != evidence.HarnessAntigravity {
		t.Fatalf("Harness = %s, want agy", got)
	}
	if err := s.SetHarness("aider"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("SetHarness(aider) = %v, want ErrUnsupported", err)
	}
}

func TestStoreToken(t *testing.T) {
	tests := []struct {
		name    string
		token   string
		want    string // stored afterwards
		invalid bool
	}{
		{name: "stores", token: tok, want: tok},
		{name: "empty", token: "", invalid: true},
		{name: "newline", token: tok + "\n", invalid: true},
		{name: "space", token: "sk-ant oat", invalid: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			secrets := &fakeSecrets{values: map[string]string{}}
			s := &SignInService{Secrets: secrets}
			err := s.StoreToken(tt.token)
			if tt.invalid {
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("StoreToken = %v, want ErrInvalid", err)
				}
				if tt.token != "" && strings.Contains(err.Error(), strings.TrimSpace(tt.token)) {
					t.Fatalf("error %q repeats the token", err)
				}
			}
			if !tt.invalid && err != nil {
				t.Fatal(err)
			}
			if got := secrets.values[TokenVar]; got != tt.want {
				t.Fatalf("stored %q, want %q", got, tt.want)
			}
			if got := s.Token(); got != tt.want {
				t.Fatalf("Token = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestClearToken(t *testing.T) {
	secrets := &fakeSecrets{values: map[string]string{TokenVar: tok, "DB_PASSWORD": "p"}}
	s := &SignInService{Secrets: secrets}
	if err := s.ClearToken(); err != nil {
		t.Fatal(err)
	}
	if _, ok := secrets.values[TokenVar]; ok {
		t.Fatal("the token is still stored")
	}
	if secrets.values["DB_PASSWORD"] != "p" {
		t.Fatal("another secret was removed")
	}
	if got, _ := s.State(); got != (State{Harness: evidence.HarnessClaude, Way: evidence.SignInLogin}) {
		t.Fatalf("State = %+v, want login", got)
	}
}

func TestTokenWhenConfigIsBroken(t *testing.T) {
	s := &SignInService{Secrets: &fakeSecrets{values: map[string]string{TokenVar: tok}, err: errors.New("config.json: bad")}}
	if got := s.Token(); got != "" {
		t.Fatalf("Token = %q, want empty so the CLI uses its login", got)
	}
	if _, err := s.State(); err == nil {
		t.Fatal("State hid the broken config.json")
	}
}
