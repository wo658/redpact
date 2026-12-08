package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/wo658/redpact/internal/api"
)

// Vault keeps the local values of the repository that holds a folder and
// answers with what `redpact env` prints.
type Vault interface {
	Names(ctx context.Context, dir string) (api.EnvOutput, error)
	Set(ctx context.Context, dir, name, value string) (api.EnvOutput, error)
	Unset(ctx context.Context, dir, name string) (api.EnvOutput, error)
}

// RuntimeVault asks the runtime, which owns the data folder the values
// are kept in. A value crosses only its loopback, token-guarded API.
type RuntimeVault struct {
	Connect Connect
}

func (r RuntimeVault) Names(ctx context.Context, dir string) (api.EnvOutput, error) {
	client, err := r.Connect(ctx)
	if err != nil {
		return api.EnvOutput{}, err
	}
	return client.LocalValueNames(ctx, dir)
}

func (r RuntimeVault) Set(ctx context.Context, dir, name, value string) (api.EnvOutput, error) {
	client, err := r.Connect(ctx)
	if err != nil {
		return api.EnvOutput{}, err
	}
	return client.SetLocalValue(ctx, api.EnvSetRequest{Dir: dir, Name: name, Value: value})
}

func (r RuntimeVault) Unset(ctx context.Context, dir, name string) (api.EnvOutput, error) {
	client, err := r.Connect(ctx)
	if err != nil {
		return api.EnvOutput{}, err
	}
	return client.UnsetLocalValue(ctx, dir, name)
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
		out, err := env.Vault.Names(ctx, env.Dir)
		return envDone(env, out, err, "")
	case args[0] == "set" && len(args) == 2:
		value, err := env.ReadSecret(fmt.Sprintf("Value for %s (input hidden): ", args[1]))
		if err != nil {
			fmt.Fprintf(env.Stderr, "redpact env set: cannot read the value: %v\n", err)
			return ExitInput
		}
		out, err := env.Vault.Set(ctx, env.Dir, args[1], value)
		return envDone(env, out, err, value)
	case args[0] == "set" && len(args) > 2:
		fmt.Fprintln(env.Stderr, "redpact env set: pass the value on standard input, not as an argument, so it stays out of shell history and process lists")
		return ExitInput
	case args[0] == "unset" && len(args) == 2:
		out, err := env.Vault.Unset(ctx, env.Dir, args[1])
		return envDone(env, out, err, "")
	default:
		fmt.Fprintln(env.Stderr, envUsage)
		return ExitInput
	}
}

// envDone prints the runtime's answer and picks the exit code from it.
// The runtime already leaves the value out; secret is cut out here too,
// so not even an error on the way back can print it.
func envDone(env Env, out api.EnvOutput, err error, secret string) int {
	if err != nil {
		out = api.EnvOutput{Error: &api.Problem{Code: "internal", Message: err.Error()}}
	}
	if out.Error != nil && secret != "" {
		out.Error.Message = strings.ReplaceAll(out.Error.Message, secret, "[hidden]")
	}
	writeEnvJSON(env, out)
	switch {
	case out.Error == nil:
		return ExitPassed
	case out.Error.Code == "internal":
		return ExitEnv
	default:
		return ExitInput
	}
}

func writeEnvJSON(env Env, out api.EnvOutput) {
	enc := json.NewEncoder(env.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(out); err != nil {
		fmt.Fprintf(env.Stderr, "redpact: cannot write output: %v\n", err)
	}
}
