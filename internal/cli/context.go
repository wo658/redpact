package cli

import (
	"context"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/config"
)

// contextCommand prints what an agent needs before its first command: the
// version and contract it checks its skill against, how reports are
// written here and the person's own instructions.
func contextCommand(ctx context.Context, args []string, env Env) int {
	if len(args) > 0 {
		return argumentError(env.Stderr, "redpact context", "unexpected argument", args[0])
	}
	out := api.ContextOutput{OK: true, Version: env.Version, Contract: api.Contract, Report: api.ReportSettingsOf(env.reportStyle(ctx))}
	if env.Instructions != nil {
		out.Instructions = env.Instructions(ctx, env.Dir)
	}
	printJSON(env, out)
	return ExitPassed
}

// reportStyle is how work reports are written here, defaults filled in.
func (env Env) reportStyle(ctx context.Context) config.Report {
	if env.ReportStyle == nil {
		return config.Report{}
	}
	return env.ReportStyle(ctx, env.Dir)
}
