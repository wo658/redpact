package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/wo658/redpact/internal/app/connector"
	"github.com/wo658/redpact/internal/app/project"
	"github.com/wo658/redpact/skills"
)

// Connector connects a repository to Redpact.
type Connector interface {
	Connect(ctx context.Context, req project.Request) (project.Result, error)
}

// connectOutput follows schema/connect-output.schema.json.
type connectOutput struct {
	OK       bool             `json:"ok"`
	Repo     string           `json:"repo,omitempty"`
	Settings *connectSettings `json:"settings,omitempty"`
	Skill    *connectSkill    `json:"skill,omitempty"`
	Error    *errorOut        `json:"error,omitempty"`
	Next     string           `json:"next,omitempty"`
}

type connectSettings struct {
	Path  string `json:"path"`
	Found bool   `json:"found"`
}

type connectSkill struct {
	Path   string `json:"path"`
	Action string `json:"action"`
}

const (
	connectNextSetup = "Start a new coding agent session in this repository and ask it to set Redpact up. It proposes settings, Redpact runs them once to check them, and the agent asks you before writing them. Commit .claude/skills/redpact/ so every clone gets the skill."
	connectNextFound = "The repository already has settings. Run `redpact status` to check them, commit .claude/skills/redpact/ and start a new agent session so it loads the skill."
)

// connect installs the connector skill inside the repository. Settings are
// left to the user's coding agent and `redpact setup` (decision 0010).
func connect(ctx context.Context, args []string, env Env) int {
	if len(args) > 0 {
		fmt.Fprintf(env.Stderr, "redpact connect: unexpected argument %q\n%s\n", args[0], usage)
		return ExitInput
	}
	content, err := fs.ReadFile(env.Skills, skills.ConnectorPath)
	if err != nil {
		printJSON(env, connectOutput{Error: &errorOut{Code: "internal", Message: err.Error()}})
		return ExitEnv
	}

	res, err := env.Connector.Connect(ctx, project.Request{Dir: env.Dir, SkillContent: content})
	var perr *project.Error
	var cerr *connector.Error
	switch {
	case errors.As(err, &perr):
		printJSON(env, connectOutput{
			Error: &errorOut{Code: string(perr.Code), Message: perr.Err.Error()},
			Next:  "Run `redpact connect` inside the git repository you want to connect.",
		})
		return ExitInput
	case errors.As(err, &cerr):
		printJSON(env, connectOutput{
			Error: &errorOut{Code: string(cerr.Code), Message: cerr.Err.Error()},
			Next:  "Move or delete the existing skill file, then run `redpact connect` again.",
		})
		return ExitInput
	case err != nil:
		printJSON(env, connectOutput{Error: &errorOut{Code: "internal", Message: err.Error()}})
		return ExitEnv
	}

	next := connectNextSetup
	if res.SettingsFound {
		next = connectNextFound
	}
	printJSON(env, connectOutput{
		OK:       true,
		Repo:     res.Root,
		Settings: &connectSettings{Path: res.SettingsPath, Found: res.SettingsFound},
		Skill:    &connectSkill{Path: res.Skill.Path, Action: string(res.Skill.Action)},
		Next:     next,
	})
	return ExitPassed
}
