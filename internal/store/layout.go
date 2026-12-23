package store

import (
	"errors"
	"path/filepath"

	"github.com/wo658/redpact/internal/evidence"
)

// Uses keeps when each checkout's workspace volume was last used. The
// runner touches it and the sweep reads it, so both must get it here.
func (s Store) Uses() Uses { return Uses{Dir: filepath.Join(s.Dir, "state", "workspaces")} }

// BaseDir holds the base worktrees failures are compared with. They are a
// cache: they can be made again.
func (s Store) BaseDir() string { return filepath.Join(s.Dir, "state", "base") }

// BaseApps keeps which repositories want their base branch app running.
func (s Store) BaseApps() BaseApps { return BaseApps{Dir: filepath.Join(s.Dir, "state", "base-apps")} }

// BaseAppPorts keeps the port each repository's base branch app is reached
// at. It is apart from BaseApps because a stopped app keeps its port.
func (s Store) BaseAppPorts() BaseAppPorts {
	return BaseAppPorts{Dir: filepath.Join(s.Dir, "state", "base-app-ports"), Local: s.Local}
}

// SnapshotDir holds the dependency snapshots containers start from.
func (s Store) SnapshotDir() string { return filepath.Join(s.Dir, "state", "snapshots") }

// AppsDir holds what the apps tests name in uses keep between runs.
func (s Store) AppsDir() string { return filepath.Join(s.Dir, "state", "apps") }

// MergeDir holds the merge worktrees beside the data folder, not in it: the
// merge agent works in them and may not read the data folder. It is
// absolute because the agent's sandbox names it; a data folder that cannot
// be made absolute is left as it is.
func (s Store) MergeDir() string {
	dir := s.Dir
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	return dir + "-merge"
}

// LockSession waits for the checkout's session lock: one run per checkout
// uses its workspace and snapshot builds at a time.
func (s Store) LockSession(checkout string) (func(), error) {
	path, err := s.sessionLock(checkout)
	if err != nil {
		return nil, err
	}
	return FS{}.Lock(path)
}

// TryLockSession takes the session lock only if no one holds it, so the
// sweep skips a checkout in use instead of waiting.
func (s Store) TryLockSession(checkout string) (func(), bool, error) {
	path, err := s.sessionLock(checkout)
	if err != nil {
		return nil, false, err
	}
	return FS{}.TryLock(path)
}

// sessionLock keeps an ID from naming a path outside the lock folder.
func (s Store) sessionLock(checkout string) (string, error) {
	if !evidence.ValidCheckoutID(checkout) {
		return "", errors.New("invalid checkout ID")
	}
	return filepath.Join(s.Dir, "state", "session-locks", checkout+".lock"), nil
}
