// Package doctor checks the machine for what Redpact and the worktree's
// tests need (decision 0012).
package doctor

import (
	"context"
	"errors"
	"time"

	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/domain/prereq"
)

// probeTimeout bounds `git version` and the Docker lookup, so a hung
// program cannot hold up the report.
const probeTimeout = 5 * time.Second

// System finds and runs programs.
type System interface {
	LookPath(name string) (string, error)
	// Output runs a program and returns its standard output; the error
	// carries what it printed on standard error.
	Output(ctx context.Context, name string, args ...string) (string, error)
}

// Settings reads a worktree's settings.
type Settings interface {
	Settings(ctx context.Context, dir string) (runner.Loaded, error)
}

// Docker finds an engine that answers.
type Docker interface {
	Addr(ctx context.Context) (string, error)
}

// Service checks the machine. Every field is required.
type Service struct {
	System   System
	Settings Settings
	Docker   Docker
	// OS is runtime.GOOS.
	OS string
}

// Check looks for every program the report covers. Problems are part of
// the report, so it has no error.
func (s Service) Check(ctx context.Context, dir string) prereq.Report {
	facts := s.machine(ctx)
	loaded, err := s.Settings.Settings(ctx, dir)
	if err != nil {
		facts.SettingsProblem = settingsProblem(err)
	}
	commands := map[string]string{}
	for name, def := range loaded.Settings.Tests {
		commands[name] = def.Command
	}
	for _, use := range prereq.Uses(commands) {
		facts.Tools = append(facts.Tools, prereq.ToolFact{Use: use, Probe: s.probe(ctx, use.Program)})
	}
	return prereq.Diagnose(facts)
}

// Machine checks what the whole machine needs, git, Docker and an agent,
// without any worktree's test programs.
func (s Service) Machine(ctx context.Context) prereq.Report {
	return prereq.Diagnose(s.machine(ctx))
}

func (s Service) machine(ctx context.Context) prereq.Facts {
	facts := prereq.Facts{
		Platform: s.platform(),
		Git:      s.probe(ctx, "git", "version"),
		Agents:   map[string]prereq.Probe{},
	}
	dctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	addr, err := s.Docker.Addr(dctx)
	facts.Docker = prereq.DockerFact{Addr: addr}
	if err != nil {
		facts.Docker.Err = err.Error()
	}

	for _, name := range prereq.AgentNames {
		facts.Agents[name] = s.probe(ctx, name)
	}
	return facts
}

func (s Service) platform() prereq.Platform {
	p := prereq.Platform{OS: s.OS}
	for _, m := range prereq.Managers {
		if _, err := s.System.LookPath(m); err == nil {
			p.Managers = append(p.Managers, m)
		}
	}
	return p
}

// probe looks a program up and, given arguments, runs it with them.
func (s Service) probe(ctx context.Context, name string, args ...string) prereq.Probe {
	path, err := s.System.LookPath(name)
	if err != nil {
		return prereq.Probe{}
	}
	p := prereq.Probe{Path: path}
	if len(args) == 0 {
		return p
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	p.Output, err = s.System.Output(ctx, name, args...)
	if err != nil {
		p.Err = err.Error()
	}
	return p
}

func settingsProblem(err error) string {
	var rerr *runner.Error
	if errors.As(err, &rerr) {
		return rerr.Err.Error()
	}
	return err.Error()
}
