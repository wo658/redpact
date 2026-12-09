package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/skills"
)

// guide prints the embedded guide so agents always read the instructions of
// the binary they are about to call; `guide setup` prints the guide to
// setting repositories and projects up, `guide report` the guide to making
// a work report's page.
func guide(ctx context.Context, args []string, env Env) int {
	path := skills.GuidePath
	switch {
	case len(args) == 1 && args[0] == "setup":
		path = skills.SetupPath
	case len(args) == 1 && args[0] == "report":
		path = skills.ReportPath
	case len(args) > 0:
		fmt.Fprintf(env.Stderr, "redpact guide: unexpected argument %q\n%s\n", args[0], usage)
		return ExitInput
	}
	data, err := fs.ReadFile(env.Skills, path)
	if err != nil {
		fmt.Fprintf(env.Stderr, "redpact guide: %v\n", err)
		return ExitEnv
	}
	_, _ = env.Stdout.Write(stripFrontmatter(data))
	if path == skills.GuidePath {
		// The settings of the folder the agent works in, not only the
		// general rules, so it writes the report as its reader asked.
		fmt.Fprintf(env.Stdout, "\n## Writing the report here\n\n%s It comes from `report` in .redpact/settings.json or in the machine's config.json, and `next` repeats it.\n", env.reportStyle(ctx).Instruction())
	}
	// The person's own instructions come after the built-in text, never
	// in its place.
	if env.Instructions != nil {
		_, _ = io.WriteString(env.Stdout, env.Instructions(ctx, env.Dir))
	}
	return ExitPassed
}

// stripFrontmatter drops the YAML block that only skill loaders read.
func stripFrontmatter(data []byte) []byte {
	rest, ok := bytes.CutPrefix(data, []byte("---\n"))
	if !ok {
		return data
	}
	_, body, ok := bytes.Cut(rest, []byte("\n---\n"))
	if !ok {
		return data
	}
	return bytes.TrimLeft(body, "\n")
}

// reportStyle is how work reports are written here, defaults filled in.
func (env Env) reportStyle(ctx context.Context) config.Report {
	if env.ReportStyle == nil {
		return config.Report{}.Over(config.Report{})
	}
	return env.ReportStyle(ctx, env.Dir).Over(config.Report{})
}
