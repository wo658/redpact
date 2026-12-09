package cli

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/wo658/redpact/internal/api"
)

// StatusSource answers what `redpact status` prints about the worktree
// holding a folder.
type StatusSource interface {
	Status(ctx context.Context, dir string) (api.StatusOutput, error)
}

// RuntimeStatus asks the runtime, which reads the settings and keeps the
// work reports and the session services.
type RuntimeStatus struct {
	Connect Connect
}

func (r RuntimeStatus) Status(ctx context.Context, dir string) (api.StatusOutput, error) {
	client, err := r.Connect(ctx)
	if err != nil {
		return api.StatusOutput{}, err
	}
	return client.Status(ctx, dir)
}

// statusCodes are the error codes of schema/status-output.schema.json.
var statusCodes = []string{"no_worktree", "git_missing", "not_setup", "settings_invalid", "internal"}

// status tells an agent whether the worktree is ready for `redpact test`
// and what a person asked of its report, as the runtime answers.
func status(ctx context.Context, args []string, env Env) int {
	if len(args) > 0 {
		fmt.Fprintf(env.Stderr, "redpact status: unexpected argument %q\n%s\n", args[0], usage)
		return ExitInput
	}
	if env.Status == nil {
		printJSON(env, api.StatusOutput{Error: &api.Problem{Code: "internal", Message: "status is not available in this build"}})
		return ExitEnv
	}
	out, err := env.Status.Status(ctx, env.Dir)
	if err != nil {
		out = api.StatusOutput{Error: unreached(err, statusCodes)}
	}
	if out.Stderr != "" {
		fmt.Fprintf(env.Stderr, "redpact: %s\n", out.Stderr)
		out.Stderr = ""
	}
	printJSON(env, out)
	return exitOf(out.Error)
}

// printJSON writes one indented JSON value to stdout.
func printJSON(env Env, v any) {
	enc := json.NewEncoder(env.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		fmt.Fprintf(env.Stderr, "redpact: cannot write output: %v\n", err)
	}
}
