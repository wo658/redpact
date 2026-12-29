package store

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

func TestConditionsKeyIsKeptApartFromTheToken(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	random := bytes.NewReader(append(bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)...))
	if _, err := s.Token(random); err != nil {
		t.Fatal(err)
	}
	key := s.ConditionsKey(random)
	if !bytes.Equal(key, bytes.Repeat([]byte{2}, 32)) {
		t.Fatalf("ConditionsKey = %x, want one of its own", key)
	}
	if again := s.ConditionsKey(bytes.NewReader(nil)); !bytes.Equal(again, key) {
		t.Fatalf("second ConditionsKey = %x, want the stored one", again)
	}
	info, err := os.Stat(filepath.Join(dir, "state", "conditions-key"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("key file: %v, %v; want mode 0600", info, err)
	}
}

// A digest without a key would let anyone who reads a record check a guess.
func TestConditionsKeyThatCannotBeKept(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if key := New(file).ConditionsKey(bytes.NewReader(bytes.Repeat([]byte{1}, 64))); !bytes.Equal(key, bytes.Repeat([]byte{1}, 32)) {
		t.Fatalf("ConditionsKey = %x, want one for this process", key)
	}
}

// The runtime and a run without it can both make the first key; digests
// compare only when they end up with the same one.
func TestConditionsKeyIsOneForConcurrentCallers(t *testing.T) {
	for range 20 {
		s := New(t.TempDir())
		var wg sync.WaitGroup
		keys := make([][]byte, 8)
		for i := range keys {
			wg.Go(func() { keys[i] = s.ConditionsKey(bytes.NewReader(bytes.Repeat([]byte{byte(i)}, 64))) })
		}
		wg.Wait()
		for _, key := range keys {
			if !bytes.Equal(key, keys[0]) {
				t.Fatalf("keys %x and %x, want one", keys[0], key)
			}
		}
	}
}
