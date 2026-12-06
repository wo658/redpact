package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/domain/config"
)

// SettingsReader reads a worktree's settings without running anything.
type SettingsReader interface {
	Settings(ctx context.Context, dir string) (runner.Loaded, error)
}

// statusOutput follows schema/status-output.schema.json.
type statusOutput struct {
	OK       bool            `json:"ok"`
	Worktree string          `json:"worktree,omitempty"`
	Settings *statusSettings `json:"settings,omitempty"`
	// Report is set once a report is stored for the worktree.
	Services map[string]map[int]string `json:"services,omitempty"`
	Report   *StatusReport             `json:"report,omitempty"`
	Error    *errorOut                 `json:"error,omitempty"`
	Next     string                    `json:"next,omitempty"`
}

type statusSettings struct {
	Found    bool     `json:"found"`
	Valid    bool     `json:"valid"`
	Tests    []string `json:"tests"`
	Warnings []string `json:"warnings"`
}

var statusNext = map[runner.Code]string{
	runner.NoWorktree:      "Run redpact inside a git worktree.",
	runner.GitMissing:      gitMissingNext,
	runner.NotSetup:        "Redpact is not set up here. Tell the user; set it up only if they ask, as `redpact guide setup` describes.",
	runner.SettingsInvalid: "Fix .redpact/settings.json as error.message says, then run `redpact status` again.",
}

// status tells an agent whether the worktree is ready for `redpact test`
// and what a person asked of its report. It reads the settings and the data
// folder only and never contacts the runtime.
func status(ctx context.Context, args []string, env Env) int {
	if len(args) > 0 {
		fmt.Fprintf(env.Stderr, "redpact status: unexpected argument %q\n%s\n", args[0], usage)
		return ExitInput
	}
	loaded, err := env.Settings.Settings(ctx, env.Dir)
	stored := storedReport(ctx, env, loaded.Root)
	var asked, merge string
	if stored != nil {
		people, redpact := stored.asked()
		asked = changeRequestsNext(people, redpact)
		if stored.Delivery != nil {
			merge = mergeNext(stored.State, *stored.Delivery, people, redpact)
		}
		if merge != "" {
			// The delivery's text names the open requests itself.
			asked = merge
		}
	}
	if err == nil {
		next := "Run `redpact test` to run the tests your changes touch."
		switch {
		case merge != "":
			next = merge
		case asked != "":
			next = asked + " Make them, then run `redpact test --full` and submit a new summary with " + summaryHint + "."
		}
		next = withStyle(next, env.reportStyle(ctx))
		var services map[string]map[int]string
		if ws := loaded.Settings.Workspace; ws != nil && ws.Keep != config.KeepRun && env.SessionServices != nil {
			services, err = env.SessionServices(ctx, loaded.Root)
			if err != nil {
				fmt.Fprintf(env.Stderr, "redpact: cannot list session services: %v\n", err)
			}
		}
		printJSON(env, statusOutput{
			Services: services,
			OK:       true,
			Worktree: loaded.Root,
			Settings: &statusSettings{Found: true, Valid: true, Tests: loaded.TestNames(), Warnings: nonNil(loaded.Warnings)},
			Report:   stored,
			Next:     next,
		})
		return ExitPassed
	}
	var rerr *runner.Error
	if !errors.As(err, &rerr) {
		printJSON(env, statusOutput{Error: &errorOut{Code: "internal", Message: err.Error()}})
		return ExitEnv
	}
	out := statusOutput{
		Worktree: loaded.Root,
		Report:   stored,
		Error:    &errorOut{Code: string(rerr.Code), Message: rerr.Err.Error()},
		Next:     strings.TrimSpace(asked + " " + statusNext[rerr.Code]),
	}
	if loaded.Root != "" {
		out.Settings = &statusSettings{Found: rerr.Code != runner.NotSetup, Tests: []string{}, Warnings: []string{}}
	}
	printJSON(env, out)
	return exitFor(rerr.Code)
}

// storedReport reads the worktree's report from the data folder. Status is
// about the settings first, so a report that cannot be read is left out
// rather than reported.
func storedReport(ctx context.Context, env Env, root string) *StatusReport {
	if env.Reports == nil || root == "" {
		return nil
	}
	stored, err := env.Reports.Report(ctx, root)
	if err != nil {
		return nil
	}
	return stored
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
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
