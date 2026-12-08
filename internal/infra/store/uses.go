package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Uses keeps when each checkout's workspace volume was last used, as the
// modification time of an empty file per checkout in Dir
// (<data folder>/state/workspaces). The runner touches it at the start of
// every container run; the sweep reads it.
type Uses struct {
	Dir string
	// Now is the time a use is recorded at; nil means the clock.
	Now func() time.Time
}

// Touch records a use of the checkout's workspace volume now.
func (u Uses) Touch(checkout string) error {
	file, err := u.file(checkout)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(u.Dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	now := time.Now()
	if u.Now != nil {
		now = u.Now()
	}
	return os.Chtimes(file, now, now)
}

// LastUsed returns when the checkout's workspace volume was last used, and
// false when no use was recorded.
func (u Uses) LastUsed(checkout string) (time.Time, bool, error) {
	file, err := u.file(checkout)
	if err != nil {
		return time.Time{}, false, err
	}
	info, err := os.Stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return info.ModTime(), true, nil
}

// Forget drops the record, once the volume is gone.
func (u Uses) Forget(checkout string) error {
	file, err := u.file(checkout)
	if err != nil {
		return err
	}
	if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// file keeps a checkout ID from naming a path outside Dir.
func (u Uses) file(checkout string) (string, error) {
	if checkout == "" || checkout == "." || checkout == ".." || strings.ContainsAny(checkout, `/\`) {
		return "", fmt.Errorf("invalid checkout ID %q", checkout)
	}
	return filepath.Join(u.Dir, checkout), nil
}
