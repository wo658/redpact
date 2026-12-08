package store

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTokenIsKept(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	first, err := s.Token(bytes.NewReader(bytes.Repeat([]byte{1}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 64 {
		t.Fatalf("token %q, want 64 hex characters", first)
	}
	again, err := s.Token(bytes.NewReader(bytes.Repeat([]byte{2}, 32)))
	if err != nil || again != first {
		t.Fatalf("second Token = %q, %v; want the stored %q", again, err, first)
	}
	info, err := os.Stat(filepath.Join(dir, "token"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("token file: %v, mode %v; want 0600", err, info.Mode().Perm())
	}
}

func TestTokenReplacesABrokenFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "token"), []byte("short\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := New(dir).Token(bytes.NewReader(bytes.Repeat([]byte{3}, 32)))
	if err != nil || got != strings.Repeat("03", 32) {
		t.Fatalf("Token = %q, %v; want a new token", got, err)
	}
}
