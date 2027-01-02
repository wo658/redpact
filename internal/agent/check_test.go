package agent

import (
	"context"
	"errors"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/proc"
)

type fakeAuth struct {
	login proc.CLILogin
	err   error
	got   evidence.Harness
}

func (f *fakeAuth) Login(_ context.Context, h evidence.Harness) (proc.CLILogin, error) {
	f.got = h
	return f.login, f.err
}

// Agents can start once the active CLI is installed and signed in.
func TestCheck(t *testing.T) {
	token := "sk-ant-oat01-" + "abcdefghijklmnopqrstuvwxyz0123456789"
	tests := []struct {
		name    string
		harness evidence.Harness
		stored  string
		auth    fakeAuth
		ready   bool
	}{
		{"nothing", evidence.HarnessClaude, "", fakeAuth{login: proc.CLILogin{Installed: true}}, false},
		{"cli logged in", evidence.HarnessClaude, "", fakeAuth{login: proc.CLILogin{Installed: true, LoggedIn: true, Method: "claude.ai"}}, true},
		{"token stored", evidence.HarnessClaude, token, fakeAuth{login: proc.CLILogin{Installed: true}}, true},
		{"no cli", evidence.HarnessClaude, token, fakeAuth{login: proc.CLILogin{}}, false},
		{"check fails", evidence.HarnessClaude, "", fakeAuth{err: errors.New("timed out")}, false},
		{"codex ignores claude token", evidence.HarnessCodex, token, fakeAuth{login: proc.CLILogin{Installed: true}}, false},
		{"codex logged in", evidence.HarnessCodex, "", fakeAuth{login: proc.CLILogin{Installed: true, LoggedIn: true, Method: "ChatGPT"}}, true},
		{"agy logged in", evidence.HarnessAntigravity, "", fakeAuth{login: proc.CLILogin{Installed: true, LoggedIn: true}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			auth := tt.auth
			s := &SignInService{
				Secrets: &fakeSecrets{values: map[string]string{TokenVar: tt.stored}},
				Agent:   &fakeAgentConfig{cli: string(tt.harness)},
				Auth:    &auth,
			}
			got, err := s.Check(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if auth.got != tt.harness {
				t.Fatalf("Auth.Login called with %s, want %s", auth.got, tt.harness)
			}
			if got.Ready != tt.ready || got.TokenStored != (tt.stored != "") || got.Harness != tt.harness {
				t.Fatalf("Check = %+v, want ready %v harness %s", got, tt.ready, tt.harness)
			}
			if tt.auth.err != nil && got.Error == "" {
				t.Fatal("a failed CLI check is not reported")
			}
		})
	}
}
