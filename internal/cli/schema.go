package cli

import (
	"fmt"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/schema"
)

// schemaCommand prints the JSON Schema of a file people and agents write,
// or lists their names as the runtime does. It reads the embedded files,
// like guide, so it works without a runtime and from an agent's sandbox.
func schemaCommand(args []string, env Env) int {
	if len(args) > 1 {
		fmt.Fprintf(env.Stderr, "redpact schema: unexpected argument %q\n%s\n", args[1], usage)
		return ExitInput
	}
	if len(args) == 0 {
		printJSON(env, api.SchemaList{Schemas: schema.Names()})
		return ExitPassed
	}
	data, err := schema.Read(args[0])
	if err != nil {
		fmt.Fprintf(env.Stderr, "redpact schema: %v\n%s\n", err, usage)
		return ExitInput
	}
	_, _ = env.Stdout.Write(data)
	return ExitPassed
}
