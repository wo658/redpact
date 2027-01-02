package proc

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

func fakeCLI(t *testing.T, name, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAuthStatus(t *testing.T) {
	tests := []struct {
		name    string
		harness evidence.Harness
		script  string
		want    CLILogin
		wantErr bool
	}{
		{"claude logged in", evidence.HarnessClaude, `echo '{"loggedIn": true, "authMethod": "claude.ai", "email": "a@b.c"}'`, CLILogin{Installed: true, LoggedIn: true, Method: "claude.ai"}, false},
		{"claude logged out exits 1", evidence.HarnessClaude, `echo '{"loggedIn": false}'; exit 1`, CLILogin{Installed: true}, false},
		{"claude not json", evidence.HarnessClaude, `echo 'unknown command'; exit 2`, CLILogin{}, true},
		{"codex logged in", evidence.HarnessCodex, `test "$1" = "login" && test "$2" = "status" || exit 2; echo 'Logged in using ChatGPT'`, CLILogin{Installed: true, LoggedIn: true, Method: "ChatGPT"}, false},
		{"codex logged out", evidence.HarnessCodex, `test "$1" = "login" && test "$2" = "status" || exit 2; echo 'Not logged in'; exit 1`, CLILogin{Installed: true}, false},
		{"codex unexpected exit", evidence.HarnessCodex, `echo 'boom' >&2; exit 2`, CLILogin{}, true},
		{"agy logged in", evidence.HarnessAntigravity, `test "$1" = "login" && test "$2" = "--status" || exit 2; echo 'Signed in'`, CLILogin{Installed: true, LoggedIn: true}, false},
		{"agy logged out", evidence.HarnessAntigravity, `test "$1" = "login" && test "$2" = "--status" || exit 2; echo 'Not signed in'; exit 1`, CLILogin{Installed: true}, false},
		{"agy unexpected exit", evidence.HarnessAntigravity, `echo 'boom' >&2; exit 2`, CLILogin{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := AuthStatus{Path: fakeCLI(t, string(tt.harness), tt.script)}.Login(context.Background(), tt.harness)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, want error %v", err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Fatalf("login = %+v, want %+v", got, tt.want)
			}
		})
	}
	got, err := AuthStatus{Path: filepath.Join(t.TempDir(), "missing")}.Login(context.Background(), evidence.HarnessClaude)
	if err != nil || got.Installed {
		t.Fatalf("missing CLI = %+v, %v; want not installed and no error", got, err)
	}
}
