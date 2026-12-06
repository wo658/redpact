package store

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
)

// SaveCheck keeps the last `redpact setup check` of a worktree, in
// state/setup/. It is a cache: losing it only means checking again.
func (s Store) SaveCheck(root string, data []byte) error {
	return WriteFileAtomic(s.checkPath(root), data, 0o600)
}

// LoadCheck returns the last check of a worktree, or an error matching
// fs.ErrNotExist when there is none.
func (s Store) LoadCheck(root string) ([]byte, error) {
	return os.ReadFile(s.checkPath(root))
}

// checkPath names the file after a hash of the worktree root, which is a
// path that may not fit in a file name.
func (s Store) checkPath(root string) string {
	sum := sha256.Sum256([]byte(root))
	return filepath.Join(s.Dir, "state", "setup", hex.EncodeToString(sum[:16])+".json")
}
