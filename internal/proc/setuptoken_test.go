package proc

import (
	"slices"
	"testing"
)

func TestSetupTokenEnvHasATerminalType(t *testing.T) {
	base := make([]string, 1, 2)
	base[0] = "HOME=/home/me"
	s := SetupToken{Env: base}
	if got, want := s.env(), []string{"HOME=/home/me", "TERM=xterm-256color"}; !slices.Equal(got, want) {
		t.Fatalf("env = %v, want %v", got, want)
	}
	// The caller's slice has room for one more; it must stay as it was.
	if got := base[:2][1]; got != "" {
		t.Fatalf("Env's spare capacity was written: %q", got)
	}
}
