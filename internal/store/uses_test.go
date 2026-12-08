package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestUses(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state", "workspaces")
	now := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	u := Uses{Dir: dir, Now: func() time.Time { return now }}

	if _, ok, err := u.LastUsed("c1"); ok || err != nil {
		t.Fatalf("before any use: ok %v, err %v", ok, err)
	}
	if err := u.Touch("c1"); err != nil {
		t.Fatal(err)
	}
	if at, ok, err := u.LastUsed("c1"); !ok || err != nil || !at.Equal(now) {
		t.Fatalf("after a use: %v, %v, %v", at, ok, err)
	}
	now = now.Add(48 * time.Hour)
	if err := u.Touch("c1"); err != nil {
		t.Fatal(err)
	}
	if at, _, _ := u.LastUsed("c1"); !at.Equal(now) {
		t.Fatalf("a second use left %v, want %v", at, now)
	}
	if err := u.Forget("c1"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := u.LastUsed("c1"); ok || err != nil {
		t.Fatalf("after forget: ok %v, err %v", ok, err)
	}
	if err := u.Forget("c1"); err != nil {
		t.Fatalf("forgetting twice: %v", err)
	}
}

func TestUsesRejectsPathsInIDs(t *testing.T) {
	u := Uses{Dir: t.TempDir()}
	for _, id := range []string{"", "..", "a/b"} {
		if err := u.Touch(id); err == nil {
			t.Errorf("Touch(%q) took it", id)
		}
	}
}
