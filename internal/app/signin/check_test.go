package signin

import (
	"context"
	"errors"
	"testing"

	"github.com/wo658/redpact/internal/domain/agent"
)

type fakeAuth struct {
	login CLILogin
	err   error
}

func (f fakeAuth) CLILogin(context.Context) (CLILogin, error) { return f.login, f.err }

// Agents can start once either a token is stored or the CLI is logged in.
func TestCheck(t *testing.T) {
	token := "sk-ant-oat01-" + "abcdefghijklmnopqrstuvwxyz0123456789"
	tests := []struct {
		name   string
		stored string
		auth   fakeAuth
		ready  bool
	}{
		{"nothing", "", fakeAuth{login: CLILogin{Installed: true}}, false},
		{"cli logged in", "", fakeAuth{login: CLILogin{Installed: true, LoggedIn: true, Method: "claude.ai"}}, true},
		{"token stored", token, fakeAuth{login: CLILogin{Installed: true}}, true},
		{"no cli", token, fakeAuth{login: CLILogin{}}, false},
		{"check fails", "", fakeAuth{err: errors.New("timed out")}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Service{Secrets: &fakeSecrets{values: map[string]string{agent.TokenVar: tt.stored}}, Auth: tt.auth}
			got, err := s.Check(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if got.Ready != tt.ready || got.TokenStored != (tt.stored != "") {
				t.Fatalf("Check = %+v, want ready %v", got, tt.ready)
			}
			if tt.auth.err != nil && got.Error == "" {
				t.Fatal("a failed CLI check is not reported")
			}
		})
	}
}
