package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

func TestHome(t *testing.T) {
	t.Setenv("REDPACT_HOME", "/data/redpact")
	if got, err := Home(); err != nil || got != "/data/redpact" {
		t.Fatalf("Home = %q, %v; want /data/redpact", got, err)
	}
	t.Setenv("REDPACT_HOME", "")
	t.Setenv("HOME", "/home/me")
	if got, err := Home(); err != nil || got != filepath.Join("/home/me", ".redpact") {
		t.Fatalf("Home = %q, %v; want ~/.redpact", got, err)
	}
}

func TestSaveAndLoadRun(t *testing.T) {
	s := New(t.TempDir())
	run := evidence.Run{
		Info:  evidence.Info{ID: "20261201-153045-a1b2c3", CheckoutID: "816fc349d3fa", Worktree: "/repo", Status: evidence.StatusFinished},
		Tests: []evidence.Test{{Name: "unit"}},
	}
	if err := s.SaveRun(run); err != nil {
		t.Fatalf("SaveRun: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(s.Dir, "runs", run.ID, "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), `{"format":1,"run":{"id":"20261201-153045-a1b2c3"`) {
		t.Fatalf("run.json = %s, want the format envelope", data)
	}
	got, err := s.LoadRun(run.ID)
	if err != nil {
		t.Fatalf("LoadRun: %v", err)
	}
	if !reflect.DeepEqual(got, run) {
		t.Fatalf("LoadRun = %+v, want %+v", got, run)
	}
	leftovers, _ := filepath.Glob(filepath.Join(s.Dir, "runs", run.ID, "*.tmp*"))
	if len(leftovers) != 0 {
		t.Fatalf("temporary files left behind: %v", leftovers)
	}
}

func TestLoadRunRejects(t *testing.T) {
	s := New(t.TempDir())
	if _, err := s.LoadRun("../../etc"); err == nil {
		t.Fatal("LoadRun accepted a path, want an error")
	}
	if _, err := s.LoadRun("20261201-153045-a1b2c3"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("LoadRun of a missing run: err = %v, want %v", err, fs.ErrNotExist)
	}
	dir := filepath.Join(s.Dir, "runs", "20261201-153045-a1b2c4")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "run.json"), []byte(`{"format":2,"run":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoadRun("20261201-153045-a1b2c4"); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("LoadRun of a newer format: err = %v, want one about a newer format", err)
	}
}

func TestListRuns(t *testing.T) {
	s := New(t.TempDir())
	if got, err := s.ListRuns(); err != nil || len(got) != 0 {
		t.Fatalf("ListRuns on an empty folder = %v, %v; want none", got, err)
	}
	for _, id := range []string{"20261201-153045-aaaaaa", "20261202-000000-bbbbbb", "20261130-235959-cccccc"} {
		if err := s.SaveRun(evidence.Run{Info: evidence.Info{ID: id}}); err != nil {
			t.Fatal(err)
		}
	}
	// A folder that is not a run is skipped.
	if err := os.MkdirAll(filepath.Join(s.Dir, "runs", "junk"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := s.ListRuns()
	if err != nil {
		t.Fatalf("ListRuns: %v", err)
	}
	var ids []string
	for _, r := range got {
		ids = append(ids, r.ID)
	}
	want := []string{"20261202-000000-bbbbbb", "20261201-153045-aaaaaa", "20261130-235959-cccccc"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("ids = %v, want newest first %v", ids, want)
	}
}

func TestLogsAndResults(t *testing.T) {
	s := New(t.TempDir())
	const id = "20261201-153045-a1b2c3"
	for _, test := range []string{"unit", "../evil", "a/b", ".."} {
		w, err := s.CreateLog(id, test)
		if err != nil {
			t.Fatalf("CreateLog(%q): %v", test, err)
		}
		if _, err := w.Write([]byte("line for " + test + "\n")); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		got, err := s.ReadLog(id, test)
		if err != nil || string(got) != "line for "+test+"\n" {
			t.Fatalf("ReadLog(%q) = %q, %v", test, got, err)
		}
	}
	// Every file stays inside the run's folder.
	runDir := filepath.Join(s.Dir, "runs", id)
	err := filepath.WalkDir(s.Dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && !strings.HasPrefix(path, runDir+string(filepath.Separator)) {
			t.Errorf("file outside the run folder: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir: %v", err)
	}
	if _, err := s.ReadLog(id, "missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ReadLog of a missing log: err = %v, want %v", err, fs.ErrNotExist)
	}
}

func TestSaveCheckouts(t *testing.T) {
	s := New(t.TempDir())
	if err := s.SaveCheckouts([]evidence.Checkout{{ID: "816fc349d3fa", Path: "/wt"}}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(s.Dir, "state", "checkouts.json"))
	if err != nil || !strings.Contains(string(data), `"id":"816fc349d3fa"`) {
		t.Fatalf("checkouts.json = %s, %v", data, err)
	}
}

func TestWriteFileAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "f.json")
	if err := WriteFileAtomic(path, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(path, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	info, _ := os.Stat(path)
	if string(got) != "two" || info.Mode().Perm() != 0o600 {
		t.Fatalf("file = %q, mode %v; want two, 0600", got, info.Mode().Perm())
	}
}

func TestSaveChanged(t *testing.T) {
	s := New(t.TempDir())
	const id = "20261201-153045-a1b2c3"
	path, err := s.SaveChanged(id, []string{"web/a.ts", "go.mod"})
	if err != nil {
		t.Fatalf("SaveChanged: %v", err)
	}
	if path != filepath.Join(s.Dir, "runs", id, "changed.txt") {
		t.Fatalf("path = %s, want changed.txt in the run folder", path)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "web/a.ts\ngo.mod\n" {
		t.Fatalf("content = %q, %v", got, err)
	}
	// No files is an empty file, so a command can always read it.
	path, err = s.SaveChanged(id, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || len(got) != 0 {
		t.Fatalf("content = %q, %v; want an empty file", got, err)
	}
	if _, err := s.SaveChanged("../x", nil); err == nil {
		t.Fatal("SaveChanged accepted an invalid run id")
	}
}

// An id that is not a run id names no run, so readers see a missing run and
// the API answers 404, not 500.
func TestMalformedRunIDIsMissing(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	if _, err := s.LoadRun("nope"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("LoadRun(nope): err = %v, want fs.ErrNotExist", err)
	}
	if _, err := s.ReadLog("../x", "unit"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ReadLog(../x): err = %v, want fs.ErrNotExist", err)
	}
}
