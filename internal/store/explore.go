package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/wo658/redpact/internal/evidence"
)

// Explorations returns a checkout's exploratory sessions, newest first; an
// empty list when there are none.
func (s Store) Explorations(id string) ([]evidence.Exploration, error) {
	path, err := s.explorationPath(id)
	if err != nil {
		return nil, err
	}
	sessions := []evidence.Exploration{}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return sessions, nil
	}
	if err != nil {
		return nil, err
	}
	err = json.Unmarshal(data, &sessions)
	return sessions, err
}

// SaveExplorations replaces a checkout's exploratory sessions.
func (s Store) SaveExplorations(id string, list []evidence.Exploration) error {
	path, err := s.explorationPath(id)
	if err != nil {
		return err
	}
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, data, 0o600)
}

// LockExplorations waits for the lock on a checkout's exploratory sessions,
// so two commands in one worktree do not drop each other's requests.
func (s Store) LockExplorations(id string) (func(), error) {
	path, err := s.explorationPath(id)
	if err != nil {
		return nil, err
	}
	return FS{}.Lock(path + ".lock")
}

func (s Store) explorationPath(id string) (string, error) {
	if !evidence.ValidCheckoutID(id) {
		return "", fmt.Errorf("invalid checkout ID %q", id)
	}
	return filepath.Join(s.Dir, "explorations", id+".json"), nil
}
