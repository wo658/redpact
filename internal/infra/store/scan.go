package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/wo658/redpact/internal/domain/toolchain"
)

// skipped are folders that hold dependencies, build output or fixtures, never
// a part of the project with its own tests.
var skipped = map[string]bool{
	"node_modules": true,
	"vendor":       true,
	"build":        true,
	"dist":         true,
	"target":       true,
	"out":          true,
	"testdata":     true,
}

// Scan lists the files of a project's root and of the folders right below
// it, and reads each package.json. Deeper folders are left out: a project
// whose parts sit deeper connects them by hand.
func (FS) Scan(root string) (toolchain.Snapshot, error) {
	rootFolder, dirs, err := scanFolder(root, "")
	if err != nil {
		return toolchain.Snapshot{}, err
	}
	snap := toolchain.Snapshot{Folders: []toolchain.Folder{rootFolder}}
	for _, dir := range dirs {
		if strings.HasPrefix(dir, ".") || skipped[dir] {
			continue
		}
		f, _, err := scanFolder(filepath.Join(root, dir), dir)
		if err != nil {
			return toolchain.Snapshot{}, err
		}
		snap.Folders = append(snap.Folders, f)
	}
	return snap, nil
}

// scanFolder returns the folder's files and the names of its subfolders, in
// name order.
func scanFolder(path, rel string) (toolchain.Folder, []string, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return toolchain.Folder{}, nil, err
	}
	f := toolchain.Folder{Dir: rel}
	var dirs []string
	for _, e := range entries {
		switch {
		case e.IsDir():
			dirs = append(dirs, e.Name())
		case e.Type().IsRegular():
			f.Files = append(f.Files, e.Name())
		}
	}
	pkg, err := os.ReadFile(filepath.Join(path, "package.json"))
	switch {
	case err == nil:
		f.PackageJSON = pkg
	case !errors.Is(err, fs.ErrNotExist):
		return toolchain.Folder{}, nil, err
	}
	return f, dirs, nil
}
