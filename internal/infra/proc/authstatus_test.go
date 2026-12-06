package proc

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func fakeClaude(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAuthStatus(t *testing.T) {
	tests := []struct {
		name    string
		script  string
		want    ClaudeLogin
		wantErr bool
	}{
		{"logged in", `echo '{"loggedIn": true, "authMethod": "claude.ai", "email": "a@b.c"}'`, ClaudeLogin{Installed: true, LoggedIn: true, Method: "claude.ai"}, false},
		{"logged out exits 1", `echo '{"loggedIn": false}'; exit 1`, ClaudeLogin{Installed: true}, false},
		{"not json", `echo 'unknown command'; exit 2`, ClaudeLogin{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := AuthStatus{Path: fakeClaude(t, tt.script)}.Login(context.Background())
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, want error %v", err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Fatalf("login = %+v, want %+v", got, tt.want)
			}
		})
	}
	got, err := AuthStatus{Path: filepath.Join(t.TempDir(), "missing")}.Login(context.Background())
	if err != nil || got.Installed {
		t.Fatalf("missing CLI = %+v, %v; want not installed and no error", got, err)
	}
}
