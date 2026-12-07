package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// UpdateChecks keeps the last look for a newer redpact build in
// update.json, so a runtime that restarts often still looks once a day.
type UpdateChecks struct {
	path string
}

// UpdateChecks returns the record of update checks in the data folder.
func (s Store) UpdateChecks() UpdateChecks {
	return UpdateChecks{path: filepath.Join(s.Dir, "update.json")}
}

type updateCheck struct {
	Latest string    `json:"latest"`
	At     time.Time `json:"at"`
}

// Load returns the newest build seen and when; nothing when there was no
// check yet or the record cannot be read.
func (u UpdateChecks) Load() (string, time.Time, error) {
	data, err := os.ReadFile(u.path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", time.Time{}, nil
	}
	if err != nil {
		return "", time.Time{}, err
	}
	var c updateCheck
	if json.Unmarshal(data, &c) != nil {
		return "", time.Time{}, nil
	}
	return c.Latest, c.At, nil
}

// Save records a check.
func (u UpdateChecks) Save(latest string, at time.Time) error {
	data, err := json.Marshal(updateCheck{Latest: latest, At: at})
	if err != nil {
		return err
	}
	return WriteFileAtomic(u.path, append(data, '\n'), 0o600)
}
