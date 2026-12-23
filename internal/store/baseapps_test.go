package store

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestBaseApps(t *testing.T) {
	b := BaseApps{Dir: filepath.Join(t.TempDir(), "state", "base-apps")}
	if got, err := b.Wanted(); err != nil || len(got) != 0 {
		t.Fatalf("before any: %v, %v", got, err)
	}
	for _, repo := range []string{"/src/web", "/src/api", "/src/web"} {
		if err := b.Want(repo); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := b.Wanted(); err != nil || !slices.Equal(got, []string{"/src/api", "/src/web"}) {
		t.Fatalf("after want: %v, %v", got, err)
	}
	if err := b.Unwant("/src/web"); err != nil {
		t.Fatal(err)
	}
	if err := b.Unwant("/src/web"); err != nil {
		t.Fatalf("unwanting twice: %v", err)
	}
	if got, _ := b.Wanted(); !slices.Equal(got, []string{"/src/api"}) {
		t.Fatalf("after unwant: %v", got)
	}
}

func TestBaseAppPorts(t *testing.T) {
	s := New(t.TempDir())
	p := s.BaseAppPorts()
	for name, read := range map[string]func() (map[string]int, error){"Saved": p.Saved, "Chosen": p.Chosen} {
		if got, err := read(); err != nil || len(got) != 0 {
			t.Fatalf("%s before any: %v, %v", name, got, err)
		}
	}
	for id, port := range map[string]int{"a1": 23501, "b2": 23502} {
		if err := p.Save(id, port); err != nil {
			t.Fatal(err)
		}
	}
	// A damaged file only loses its own port.
	if err := os.MkdirAll(p.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Dir, "c3"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := p.Saved(); err != nil || !maps.Equal(got, map[string]int{"a1": 23501, "b2": 23502}) {
		t.Fatalf("Saved = %v, %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(s.Dir, "config.json"), []byte(`{"baseApps": {"ports": {"/src/web": 4100}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := p.Chosen(); err != nil || !maps.Equal(got, map[string]int{"/src/web": 4100}) {
		t.Fatalf("Chosen = %v, %v", got, err)
	}
}
