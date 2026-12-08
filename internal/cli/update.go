package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/setup"
)

// Updater checks for and installs a newer published build.
type Updater interface {
	Check(ctx context.Context) (setup.Status, error)
	Apply(ctx context.Context) (setup.Status, error)
}

// RuntimeUpdater restarts a running runtime on the new binary right after
// `redpact update`, so the dashboard does not keep the old build until a
// later command reaches the runtime.
type RuntimeUpdater struct {
	Updater
	// Home is the data folder whose runtime is restarted.
	Home string
	// Spawn starts `redpact serve` in the background.
	Spawn func() error
	Log   io.Writer
}

// Apply installs the newest build, then reaches the runtime as that build.
func (u RuntimeUpdater) Apply(ctx context.Context) (setup.Status, error) {
	st, err := u.Updater.Apply(ctx)
	if err != nil || !st.Updated {
		return st, err
	}
	if _, err := api.ReadInfo(u.Home); err != nil {
		// No runtime: the next command starts the new one.
		return st, nil
	}
	c := api.Connector{Home: u.Home, Version: st.Latest, Spawn: u.Spawn}
	if _, err := c.Connect(ctx); err != nil {
		fmt.Fprintf(u.Log, "redpact: the runtime was not restarted: %v\n", err)
		return st, nil
	}
	fmt.Fprintf(u.Log, "redpact: the runtime now runs %s\n", st.Latest)
	return st, nil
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
		// The runtime, if one is running, is restarted on the new binary
		// after its runs end, and says so on stderr.
		fmt.Fprintf(env.Stdout, "Updated redpact %s → %s.\n", st.Current, st.Latest)
	}
	return ExitPassed
}
