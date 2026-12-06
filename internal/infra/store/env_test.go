package store

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const repoID = "0123456789ab"

func TestEnvRoundTrip(t *testing.T) {
	s := New(t.TempDir())
	got, err := s.LoadEnv(repoID)
	if err != nil || len(got) != 0 {
		t.Fatalf("LoadEnv before any save = %v, %v; want empty, nil", got, err)
	}
	want := map[string]string{"DATABASE_URL": "postgres://x", "API_KEY": "k"}
	if err := s.SaveEnv(repoID, want); err != nil {
		t.Fatal(err)
	}
	got, err = s.LoadEnv(repoID)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadEnv = %v, %v; want %v", got, err, want)
	}
	if other, err := s.LoadEnv("ba9876543210"); err != nil || len(other) != 0 {
		t.Errorf("another repository sees %v, %v; want nothing", other, err)
	}
}

func TestEnvFileIsPrivate(t *testing.T) {
	dir := t.TempDir()
	if err := New(dir).SaveEnv(repoID, map[string]string{"A": "b"}); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]os.FileMode{
		filepath.Join(dir, "projects", repoID):             0o700,
		filepath.Join(dir, "projects", repoID, "env.json"): 0o600,
	} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s mode = %o, want %o", path, got, want)
		}
	}
}

func TestEnvRejects(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	if err := s.SaveEnv("../escape", map[string]string{"A": "b"}); err == nil {
		t.Error("SaveEnv with a path as repository ID: err = nil")
	}
	if _, err := s.LoadEnv("../escape"); err == nil {
		t.Error("LoadEnv with a path as repository ID: err = nil")
	}
	path := filepath.Join(dir, "projects", repoID, "env.json")
	for name, content := range map[string]string{
		"not JSON":    `{`,
		"bad name":    `{"A-B": "x"}`,
		"empty value": `{"A": ""}`,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := s.LoadEnv(repoID); err == nil {
			t.Errorf("LoadEnv of %s: err = nil", name)
		}
	}
}
