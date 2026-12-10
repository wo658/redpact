package cli

import (
	"context"
	"errors"

	"github.com/wo658/redpact/internal/setup"
)

// Connector connects a repository to Redpact.
type Connector interface {
	Connect(ctx context.Context, req setup.Request) (setup.Result, error)
}

// connectOutput is what `redpact connect` prints.
type connectOutput struct {
	OK       bool             `json:"ok"`
	Repo     string           `json:"repo,omitempty"`
	Settings *connectSettings `json:"settings,omitempty"`
	Skill    *connectSkill    `json:"skill,omitempty"`
	Error    *errorOut        `json:"error,omitempty"`
}

type connectSettings struct {
	Path  string `json:"path"`
	Found bool   `json:"found"`
}

// connectSkill is whether the repository holds the entry skill for Claude
// Code and the command that installs it there.
type connectSkill struct {
	Path      string `json:"path"`
	Installed bool   `json:"installed"`
	Install   string `json:"install"`
}

// connect finds the repository and reports what it has: settings and the
// entry skill, with the command that installs it. It writes nothing.
func connect(ctx context.Context, args []string, env Env) int {
	if len(args) > 0 {
		return argumentError(env.Stderr, "redpact connect", "unexpected argument", args[0])
	}

	res, err := env.Connector.Connect(ctx, setup.Request{Dir: env.Dir})
	var perr *setup.ProjectError
	switch {
	case errors.As(err, &perr):
		printJSON(env, connectOutput{
			Error: &errorOut{Code: string(perr.Code), Message: perr.Err.Error()},
		})
		return ExitInput
	case err != nil:
		printJSON(env, connectOutput{Error: &errorOut{Code: "internal", Message: err.Error()}})
		return ExitEnv
	}

	installed := res.Skill.State == setup.ConnectorStateInstalled
	printJSON(env, connectOutput{
		OK:       true,
		Repo:     res.Root,
		Settings: &connectSettings{Path: res.SettingsPath, Found: res.SettingsFound},
		Skill:    &connectSkill{Path: res.Skill.Path, Installed: installed, Install: setup.InstallCommand(setup.TargetClaude, setup.ScopeRepo)},
	})
	return ExitPassed
}
