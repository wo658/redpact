package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// SaveList keeps a project's service list on this machine, in stacks/
// (decision 0019).
func (s Store) SaveList(name string, data []byte) error {
	if !validListName(name) {
		return fmt.Errorf("invalid project name %q", name)
	}
	return WriteFileAtomic(s.ListPath(name), data, 0o600)
}

// LoadList returns a project's list, or an error matching fs.ErrNotExist.
func (s Store) LoadList(name string) ([]byte, error) {
	if !validListName(name) {
		return nil, fmt.Errorf("invalid project name %q: %w", name, fs.ErrNotExist)
	}
	return os.ReadFile(s.ListPath(name))
}

// ListNames returns the names of the projects kept on this machine.
func (s Store) ListNames() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(s.Dir, "stacks"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		if ok && !e.IsDir() && validListName(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names, nil
}

// ListPath is where a project's list is kept.
func (s Store) ListPath(name string) string {
	return filepath.Join(s.Dir, "stacks", name+".json")
}

// SaveListCheck keeps the last `redpact project check` of a list. It is a
// cache: losing it only means checking again.
func (s Store) SaveListCheck(name string, data []byte) error {
	if !validListName(name) {
		return fmt.Errorf("invalid project name %q", name)
	}
	return WriteFileAtomic(s.listCheckPath(name), data, 0o600)
}

// LoadListCheck returns the last check of a list, or an error matching
// fs.ErrNotExist.
func (s Store) LoadListCheck(name string) ([]byte, error) {
	if !validListName(name) {
		return nil, fmt.Errorf("invalid project name %q: %w", name, fs.ErrNotExist)
	}
	return os.ReadFile(s.listCheckPath(name))
}

func (s Store) listCheckPath(name string) string {
	return filepath.Join(s.Dir, "state", "project", name+".json")
}

// validListName keeps the file inside the data folder: the name shape of
// decision 0019, which has no separators or dots.
func validListName(name string) bool {
	if name == "" {
		return false
	}
	for i, c := range name {
		ok := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || (i > 0 && (c == '-' || c == '_'))
		if !ok {
			return false
		}
	}
	return true
}
