package store

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestAdded(t *testing.T) {
	s := New(t.TempDir())
	got, err := s.LoadAdded()
	if err != nil || len(got) != 0 {
		t.Fatalf("LoadAdded on a new home = %v, %v; want none", got, err)
	}
	if err := s.SaveAdded([]string{"/wt/a", "/wt/b"}); err != nil {
		t.Fatal(err)
	}
	got, err = s.LoadAdded()
	if err != nil || !slices.Equal(got, []string{"/wt/a", "/wt/b"}) {
		t.Fatalf("LoadAdded = %v, %v; want what was saved", got, err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "repositories.json")); err != nil {
		t.Fatalf("repositories.json: %v", err)
	}
}
