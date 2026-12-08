package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLockWaitsForTheHolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "apps", "x.lock")
	unlock, err := FS{}.Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan struct{})
	go func() {
		second, err := FS{}.Lock(path)
		if err != nil {
			t.Error(err)
		} else {
			second()
		}
		close(got)
	}()
	select {
	case <-got:
		t.Fatal("a second holder got the lock")
	case <-time.After(100 * time.Millisecond):
	}
	unlock()
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("the lock was not released")
	}
}

func TestTryLockSkipsBusyWorkspace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workspace.lock")
	release, err := (FS{}).Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, locked, err := (FS{}).TryLock(path); err != nil || locked {
		t.Fatalf("busy lock = %t, %v", locked, err)
	}
	release()
	unlock, locked, err := (FS{}).TryLock(path)
	if err != nil || !locked {
		t.Fatalf("released lock = %t, %v", locked, err)
	}
	unlock()
}
