package main

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"time"

	"github.com/wo658/redpact/internal/app/ask"
	"github.com/wo658/redpact/internal/app/launch"
	"github.com/wo658/redpact/internal/app/merge"
	"github.com/wo658/redpact/internal/app/signin"
	"github.com/wo658/redpact/internal/domain/agent"
	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/environ"
	"github.com/wo658/redpact/internal/infra/clock"
	"github.com/wo658/redpact/internal/infra/disk"
	"github.com/wo658/redpact/internal/infra/git"
	"github.com/wo658/redpact/internal/infra/github"
	"github.com/wo658/redpact/internal/infra/proc"
	"github.com/wo658/redpact/internal/infra/store"
)

// mergeAgents replaces the agent CLI in tests, which never start one; nil
// means the real CLI.
var mergeAgents merge.Agents

// mergeParts are the runtime's services the merge manager works with.
type mergeParts struct {
	OnMerged  func(context.Context, string)
	Reports   merge.Reports
	Checkouts merge.Checkouts
	// Recorder tests merged code when the target moved.
	Recorder merge.Recorder
	Events   merge.Publisher
	// Agents starts merge agents; nil means the real CLI, sandboxed.
	Agents merge.Agents
}

// mergeManager wires the merge manager (decision 0015) over the data
// folder. Its merge worktrees are a cache beside it (mergeDir): they can be
// made again.
func mergeManager(ctx context.Context, home string, p mergeParts) *merge.Service {
	if p.Agents == nil {
		p.Agents = launcher(home, nil)
	}
	// Without a home folder the agent's credential folders cannot be
	// named, and agent.Build refuses the start.
	userHome, _ := os.UserHomeDir()
	return merge.New(ctx, merge.Deps{
		Git:         git.CLI{},
		OnMerged:    p.OnMerged,
		GitHub:      ghCLI{},
		DeliveryHow: deliveryHow(home),
		Reports:     p.Reports,
		Checkouts:   p.Checkouts,
		Agents:      p.Agents,
		Recorder:    p.Recorder,
		Env:         os.Environ(),
		Events:      p.Events,
		Clock:       clock.System{},
		Dir:         mergeDir(home),
		// The one CLI Redpact can sandbox today; a setting comes with a
		// second one.
		Harness: agent.Claude,
		Home:    userHome,
		DataDir: absDir(home),
	})
}

// ghCLI is the gh CLI as the merge manager asks it (decision 0025).
type ghCLI struct{ github.CLI }

func (g ghCLI) View(ctx context.Context, repo, url string) (merge.PRStatus, error) {
	s, err := g.CLI.View(ctx, repo, url)
	return merge.PRStatus{State: s.State, MergeCommit: s.MergeCommit}, err
}

// deliveryHow is the way of delivering a worktree's settings offer first:
// the repository's delivery key over the machine's. Settings that cannot
// be read count as unset.
func deliveryHow(home string) func(ctx context.Context, dir string) string {
	return func(ctx context.Context, dir string) string {
		var machine config.Delivery
		if local, err := loadLocal(home); err == nil {
			machine = local.Delivery
		}
		loaded, _ := testRunner("").Settings(ctx, dir)
		return loaded.Settings.Delivery.Over(machine).How
	}
}

// followEvery is how often open pull requests are asked about.
const followEvery = time.Minute

// follow asks GitHub about open pull requests until ctx ends.
func follow(ctx context.Context, deliveries *merge.Service) {
	tick := time.NewTicker(followEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			deliveries.Follow(ctx)
		}
	}
}

// launcher starts the agent CLIs, sandboxed (decisions 0007 and 0011). The
// runtime keeps one, so one agent runs per checkout whatever its role, and
// events hears each agent when it is set.
func launcher(home string, events launch.Publisher) *launch.Service {
	return &launch.Service{
		Exec:   proc.Agents{},
		Store:  store.New(home),
		Clock:  clock.System{},
		Random: rand.Reader,
		Env:    os.Environ(),
		Token:  signIns(home).Token,
		Events: events,
		// The person's instructions end every agent's first prompt
		// (decision 0025).
		Instructions: agentInstructions(home),
	}
}

// questions wires the ask agents (decision 0018) over the runtime's
// launcher.
func questions(ctx context.Context, home string, agents *launch.Service, p ask.Deps) *ask.Service {
	userHome, _ := os.UserHomeDir()
	st := store.New(home)
	p.Agents = agents
	p.Git = git.CLI{}
	p.Runs = st
	p.Records = st
	p.Files = disk.FS{}
	p.Clock = clock.System{}
	p.Random = rand.Reader
	p.Home = userHome
	p.DataDir = absDir(home)
	return ask.New(ctx, p)
}

// signIns reads and changes the agents' stored setup token in config.json
// (decision 0011).
func signIns(home string) *signin.Service {
	return &signin.Service{Secrets: store.New(home), Terminal: setupTokenTerminal{}, Auth: claudeAuth{}}
}

// claudeAuth asks the CLI about its own login in the environment agents
// get, so a token in the runtime's own environment does not count.
type claudeAuth struct{}

func (claudeAuth) CLILogin(ctx context.Context) (signin.CLILogin, error) {
	login, err := proc.AuthStatus{Env: environ.Filter(os.Environ(), nil)}.Login(ctx)
	if err != nil {
		return signin.CLILogin{}, err
	}
	return signin.CLILogin{Installed: login.Installed, LoggedIn: login.LoggedIn, Method: login.Method}, nil
}

// userHome is the user's home folder, or "" when it is unknown.
func userHome() string {
	dir, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return dir
}

// setupTokenTerminal runs `claude setup-token` for a sign-in from the
// browser, with the environment a test command gets plus a terminal type.
type setupTokenTerminal struct{}

func (setupTokenTerminal) Start(ctx context.Context) (signin.Session, error) {
	env := append(environ.Filter(os.Environ(), nil), "TERM=xterm-256color")
	sess, err := proc.SetupToken{Env: env}.Start(ctx)
	if err != nil {
		return nil, err
	}
	return sess, nil
}

// absDir makes a REDPACT_HOME given as a relative path absolute, as an
// agent's sandbox needs; it is left as it is when that fails.
// mergeDir holds the merge worktrees beside the data folder, not in it: the
// merge agent works in them and may not read the data folder (0017).
func mergeDir(home string) string {
	return absDir(home) + "-merge"
}

func absDir(dir string) string {
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}
