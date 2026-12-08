package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/diagram"
	"github.com/wo658/redpact/internal/runner"
)

// SubmittedDiagram is a kept architecture diagram and where its page opens.
type SubmittedDiagram struct {
	Diagram diagram.Diagram
	Link    string
}

// Diagrammer hands a project's architecture diagram to the runtime.
// Errors with an ErrorCode method, or a *runner.Error,
// name a code of diagramCodes.
type Diagrammer interface {
	SubmitDiagram(ctx context.Context, dir string, page []byte) (SubmittedDiagram, error)
}

// diagramCodes are the error codes `redpact project diagram` prints; the
// ones in envCodes exit 3 and the rest 2.
var diagramCodes = []string{"page_unreadable", "too_large", "invalid_request", string(runner.NoWorktree), string(runner.GitMissing), "runtime_mismatch", "internal"}

// drawHint is what a page should be, said in every next that asks for one.
var drawHint = fmt.Sprintf("one self-contained HTML file of at most %d KiB: inline SVG and CSS, no scripts and nothing loaded from elsewhere", diagram.MaxBytes>>10)

var diagramNext = map[string]string{
	"page_unreadable":         "Write the diagram to a file, " + drawHint + ", and pass its path.",
	"too_large":               "Make the page smaller: " + drawHint + ". Draw with SVG shapes rather than embedded images.",
	"invalid_request":         "The page is empty. Write the diagram as " + drawHint + ".",
	string(runner.NoWorktree): "Run redpact inside one of the project's repositories.",
	string(runner.GitMissing): gitMissingNext,
	"runtime_mismatch":        "Ask the user to stop the runtime of the older Redpact version, then run this again.",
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
	page, err := env.ReadFile(path)
	if err != nil {
		return diagramError(env, "page_unreadable", err.Error())
	}
	// The runtime checks the size too; checking here spares sending a page
	// it would refuse.
	if len(page) > diagram.MaxBytes {
		return diagramError(env, "too_large", fmt.Sprintf("%s has %d bytes, more than %d", args[0], len(page), diagram.MaxBytes))
	}
	if env.Diagrams == nil {
		return diagramError(env, "internal", "diagrams are not available without a data folder")
	}
	got, err := env.Diagrams.SubmitDiagram(ctx, env.Dir, page)
	if err != nil {
		code, message := "internal", err.Error()
		var rerr *runner.Error
		var coded interface{ ErrorCode() string }
		switch {
		case errors.As(err, &rerr):
			code, message = string(rerr.Code), rerr.Err.Error()
		case errors.As(err, &coded):
			code = coded.ErrorCode()
		}
		if !slices.Contains(diagramCodes, code) {
			code = "internal"
		}
		return diagramError(env, code, message)
	}
	at := got.Diagram.UpdatedAt
	printJSON(env, api.ProjectOutput{
		OK:        true,
		Project:   got.Diagram.ProjectID,
		UpdatedAt: &at,
		Bytes:     got.Diagram.Bytes,
		Link:      got.Link,
		Next:      "The diagram replaced the project's previous one; people see it under Infra, Architecture. Draw it again and submit it when the project's repositories or services change.",
	})
	return ExitPassed
}

func diagramError(env Env, code, message string) int {
	printJSON(env, api.ProjectOutput{Error: &api.Problem{Code: code, Message: message}, Next: diagramNext[code]})
	return exitFor(runner.Code(code))
}
