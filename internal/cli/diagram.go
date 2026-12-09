package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/wo658/redpact/internal/api"
)

// Diagrammer hands a project's architecture diagram to the runtime and
// answers what `redpact project diagram` prints.
type Diagrammer interface {
	Diagram(ctx context.Context, req api.DiagramRequest) (api.ProjectOutput, error)
}

// RuntimeDiagrams asks the runtime, which finds the worktree's project,
// checks the page and alone writes diagrams.
type RuntimeDiagrams struct {
	Connect Connect
}

func (r RuntimeDiagrams) Diagram(ctx context.Context, req api.DiagramRequest) (api.ProjectOutput, error) {
	client, err := r.Connect(ctx)
	if err != nil {
		return api.ProjectOutput{}, err
	}
	return client.Diagram(ctx, req)
}

// projectDiagram hands the page in a file to Redpact as the architecture
// diagram of the project of this repository.
func projectDiagram(ctx context.Context, env Env, args []string) int {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		fmt.Fprintf(env.Stderr, "redpact project diagram: expected the HTML file\n%s\n", usage)
		return ExitInput
	}
	path := args[0]
	if !filepath.IsAbs(path) {
		path = filepath.Join(env.Dir, path)
	}
	// The file is in the caller's sandbox, which the runtime may not read,
	// so its bytes travel instead.
	page, err := env.ReadFile(path)
	if err != nil {
		printJSON(env, api.DiagramUnreadable(err.Error()))
		return ExitInput
	}
	if env.Diagrams == nil {
		printJSON(env, api.DiagramRefusal(errors.New("diagrams are not available in this build")))
		return ExitEnv
	}
	out, err := env.Diagrams.Diagram(ctx, api.DiagramRequest{Dir: env.Dir, HTML: string(page), File: args[0]})
	if err != nil {
		out = api.DiagramRefusal(err)
	}
	printJSON(env, out)
	return exitOf(out.Error)
}
