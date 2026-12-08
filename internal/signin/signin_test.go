package signin

import (
	"errors"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/agent"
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

func TestState(t *testing.T) {
	tests := []struct {
		name   string
		stored map[string]string
		want   State
	}{
		{name: "nothing stored", stored: map[string]string{}, want: State{Way: evidence.SignInLogin}},
		{name: "another secret only", stored: map[string]string{"DB_PASSWORD": "p"}, want: State{Way: evidence.SignInLogin}},
		{name: "token stored", stored: map[string]string{agent.TokenVar: tok}, want: State{Way: evidence.SignInToken, TokenStored: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Service{Secrets: &fakeSecrets{values: tt.stored}}
			got, err := s.State()
			if err != nil || got != tt.want {
				t.Fatalf("State = %+v, %v; want %+v", got, err, tt.want)
			}
		})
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
			s := &Service{Secrets: secrets}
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
			if got := secrets.values[agent.TokenVar]; got != tt.want {
				t.Fatalf("stored %q, want %q", got, tt.want)
			}
			if got := s.Token(); got != tt.want {
				t.Fatalf("Token = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestClearToken(t *testing.T) {
	secrets := &fakeSecrets{values: map[string]string{agent.TokenVar: tok, "DB_PASSWORD": "p"}}
	s := &Service{Secrets: secrets}
	if err := s.ClearToken(); err != nil {
		t.Fatal(err)
	}
	if _, ok := secrets.values[agent.TokenVar]; ok {
		t.Fatal("the token is still stored")
	}
	if secrets.values["DB_PASSWORD"] != "p" {
		t.Fatal("another secret was removed")
	}
	if got, _ := s.State(); got != (State{Way: evidence.SignInLogin}) {
		t.Fatalf("State = %+v, want login", got)
	}
}

func TestTokenWhenConfigIsBroken(t *testing.T) {
	s := &Service{Secrets: &fakeSecrets{values: map[string]string{agent.TokenVar: tok}, err: errors.New("config.json: bad")}}
	if got := s.Token(); got != "" {
		t.Fatalf("Token = %q, want empty so the CLI uses its login", got)
	}
	if _, err := s.State(); err == nil {
		t.Fatal("State hid the broken config.json")
	}
}
