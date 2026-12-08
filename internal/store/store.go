// Package store keeps what Redpact writes on this machine: run records,
// logs and result copies in the data folder, and the files, locks, scans
// and use times it reads and writes in worktrees.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wo658/redpact/internal/evidence"
)

// Format is the run.json layout this version writes. Readers migrate older
// formats on load.
const Format = 1

// Home returns the data folder: $REDPACT_HOME, or ~/.redpact when unset.
func Home() (string, error) {
	if dir := os.Getenv("REDPACT_HOME"); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot find the data folder: %w", err)
	}
	return filepath.Join(home, ".redpact"), nil
}

// Store reads and writes the data folder at Dir.
type Store struct {
	Dir string
}

// New returns a store for the data folder dir.
func New(dir string) Store { return Store{Dir: dir} }

type record struct {
	Format int             `json:"format"`
	Run    json.RawMessage `json:"run"`
}

// SaveRun writes runs/<id>/run.json.
func (s Store) SaveRun(run evidence.Run) error {
	dir, err := s.runDir(run.ID)
	if err != nil {
		return err
	}
	data, err := json.Marshal(run)
	if err != nil {
		return err
	}
	out, err := json.Marshal(record{Format: Format, Run: data})
	if err != nil {
		return err
	}
	return WriteFileAtomic(filepath.Join(dir, "run.json"), out, 0o600)
}

// LoadRun reads a run record. A missing run is an fs.ErrNotExist error.
func (s Store) LoadRun(id string) (evidence.Run, error) {
	dir, err := s.runDir(id)
	if err != nil {
		return evidence.Run{}, err
	}
	data, err := os.ReadFile(filepath.Join(dir, "run.json"))
	if err != nil {
		return evidence.Run{}, err
	}
	var rec record
	if err := json.Unmarshal(data, &rec); err != nil {
		return evidence.Run{}, fmt.Errorf("run %s: %w", id, err)
	}
	switch {
	case rec.Format > Format:
		return evidence.Run{}, fmt.Errorf("run %s was written by a newer redpact (format %d)", id, rec.Format)
	case rec.Format < 1:
		return evidence.Run{}, fmt.Errorf("run %s: unknown format %d", id, rec.Format)
	}
	var run evidence.Run
	if err := json.Unmarshal(rec.Run, &run); err != nil {
		return evidence.Run{}, fmt.Errorf("run %s: %w", id, err)
	}
	return run, nil
}

// ListRuns returns every readable run, newest first. Folders that are not
// runs and records that cannot be read are skipped.
func (s Store) ListRuns() ([]evidence.Run, error) {
	entries, err := os.ReadDir(filepath.Join(s.Dir, "runs"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if e.IsDir() && evidence.ValidRunID(e.Name()) {
			ids = append(ids, e.Name())
		}
	}
	// IDs sort by start time.
	slices.Sort(ids)
	slices.Reverse(ids)
	var runs []evidence.Run
	for _, id := range ids {
		run, err := s.LoadRun(id)
		if err != nil {
			continue
		}
		runs = append(runs, run)
	}
	return runs, nil
}

// CreateLog creates runs/<id>/logs/<test>.log, replacing an earlier one.
func (s Store) CreateLog(id, test string) (io.WriteCloser, error) {
	dir, err := s.runDir(id)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "logs", PathElement(test)+".log")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
}

// ReadLog returns a test's log. A missing log is an fs.ErrNotExist error.
func (s Store) ReadLog(id, test string) ([]byte, error) {
	dir, err := s.runDir(id)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(dir, "logs", PathElement(test)+".log"))
}

// SaveCheckouts writes the checkout cache, state/checkouts.json.
func (s Store) SaveCheckouts(list []evidence.Checkout) error {
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return WriteFileAtomic(filepath.Join(s.Dir, "state", "checkouts.json"), data, 0o600)
}

func (s Store) runDir(id string) (string, error) {
	// An id that is not a run id names no run: readers see a missing one.
	if !evidence.ValidRunID(id) {
		return "", fmt.Errorf("invalid run id %q: %w", id, fs.ErrNotExist)
	}
	return filepath.Join(s.Dir, "runs", id), nil
}

// PathElement turns a name that settings or users may spell freely, such as a
// test or project name, into one path element.
func PathElement(name string) string {
	name = url.PathEscape(name)
	if strings.HasPrefix(name, ".") {
		name = "%2E" + name[1:]
	}
	return name
}

// WriteFileAtomic writes a file of the data folder, which only this user may
// read: see writeAtomic.
func WriteFileAtomic(path string, data []byte, perm fs.FileMode) error {
	return writeAtomic(path, data, 0o700, perm)
}

// writeAtomic writes data to a hidden temporary file next to path and
// renames it, so readers never see a half-written file. Missing parent
// folders are made with dirPerm.
func writeAtomic(path string, data []byte, dirPerm, perm fs.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(perm); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// SaveChanged writes the files a run's changes cover to changed.txt in the
// run's folder, one path per line, and returns its path.
func (s Store) SaveChanged(id string, files []string) (string, error) {
	dir, err := s.runDir(id)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	var b strings.Builder
	for _, f := range files {
		b.WriteString(f)
		b.WriteByte('\n')
	}
	path := filepath.Join(dir, "changed.txt")
	return path, WriteFileAtomic(path, []byte(b.String()), 0o600)
}
