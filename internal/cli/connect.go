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
	// Hint says what the person does next: people run connect, not agents.
	Hint string `json:"hint,omitempty"`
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

const (
	connectNextInstall = "Install the skill with the command in skill.install (`-a codex` for Codex) and commit what it writes so every clone gets it."
	connectNextSetup   = "Start a new coding agent session in this repository and ask it to set Redpact up. It proposes settings, Redpact runs them once to check them, and the agent asks you before writing them."
	connectNextFound   = "The repository already has settings. Run `redpact status` to check them."
)

// connect finds the repository and says what it still needs: the entry
// skill, which the person installs, and settings, which their coding agent
// proposes through `redpact setup`. It writes nothing.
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
			Hint:  "Run `redpact connect` inside the git repository you want to connect.",
		})
		return ExitInput
	case err != nil:
		printJSON(env, connectOutput{Error: &errorOut{Code: "internal", Message: err.Error()}})
		return ExitEnv
	}

	installed := res.Skill.State == setup.ConnectorStateInstalled
	next := connectNextSetup
	if res.SettingsFound {
		next = connectNextFound
	}
	if !installed {
		next = connectNextInstall + " " + next
	}
	printJSON(env, connectOutput{
		OK:       true,
		Repo:     res.Root,
		Settings: &connectSettings{Path: res.SettingsPath, Found: res.SettingsFound},
		Skill:    &connectSkill{Path: res.Skill.Path, Installed: installed, Install: setup.InstallCommand(setup.TargetClaude, setup.ScopeRepo)},
		Hint:     next,
	})
	return ExitPassed
}
