package store

import (
	"errors"
	"io/fs"
	"os"
)

// FS is the local file system.
type FS struct{}

// Exists reports whether there is a file or folder at path.
func (FS) Exists(path string) (bool, error) {
	_, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// ReadFile returns the content of the file at path.
func (FS) ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}

// ReadScript reads path inside root, refusing a path or link that leads
// out of it, so a repository's seed script cannot read the machine.
func (FS) ReadScript(root, path string) ([]byte, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	return dir.ReadFile(path)
}

// WriteFile replaces a file of a worktree, creating missing parent folders,
// so that a reader never sees half a file.
func (FS) WriteFile(path string, data []byte) error {
	return writeAtomic(path, data, 0o755, 0o644)
}
