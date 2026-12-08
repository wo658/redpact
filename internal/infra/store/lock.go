package store

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// Lock waits for an exclusive lock on the file at path, creating it and its
// folder, and returns its release. The lock is held by the open file, so it
// also keeps other processes and other callers in this one out.
func (FS) Lock(path string) (func(), error) {
	unlock, _, err := lockFile(path, syscall.LOCK_EX)
	return unlock, err
}

// TryLock takes the same exclusive lock as Lock, without waiting for its holder.
func (FS) TryLock(path string) (func(), bool, error) {
	return lockFile(path, syscall.LOCK_EX|syscall.LOCK_NB)
}

func lockFile(path string, flags int) (func(), bool, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, false, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, false, err
	}
	if err := syscall.Flock(int(f.Fd()), flags); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, true, nil
}
