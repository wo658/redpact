package agent

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ReadInstructions reads the .md files of dir in name order;
// a missing folder has none. Folders and other files are skipped.
func ReadInstructions(dir string) ([]File, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []File
	// ReadDir sorts by name.
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.EqualFold(filepath.Ext(e.Name()), ".md") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		files = append(files, File{Name: e.Name(), Text: string(data)})
	}
	return files, nil
}

// repoInstructions is where a repository keeps its layer, relative to its
// root.
var repoInstructions = filepath.Join(".redpact", "instructions")

// Worktree finds the worktree that contains a folder.
type Worktree interface {
	Root(ctx context.Context, dir string) (string, error)
}

// Instructions are the person's instructions: the machine layer under
// Home, then a repository's layer. An empty Home, or a folder that cannot
// be read, adds nothing.
type Instructions struct {
	Home string
	// Worktree finds the repository for ForGuide.
	Worktree Worktree
}

// ForGuide returns what `redpact guide` ends with in dir: this machine's
// instructions, then those of the worktree containing dir.
func (in Instructions) ForGuide(ctx context.Context, dir string) string {
	root, err := in.Worktree.Root(ctx, dir)
	if err != nil {
		root = ""
	}
	return in.render(root)
}

// ForAgent returns what the first prompt of an agent Redpact starts ends
// with. The repository's layer comes from its main worktree, not the
// agent's: work under review must not instruct its reviewer.
func (in Instructions) ForAgent(spec Spec) string {
	main := ""
	// A bare repository has no main worktree, and so no layer.
	if filepath.Base(spec.GitDir) == ".git" {
		main = filepath.Dir(spec.GitDir)
	}
	return in.render(main)
}

func (in Instructions) render(root string) string {
	var layers []Layer
	if in.Home != "" {
		dir := filepath.Join(in.Home, "instructions")
		if files, err := ReadInstructions(dir); err == nil {
			layers = append(layers, Layer{Kind: Machine, Dir: dir, Files: files})
		}
	}
	if root != "" {
		if files, err := ReadInstructions(filepath.Join(root, repoInstructions)); err == nil {
			layers = append(layers, Layer{Kind: Repository, Dir: repoInstructions, Files: files})
		}
	}
	return Render(layers...)
}
