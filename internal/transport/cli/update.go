package cli

import (
	"context"
	"fmt"

	"github.com/wo658/redpact/internal/app/update"
)

// Updater checks for and installs a newer published build.
type Updater interface {
	Check(ctx context.Context) (update.Status, error)
	Apply(ctx context.Context) (update.Status, error)
}

// updateCommand replaces this binary with the newest build of main. It is
// for people, so it prints sentences rather than JSON.
func updateCommand(ctx context.Context, args []string, env Env) int {
	checkOnly := false
	for _, arg := range args {
		if arg != "--check" {
			fmt.Fprintf(env.Stderr, "redpact update: unexpected argument %q\n%s\n", arg, usage)
			return ExitInput
		}
		checkOnly = true
	}
	if env.Updater == nil {
		fmt.Fprintln(env.Stderr, "redpact update: updates are not available in this build")
		return ExitEnv
	}
	run := env.Updater.Apply
	if checkOnly {
		run = env.Updater.Check
	}
	st, err := run(ctx)
	if err != nil {
		fmt.Fprintf(env.Stderr, "redpact update: %v\n", err)
		return ExitEnv
	}
	switch {
	case !st.Available:
		fmt.Fprintf(env.Stdout, "redpact is up to date (%s).\n", st.Current)
	case checkOnly:
		fmt.Fprintf(env.Stdout, "%s is available (running %s). Run `redpact update` to install it.\n", st.Latest, st.Current)
	default:
		// The CLI replaces a runtime of another version when it next
		// connects, after the runtime's runs end.
		fmt.Fprintf(env.Stdout, "Updated redpact %s → %s. The runtime switches to it the next time a redpact command starts it.\n", st.Current, st.Latest)
	}
	return ExitPassed
}
