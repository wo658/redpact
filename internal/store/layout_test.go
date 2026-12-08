package store

import (
	"path/filepath"
	"testing"
)

// The data folder's layout outlives any one binary: a runtime that moved a
// path would lose the volumes, snapshots and locks an older one kept.
func TestLayoutPaths(t *testing.T) {
	home := t.TempDir()
	s := New(home)
	tests := []struct {
		name string
		got  string
		want string
	}{
		{name: "workspace uses", got: s.Uses().Dir, want: filepath.Join(home, "state", "workspaces")},
		{name: "base worktrees", got: s.BaseDir(), want: filepath.Join(home, "state", "base")},
		{name: "snapshots", got: s.SnapshotDir(), want: filepath.Join(home, "state", "snapshots")},
		{name: "apps", got: s.AppsDir(), want: filepath.Join(home, "state", "apps")},
		{name: "merge worktrees beside the data folder", got: s.MergeDir(), want: home + "-merge"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %s, want %s", tt.got, tt.want)
			}
		})
	}
}

func TestMergeDirIsAbsolute(t *testing.T) {
	t.Chdir(t.TempDir())
	got := New("data").MergeDir()
	want, err := filepath.Abs("data-merge")
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("MergeDir = %s, want %s", got, want)
	}
}

func TestSessionLocks(t *testing.T) {
	const checkout = "0123456789ab"
	tests := []struct {
		name     string
		checkout string
		wantErr  bool
	}{
		{name: "a checkout ID", checkout: checkout},
		{name: "empty", checkout: "", wantErr: true},
		{name: "a path", checkout: "../../etc/x", wantErr: true},
		{name: "not hex", checkout: "0123456789xy", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := New(t.TempDir())
			unlock, err := s.LockSession(tt.checkout)
			if (err != nil) != tt.wantErr {
				t.Fatalf("LockSession error = %v, want error %v", err, tt.wantErr)
			}
			_, _, tryErr := s.TryLockSession(tt.checkout)
			if tt.wantErr {
				if tryErr == nil {
					t.Fatal("TryLockSession took a lock for an invalid ID")
				}
				return
			}
			defer unlock()
			path := filepath.Join(s.Dir, "state", "session-locks", tt.checkout+".lock")
			if _, held, err := (FS{}).TryLock(path); held || err != nil {
				t.Fatalf("the lock is not at %s: held %v, err %v", path, held, err)
			}
		})
	}
}

func TestTryLockSessionSkipsAHeldLock(t *testing.T) {
	s := New(t.TempDir())
	const checkout = "0123456789ab"
	unlock, err := s.LockSession(checkout)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.TryLockSession(checkout); ok || err != nil {
		t.Fatalf("while held: ok %v, err %v", ok, err)
	}
	unlock()
	release, ok, err := s.TryLockSession(checkout)
	if !ok || err != nil {
		t.Fatalf("after release: ok %v, err %v", ok, err)
	}
	release()
}
