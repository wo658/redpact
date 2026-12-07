package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUpdateCheck(t *testing.T) {
	dir := t.TempDir()
	checks := New(dir).UpdateChecks()
	latest, at, err := checks.Load()
	if err != nil || latest != "" || !at.IsZero() {
		t.Fatalf("Load before any check = %q, %v, %v; want nothing", latest, at, err)
	}
	when := time.Date(2026, 12, 7, 23, 30, 0, 0, time.FixedZone("KST", 9*60*60))
	if err := checks.Save("main-bbb2222", when); err != nil {
		t.Fatal(err)
	}
	latest, at, err = New(dir).UpdateChecks().Load()
	if err != nil || latest != "main-bbb2222" || !at.Equal(when) {
		t.Fatalf("Load = %q, %v, %v; want main-bbb2222 at %v", latest, at, err, when)
	}
	if err := os.WriteFile(filepath.Join(dir, "update.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A broken record only means another check.
	if latest, at, err = checks.Load(); err != nil || latest != "" || !at.IsZero() {
		t.Fatalf("Load of a broken file = %q, %v, %v; want nothing", latest, at, err)
	}
}
