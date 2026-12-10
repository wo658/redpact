package cli

import (
	"context"
	"fmt"
	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/guide"
	"io"
)

// guide prints the embedded guide so agents always read the instructions of
// the binary they are about to call; `guide setup` prints the guide to
// setting repositories and projects up, `guide report` the guide to making
// a work report's page.
func guideCommand(ctx context.Context, args []string, env Env) int {
	path := guide.MainPath
	switch {
	case len(args) == 1 && args[0] == "setup":
		path = guide.SetupPath
	case len(args) == 1 && args[0] == "report":
		path = guide.ReportPath
	case len(args) > 0:
		return argumentError(env.Stderr, "redpact guide", "unexpected argument", args[0], "setup", "report")
	}
	data, err := api.Manual(env.Manual, path)
	if err != nil {
		fmt.Fprintf(env.Stderr, "redpact guide: %v\n", err)
		return ExitEnv
	}
	_, _ = env.Stdout.Write(data)
	if path == guide.MainPath {
		// The settings of the folder the agent works in, not only the
		// general rules, so it writes the report as its reader asked.
		fmt.Fprintf(env.Stdout, "\n## Writing the report here\n\n%s It comes from `report` in .redpact/settings.json or in the machine's config.json, and the `reportSettings` of an answer that asks for a report repeats it.\n", env.reportStyle(ctx).Instruction())
	}
	// The person's own instructions come after the built-in text, never
	// in its place.
	if env.Instructions != nil {
		_, _ = io.WriteString(env.Stdout, env.Instructions(ctx, env.Dir))
	}
	return ExitPassed
}

// reportStyle is how work reports are written here, defaults filled in.
func (env Env) reportStyle(ctx context.Context) config.Report {
	if env.ReportStyle == nil {
		return config.Report{}.Over(config.Report{})
	}
	return env.ReportStyle(ctx, env.Dir).Over(config.Report{})
}
