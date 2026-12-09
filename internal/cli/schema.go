package cli

import (
	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/schema"
)

// schemaCommand prints the JSON Schema of a file people and agents write,
// or lists their names as the runtime does. It reads the embedded files,
// like guide, so it works without a runtime and from an agent's sandbox.
func schemaCommand(args []string, env Env) int {
	if len(args) > 1 {
		return argumentError(env.Stderr, "redpact schema", "unexpected argument", args[1])
	}
	if len(args) == 0 {
		printJSON(env, api.SchemaList{Schemas: schema.Names()})
		return ExitPassed
	}
	data, err := schema.Read(args[0])
	if err != nil {
		return argumentError(env.Stderr, "redpact schema", "no schema", args[0], schema.Names()...)
	}
	_, _ = env.Stdout.Write(data)
	return ExitPassed
}
