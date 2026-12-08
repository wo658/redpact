package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/wo658/redpact/internal/setup"
)

// Vault keeps the local values of the repository that holds a folder.
type Vault interface {
	Set(ctx context.Context, dir, name, value string) (repo string, err error)
	Unset(ctx context.Context, dir, name string) (repo string, removed bool, err error)
	Names(ctx context.Context, dir string) (repo string, names []string, err error)
}

// envOutput follows schema/env-output.schema.json. It never holds a value.
type envOutput struct {
	OK    bool      `json:"ok"`
	Repo  string    `json:"repo,omitempty"`
	Names *[]string `json:"names,omitempty"`
	Error *errorOut `json:"error,omitempty"`
	Next  string    `json:"next,omitempty"`
}

const envUsage = `usage: redpact env set <name>     (the value is read from standard input)
       redpact env list
       redpact env unset <name>`

// envCommand changes the local values of a repository. The
// person runs it, not an agent; values never reach stdout.
func envCommand(ctx context.Context, args []string, env Env) int {
	if len(args) == 0 {
		fmt.Fprintln(env.Stderr, envUsage)
		return ExitInput
	}
	switch {
	case args[0] == "list" && len(args) == 1:
		repo, names, err := env.Vault.Names(ctx, env.Dir)
		if err != nil {
			return envError(env, err)
		}
		next := "Every test of this repository gets these values; set one with `redpact env set <name>`."
		if len(names) == 0 {
			next = "No local values yet. Set one with `redpact env set <name>`."
		}
		return envDone(env, repo, names, next)
	case args[0] == "set" && len(args) == 2:
		value, err := env.ReadSecret(fmt.Sprintf("Value for %s (input hidden): ", args[1]))
		if err != nil {
			fmt.Fprintf(env.Stderr, "redpact env set: cannot read the value: %v\n", err)
			return ExitInput
		}
		if _, err := env.Vault.Set(ctx, env.Dir, args[1], value); err != nil {
			return envError(env, err)
		}
		return envList(ctx, env, fmt.Sprintf("Every test of this repository gets %s from now on, with its value hidden in logs.", args[1]))
	case args[0] == "set" && len(args) > 2:
		fmt.Fprintln(env.Stderr, "redpact env set: pass the value on standard input, not as an argument, so it stays out of shell history and process lists")
		return ExitInput
	case args[0] == "unset" && len(args) == 2:
		_, removed, err := env.Vault.Unset(ctx, env.Dir, args[1])
		if err != nil {
			return envError(env, err)
		}
		next := fmt.Sprintf("Removed %s; tests no longer get it.", args[1])
		if !removed {
			next = fmt.Sprintf("%s was not set; nothing changed.", args[1])
		}
		return envList(ctx, env, next)
	default:
		fmt.Fprintln(env.Stderr, envUsage)
		return ExitInput
	}
}

func envList(ctx context.Context, env Env, next string) int {
	repo, names, err := env.Vault.Names(ctx, env.Dir)
	if err != nil {
		return envError(env, err)
	}
	return envDone(env, repo, names, next)
}

func envDone(env Env, repo string, names []string, next string) int {
	if names == nil {
		names = []string{}
	}
	names = slices.Clone(names)
	writeEnvJSON(env, envOutput{OK: true, Repo: repo, Names: &names, Next: next})
	return ExitPassed
}

var envNext = map[setup.VaultCode]string{
	setup.VaultNoWorktree: "Run redpact env inside the repository the values are for.",
	setup.InvalidName:     "Use a name such as DATABASE_URL: letters, digits and _, not starting with a digit.",
	setup.EmptyValue:      "Pass a non-empty value, or remove the name with `redpact env unset <name>`.",
}

func envError(env Env, err error) int {
	var verr *setup.VaultError
	if errors.As(err, &verr) {
		writeEnvJSON(env, envOutput{Error: &errorOut{Code: string(verr.Code), Message: verr.Err.Error()}, Next: envNext[verr.Code]})
		return ExitInput
	}
	writeEnvJSON(env, envOutput{Error: &errorOut{Code: "internal", Message: err.Error()}})
	return ExitEnv
}

func writeEnvJSON(env Env, out envOutput) {
	enc := json.NewEncoder(env.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(out); err != nil {
		fmt.Fprintf(env.Stderr, "redpact: cannot write output: %v\n", err)
	}
}
