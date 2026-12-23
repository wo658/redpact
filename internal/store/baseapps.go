package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
)

// BaseApps keeps which repositories want their base branch app running,
// as one file per repository in Dir (<data folder>/state/base-apps), named
// by its ID and holding its path, so a new runtime starts them again.
type BaseApps struct {
	Dir string
}

// Want records that the repository at repo wants its base app.
func (b BaseApps) Want(repo string) error {
	if err := os.MkdirAll(b.Dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(b.Dir, evidence.RepoID(repo)), []byte(repo), 0o644)
}

// Unwant forgets it.
func (b BaseApps) Unwant(repo string) error {
	err := os.Remove(filepath.Join(b.Dir, evidence.RepoID(repo)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// Wanted lists the repositories that want their base app, sorted.
func (b BaseApps) Wanted() ([]string, error) {
	entries, err := os.ReadDir(b.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var repos []string
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(b.Dir, e.Name()))
		if err != nil {
			return nil, err
		}
		repos = append(repos, string(data))
	}
	slices.Sort(repos)
	return repos, nil
}

// BaseAppPorts keeps the port each repository's base branch app is reached
// at, as one file per repository in Dir, named by its ID.
type BaseAppPorts struct {
	Dir string
	// Local reads config.json, whose ports win over the kept ones.
	Local func() (config.Local, error)
}

// Chosen returns the ports config.json sets, by repository path.
func (p BaseAppPorts) Chosen() (map[string]int, error) {
	local, err := p.Local()
	return local.BaseAppPorts, err
}

// Saved returns the kept ports, by repository ID. A file that holds no port
// is skipped: its repository gets a new one.
func (p BaseAppPorts) Saved() (map[string]int, error) {
	ports := map[string]int{}
	entries, err := os.ReadDir(p.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return ports, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(p.Dir, e.Name()))
		if err != nil {
			return nil, err
		}
		if port, err := strconv.Atoi(string(data)); err == nil && port > 0 && port <= 65535 {
			ports[e.Name()] = port
		}
	}
	return ports, nil
}

// Save keeps a repository's port.
func (p BaseAppPorts) Save(repoID string, port int) error {
	if err := os.MkdirAll(p.Dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(p.Dir, repoID), []byte(strconv.Itoa(port)), 0o644)
}
