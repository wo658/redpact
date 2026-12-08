package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/runner"
)

// SettingsReader reads a worktree's settings without running anything.
type SettingsReader interface {
	Settings(ctx context.Context, dir string) (runner.Loaded, error)
}

// StatusSource tells what the runtime knows of a worktree: its stored work
// report and its session's running services.
type StatusSource interface {
	Status(ctx context.Context, req api.StatusRequest) (api.StatusAnswer, error)
}

// statusOutput follows schema/status-output.schema.json.
type statusOutput struct {
	OK       bool                      `json:"ok"`
	Worktree string                    `json:"worktree,omitempty"`
	Settings *statusSettings           `json:"settings,omitempty"`
	Services map[string]map[int]string `json:"services,omitempty"`
	// Report is set once a report is stored for the worktree.
	Report *api.StatusReport `json:"report,omitempty"`
	Error  *errorOut         `json:"error,omitempty"`
	Next   string            `json:"next,omitempty"`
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

// unknownNext opens next when the runtime did not answer.
const unknownNext = "The Redpact runtime could not tell this worktree's work report or session services (see stderr), so none are shown."

// status tells an agent whether the worktree is ready for `redpact test`
// and what a person asked of its report. It reads the worktree's own
// settings in this process, so a settings problem is told even without a
// runtime, and asks the runtime, starting it if needed, for the stored
// report and the session's services, which it owns.
func status(ctx context.Context, args []string, env Env) int {
	if len(args) > 0 {
		fmt.Fprintf(env.Stderr, "redpact status: unexpected argument %q\n%s\n", args[0], usage)
		return ExitInput
	}
	loaded, err := env.Settings.Settings(ctx, env.Dir)
	known, unknown := askRuntime(ctx, env, loaded, err)
	if known.ServicesError != "" {
		fmt.Fprintf(env.Stderr, "redpact: cannot list session services: %s\n", known.ServicesError)
	}
	stored := known.Report
	var asked, merge string
	if stored != nil {
		people, redpact := askedBy(stored, known.AskedByRedpact)
		asked = changeRequestsNext(people, redpact)
		if stored.Delivery != nil {
			merge = mergeNext(stored.State, *stored.Delivery, people, redpact)
		}
		if merge != "" {
			// The delivery's text names the open requests itself.
			asked = merge
		}
	}
	var unknownText string
	if unknown {
		unknownText = unknownNext
	}
	if err == nil {
		next := "Run `redpact test` to run the tests your changes touch."
		switch {
		case merge != "":
			next = merge
		case asked != "":
			next = asked + " Make them, then run `redpact test --full` and submit a new summary with " + summaryHint + "."
		}
		next = withStyle(join(unknownText, next), env.reportStyle(ctx))
		printJSON(env, statusOutput{
			Services: known.Services,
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
		Next:     join(unknownText, asked, statusNext[rerr.Code]),
	}
	if loaded.Root != "" {
		out.Settings = &statusSettings{Found: rerr.Code != runner.NotSetup, Tests: []string{}, Warnings: []string{}}
	}
	printJSON(env, out)
	return exitFor(rerr.Code)
}

// askRuntime asks the runtime for the worktree's report and services.
// Only a set-up worktree has either, so any other folder never starts the
// runtime. unknown is true when the runtime did not answer: status is
// about the settings first, so it still prints them, ok as they are, and
// says in next and on stderr what it could not tell, rather than failing
// on what the agent did not ask about.
func askRuntime(ctx context.Context, env Env, loaded runner.Loaded, settingsErr error) (known api.StatusAnswer, unknown bool) {
	var rerr *runner.Error
	setUp := settingsErr == nil || (errors.As(settingsErr, &rerr) && rerr.Code == runner.SettingsInvalid)
	if env.Status == nil || loaded.Root == "" || !setUp {
		return api.StatusAnswer{}, false
	}
	ws := loaded.Settings.Workspace
	req := api.StatusRequest{Dir: loaded.Root, Services: settingsErr == nil && ws != nil && ws.Keep != config.KeepRun}
	known, err := env.Status.Status(ctx, req)
	if err == nil && known.Error != nil {
		err = errors.New(known.Error.Message)
	}
	if err != nil {
		fmt.Fprintf(env.Stderr, "redpact: cannot read the work report and session services from the runtime: %v\n", err)
		return api.StatusAnswer{}, true
	}
	return known, false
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
