package disk

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/wo658/redpact/internal/domain/instruction"
)

// Instructions reads the .md files of dir in name order (decision 0025);
// a missing folder has none. Folders and other files are skipped.
func (FS) Instructions(dir string) ([]instruction.File, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []instruction.File
	// ReadDir sorts by name.
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.EqualFold(filepath.Ext(e.Name()), ".md") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		files = append(files, instruction.File{Name: e.Name(), Text: string(data)})
	}
	return files, nil
}
