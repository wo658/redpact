package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestExists(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		path    string
		want    bool
		wantErr bool
	}{
		{name: "a folder", path: dir, want: true},
		{name: "a file", path: file, want: true},
		{name: "nothing", path: filepath.Join(dir, "missing")},
		{name: "below a file", path: filepath.Join(file, "x"), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FS{}.Exists(tt.path)
			if got != tt.want || (err != nil) != tt.wantErr {
				t.Fatalf("Exists = %v, %v; want %v, error %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestReadFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := FS{}.ReadFile(path)
	if err != nil || string(got) != "hi" {
		t.Fatalf("ReadFile = %q, %v; want %q", got, err, "hi")
	}
	if _, err := (FS{}).ReadFile(path + ".missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ReadFile of a missing file: err = %v, want %v", err, fs.ErrNotExist)
	}
}

func TestWriteFile(t *testing.T) {
	tests := []struct {
		name     string
		existing string
	}{
		{name: "creates missing folders"},
		{name: "replaces a file", existing: "old content that is longer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "a", "b", "f")
			if tt.existing != "" {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tt.existing), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := (FS{}).WriteFile(path, []byte("new")); err != nil {
				t.Fatalf("WriteFile: %v", err)
			}
			got, err := os.ReadFile(path)
			if err != nil || string(got) != "new" {
				t.Fatalf("content = %q, %v; want %q", got, err, "new")
			}
			// No temporary file may be left behind.
			entries, err := os.ReadDir(filepath.Dir(path))
			if err != nil || len(entries) != 1 {
				t.Fatalf("folder holds %v, %v; want only the file", entries, err)
			}
		})
	}
}

func TestReadScriptStaysInRoot(t *testing.T) {
	root := t.TempDir()
	secret := filepath.Join(t.TempDir(), "seed.sh")
	if err := os.WriteFile(secret, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(root, "seed.sh")); err != nil {
		t.Fatal(err)
	}
	if _, err := (FS{}).ReadScript(root, "seed.sh"); err == nil {
		t.Fatal("read a seed outside its repository")
	}
	if err := os.WriteFile(filepath.Join(root, "own.sh"), []byte("inside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := (FS{}).ReadScript(root, "own.sh"); err != nil || string(got) != "inside" {
		t.Fatalf("ReadScript = %q, %v; want the script inside root", got, err)
	}
}
