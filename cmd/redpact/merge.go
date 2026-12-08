package main

import (
	"crypto/rand"
	"os"

	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/proc"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/store"
)

// mergeAgents replaces the agent CLI in tests, which never start one; nil
// means the real CLI.
var mergeAgents report.MergeAgents

// launcher starts the agent CLIs, sandboxed. The
// runtime keeps one, so one agent runs per checkout whatever its role, and
// events hears each agent when it is set.
func launcher(home string, events evidence.Publisher) *agent.Launcher {
	return &agent.Launcher{
		Exec:   agent.CLI{},
		Store:  store.New(home),
		Clock:  systemClock{},
		Random: rand.Reader,
		Env:    os.Environ(),
		Token:  signIns(home).Token,
		Events: events,
		// The person's instructions end every agent's first prompt.
		Instructions: agent.Instructions{Home: home, Worktree: git.CLI{}}.ForAgent,
	}
}

// signIns reads and changes the agents' stored setup token in config.json.
func signIns(home string) *agent.SignInService {
	return &agent.SignInService{
		Secrets: store.New(home),
		// `claude setup-token` gets the environment a test command gets,
		// plus a terminal type.
		Terminal: proc.SetupToken{Env: append(evidence.FilterEnv(os.Environ(), nil), "TERM=xterm-256color")},
		// The CLI is asked in the environment agents get, so a token in
		// the runtime's own environment does not count.
		Auth: proc.AuthStatus{Env: evidence.FilterEnv(os.Environ(), nil)},
	}
}
