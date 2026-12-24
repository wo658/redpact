package redpact

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// An agent Redpact starts loads its plugin from a folder: the same files
// land in the same folder once, and the folder holds both plugins.
func TestUnpack(t *testing.T) {
	root := t.TempDir()
	dir, err := Unpack(root)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(dir) != root {
		t.Fatalf("Unpack = %s, want a folder in %s", dir, root)
	}
	err = fs.WalkDir(Plugins, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		want, _ := fs.ReadFile(Plugins, path)
		got, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil || string(got) != string(want) {
			t.Errorf("%s: read %v, same %v", path, err, string(got) == string(want))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// A second start finds the folder as it is.
	if err := os.WriteFile(filepath.Join(dir, "marker"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	again, err := Unpack(root)
	if err != nil || again != dir {
		t.Fatalf("Unpack again = %s, %v; want %s", again, err, dir)
	}
	if _, err := os.Stat(filepath.Join(dir, "marker")); err != nil {
		t.Fatalf("the folder was written again: %v", err)
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 1 {
		t.Fatalf("root holds %d entries, want the one folder", len(entries))
	}
}
