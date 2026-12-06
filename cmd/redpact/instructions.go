package main

import (
	"context"
	"path/filepath"

	"github.com/wo658/redpact/internal/domain/agent"
	"github.com/wo658/redpact/internal/domain/instruction"
	"github.com/wo658/redpact/internal/infra/disk"
	"github.com/wo658/redpact/internal/infra/git"
)

// repoInstructions is where a repository keeps its layer, relative to its
// root (decision 0025).
var repoInstructions = filepath.Join(".redpact", "instructions")

// guideInstructions returns what `redpact guide` ends with in dir: this
// machine's instructions, then those of the worktree containing dir.
func guideInstructions(home string) func(ctx context.Context, dir string) string {
	return func(ctx context.Context, dir string) string {
		root, err := git.CLI{}.Root(ctx, dir)
		if err != nil {
			root = ""
		}
		return instructionsFor(home, root)
	}
}

// agentInstructions returns what the first prompt of an agent Redpact
// starts ends with. The repository's layer comes from its main worktree,
// not the agent's: work under review must not instruct its reviewer.
func agentInstructions(home string) func(spec agent.Spec) string {
	return func(spec agent.Spec) string {
		main := ""
		// A bare repository has no main worktree, and so no layer.
		if filepath.Base(spec.GitDir) == ".git" {
			main = filepath.Dir(spec.GitDir)
		}
		return instructionsFor(home, main)
	}
}

// instructionsFor renders the machine layer under home and the repository
// layer under root; an empty folder name, or one that cannot be read,
// adds nothing.
func instructionsFor(home, root string) string {
	var layers []instruction.Layer
	if home != "" {
		dir := filepath.Join(home, "instructions")
		if files, err := (disk.FS{}).Instructions(dir); err == nil {
			layers = append(layers, instruction.Layer{Kind: instruction.Machine, Dir: dir, Files: files})
		}
	}
	if root != "" {
		if files, err := (disk.FS{}).Instructions(filepath.Join(root, repoInstructions)); err == nil {
			layers = append(layers, instruction.Layer{Kind: instruction.Repository, Dir: repoInstructions, Files: files})
		}
	}
	return instruction.Render(layers...)
}
