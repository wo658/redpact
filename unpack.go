package redpact

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
)

// Unpack writes the plugins into a folder of root named for their contents
// and returns that folder. A folder already there holds the same plugins, so
// it is left as it is; a build with other files gets a folder of its own,
// and agents of an older binary still running keep theirs.
func Unpack(root string) (string, error) {
	sum, err := digest()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, sum)
	if _, err := os.Stat(dir); err == nil {
		return dir, nil
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	// Written aside and renamed, so no agent ever loads half a plugin.
	tmp, err := os.MkdirTemp(root, ".unpack-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := os.CopyFS(tmp, Plugins); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dir); err != nil {
		// Another process unpacked the same plugins first.
		if _, statErr := os.Stat(dir); statErr == nil {
			return dir, nil
		}
		return "", err
	}
	return dir, nil
}

// digest names the plugins by their files' paths and contents.
func digest() (string, error) {
	h := sha256.New()
	err := fs.WalkDir(Plugins, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(Plugins, path)
		if err != nil {
			return err
		}
		h.Write([]byte(path))
		h.Write([]byte{0})
		h.Write(data)
		h.Write([]byte{0})
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil))[:12], nil
}
