package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// addedFile lists the worktrees added by path, so they show before their
// first run. Unlike state/, it is not rebuilt from runs.
const addedFile = "repositories.json"

type addedList struct {
	Paths []string `json:"paths"`
}

// LoadAdded returns the worktrees added by path, none when there is no
// list yet.
func (s Store) LoadAdded() ([]string, error) {
	data, err := os.ReadFile(filepath.Join(s.Dir, addedFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list addedList
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	return list.Paths, nil
}

// SaveAdded replaces the list of worktrees added by path.
func (s Store) SaveAdded(paths []string) error {
	data, err := json.MarshalIndent(addedList{Paths: paths}, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(filepath.Join(s.Dir, addedFile), append(data, '\n'), 0o600)
}
