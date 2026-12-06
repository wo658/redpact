package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/wo658/redpact/internal/domain/environ"
	"github.com/wo658/redpact/internal/domain/ident"
)

// LoadEnv returns the local values of a repository (decision 0017), empty
// when it has none.
func (s Store) LoadEnv(repoID string) (map[string]string, error) {
	path, err := s.envPath(repoID)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var values map[string]string
	if err := json.Unmarshal(data, &values); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := checkEnv(values); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if values == nil {
		values = map[string]string{}
	}
	return values, nil
}

// SaveEnv replaces the local values of a repository. Only the user may read
// the file.
func (s Store) SaveEnv(repoID string, values map[string]string) error {
	path, err := s.envPath(repoID)
	if err != nil {
		return err
	}
	if err := checkEnv(values); err != nil {
		return err
	}
	if values == nil {
		values = map[string]string{}
	}
	data, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, append(data, '\n'), 0o600)
}

func checkEnv(values map[string]string) error {
	for name, value := range values {
		if !environ.ValidName(name) {
			return fmt.Errorf("name %q must match [A-Za-z_][A-Za-z0-9_]*", name)
		}
		if value == "" {
			return fmt.Errorf("%s is empty", name)
		}
	}
	return nil
}

// envPath keeps the file inside the data folder by accepting only IDs of
// the repository ID shape.
func (s Store) envPath(repoID string) (string, error) {
	if !ident.ValidCheckout(repoID) {
		return "", fmt.Errorf("invalid repository ID %q", repoID)
	}
	return filepath.Join(s.Dir, "projects", repoID, "env.json"), nil
}
