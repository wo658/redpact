package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"

	"github.com/wo658/redpact/internal/app/connector"
	"github.com/wo658/redpact/skills"
)

// Installer installs the connector skill.
type Installer interface {
	Install(ctx context.Context, req connector.Request) (connector.Result, error)
}

type skillsOutput struct {
	OK     bool      `json:"ok"`
	Target string    `json:"target,omitempty"`
	Scope  string    `json:"scope,omitempty"`
	Path   string    `json:"path,omitempty"`
	Action string    `json:"action,omitempty"`
	Error  *errorOut `json:"error,omitempty"`
	Next   string    `json:"next,omitempty"`
}

var skillsNext = map[connector.Code]string{
	connector.NoWorktree:   "Run redpact inside a git worktree, or install with --scope user.",
	connector.NotSupported: "Choose --target claude or --target codex.",
	connector.Conflict:     "Move or delete the existing skill file, then run `redpact skills install` again.",
}

func skillsCommand(ctx context.Context, args []string, env Env) int {
	if len(args) == 0 || args[0] != "install" {
		fmt.Fprintf(env.Stderr, "redpact skills: expected the install subcommand\n%s\n", usage)
		return ExitInput
	}
	flags := flag.NewFlagSet("redpact skills install", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	target := flags.String("target", string(connector.Claude), "")
	scope := flags.String("scope", string(connector.User), "")
	if err := flags.Parse(args[1:]); err != nil {
		fmt.Fprintf(env.Stderr, "redpact skills install: %v\n%s\n", err, usage)
		return ExitInput
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(env.Stderr, "redpact skills install: unexpected argument %q\n%s\n", flags.Arg(0), usage)
		return ExitInput
	}
	if *target != string(connector.Claude) && *target != string(connector.Codex) {
		fmt.Fprintf(env.Stderr, "redpact skills install: --target must be claude or codex, not %q\n", *target)
		return ExitInput
	}
	if *scope != string(connector.User) && *scope != string(connector.Repo) {
		fmt.Fprintf(env.Stderr, "redpact skills install: --scope must be user or repo, not %q\n", *scope)
		return ExitInput
	}
	content, err := fs.ReadFile(env.Skills, skills.ConnectorPath)
	if err != nil {
		printJSON(env, skillsOutput{Error: &errorOut{Code: "internal", Message: err.Error()}})
		return ExitEnv
	}

	res, err := env.Installer.Install(ctx, connector.Request{
		Target:  connector.Target(*target),
		Scope:   connector.Scope(*scope),
		Dir:     env.Dir,
		Home:    env.Home,
		Content: content,
	})
	var cerr *connector.Error
	switch {
	case errors.As(err, &cerr):
		printJSON(env, skillsOutput{Error: &errorOut{Code: string(cerr.Code), Message: cerr.Err.Error()}, Next: skillsNext[cerr.Code]})
		return ExitInput
	case err != nil:
		printJSON(env, skillsOutput{Error: &errorOut{Code: "internal", Message: err.Error()}})
		return ExitEnv
	}
	printJSON(env, skillsOutput{
		OK:     true,
		Target: *target,
		Scope:  *scope,
		Path:   res.Path,
		Action: string(res.Action),
		Next:   "Start a new agent session so it loads the skill.",
	})
	return ExitPassed
}
