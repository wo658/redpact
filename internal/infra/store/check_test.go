package store

import (
	"errors"
	"io/fs"
	"testing"
)

func TestChecks(t *testing.T) {
	s := New(t.TempDir())
	if _, err := s.LoadCheck("/repo/a"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("LoadCheck before any save: err = %v, want %v", err, fs.ErrNotExist)
	}
	if err := s.SaveCheck("/repo/a", []byte(`{"a":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCheck("/repo/b", []byte(`{"b":1}`)); err != nil {
		t.Fatal(err)
	}
	for root, want := range map[string]string{"/repo/a": `{"a":1}`, "/repo/b": `{"b":1}`} {
		got, err := s.LoadCheck(root)
		if err != nil || string(got) != want {
			t.Errorf("LoadCheck(%q) = %q, %v; want %q", root, got, err, want)
		}
	}
}
