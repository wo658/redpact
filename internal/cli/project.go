package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/setup"
)

// Projects lets an agent propose a project's service list that Redpact
// checks before keeping it.
type Projects interface {
	Scan(ctx context.Context, dirs []string) (setup.ProjectScanResult, error)
	Check(ctx context.Context, content []byte) (setup.ProjectCheckResult, error)
	Apply(ctx context.Context, content []byte, replace bool) (setup.WriteResult, error)
	Save(ctx context.Context, name, dir string, replace bool) (setup.WriteResult, error)
}

type projectRepo struct {
	Name     string   `json:"name"`
	Root     string   `json:"root,omitempty"`
	Location string   `json:"location,omitempty"`
	Compose  []string `json:"compose,omitempty"`
	Problems []string `json:"problems,omitempty"`
}

type projectCandidate struct {
	Name    string `json:"name"`
	From    string `json:"from"`
	Image   string `json:"image,omitempty"`
	Problem string `json:"problem,omitempty"`
}

type projectService struct {
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	Repo     string   `json:"repo,omitempty"`
	Detail   string   `json:"detail"`
	Problems []string `json:"problems"`
}

type projectTest struct {
	Repo     string   `json:"repo"`
	Test     string   `json:"test"`
	Services []string `json:"services"`
	Problem  string   `json:"problem,omitempty"`
}

type projectOutput struct {
	OK         bool               `json:"ok"`
	Project    string             `json:"project,omitempty"`
	Repos      []projectRepo      `json:"repos,omitempty"`
	Candidates []projectCandidate `json:"candidates,omitempty"`
	Draft      json.RawMessage    `json:"draft,omitempty"`
	State      string             `json:"state,omitempty"`
	Services   []projectService   `json:"services,omitempty"`
	Tests      []projectTest      `json:"tests,omitempty"`
	// Started is always false: a check starts nothing, runs do.
	Started *bool  `json:"started,omitempty"`
	Path    string `json:"path,omitempty"`
	Action  string `json:"action,omitempty"`
	// UpdatedAt, Bytes and Link describe a diagram just kept.
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
	Bytes     int        `json:"bytes,omitempty"`
	Link      string     `json:"link,omitempty"`
	Warnings  []string   `json:"warnings,omitempty"`
	Error     *errorOut  `json:"error,omitempty"`
	Next      string     `json:"next,omitempty"`
}

var projectErrorNext = map[setup.ProjectCode]string{
	setup.ProjectNoWorktree:  "Pass folders inside the git repositories of the project, or run redpact inside one.",
	setup.ListInvalid:        "Fix the list as error.message says, then check it again.",
	setup.ProjectNotChecked:  "Run `redpact project check` on exactly this file first.",
	setup.ProjectCheckFailed: "Read the last `redpact project check` result, fix the list and check it again.",
	setup.ListExists:         "This machine already has a project of that name. Pass --replace only if the user asked to replace it.",
	setup.NoList:             "Set the project up first: `redpact guide setup` says how.",
	setup.NotMember:          "Run redpact inside one of the project's repositories.",
	setup.NoRemote:           "Ask the user to add an origin remote to those repositories; a saved list names repositories by remote URL.",
	setup.StackExists:        "The repository already has .redpact/stack.json. Pass --replace only if the user asked to replace it.",
}

func projectCommand(ctx context.Context, args []string, env Env) int {
	if len(args) == 0 {
		fmt.Fprintf(env.Stderr, "redpact project: expected scan, check, apply, save or diagram\n%s\n", usage)
		return ExitInput
	}
	sub, rest := args[0], args[1:]
	if sub == "diagram" {
		return projectDiagram(ctx, env, rest)
	}
	var positional []string
	var allowed []string
	if sub == "apply" || sub == "save" {
		allowed = []string{"--replace"}
	}
	replace := false
	for _, arg := range rest {
		switch {
		case arg == "--replace" && len(allowed) > 0:
			replace = true
		case strings.HasPrefix(arg, "-"):
			return argumentError(env.Stderr, "redpact project "+sub, "unknown flag", arg, allowed...)
		default:
			positional = append(positional, arg)
		}
	}
	switch sub {
	case "scan":
		return projectScan(ctx, env, positional)
	case "check", "apply", "save":
	default:
		return argumentError(env.Stderr, "redpact project", "unknown subcommand", sub, "scan", "check", "apply", "save", "diagram")
	}
	if len(positional) != 1 {
		what := "the list file"
		if sub == "save" {
			what = "the project name"
		}
		fmt.Fprintf(env.Stderr, "redpact project %s: expected %s\n%s\n", sub, what, usage)
		return ExitInput
	}
	if sub == "save" {
		return projectSave(ctx, env, positional[0], replace)
	}
	path := positional[0]
	if !filepath.IsAbs(path) {
		path = filepath.Join(env.Dir, path)
	}
	content, err := env.ReadFile(path)
	if err != nil {
		printJSON(env, projectOutput{
			Error: &errorOut{Code: "proposal_unreadable", Message: err.Error()},
			Next:  "Write the proposed list to a file and pass its path.",
		})
		return ExitInput
	}
	if sub == "check" {
		return projectCheck(ctx, env, positional[0], content)
	}
	return projectApply(ctx, env, content, replace)
}

func projectScan(ctx context.Context, env Env, dirs []string) int {
	if len(dirs) == 0 {
		dirs = []string{env.Dir}
	}
	for i, d := range dirs {
		if !filepath.IsAbs(d) {
			dirs[i] = filepath.Join(env.Dir, d)
		}
	}
	res, err := env.Projects.Scan(ctx, dirs)
	if err != nil {
		return projectError(env, err)
	}
	out := projectOutput{OK: true, Repos: []projectRepo{}, Candidates: []projectCandidate{}, Draft: res.Draft, Warnings: nonNil(res.Warnings)}
	for _, r := range res.Repos {
		out.Repos = append(out.Repos, projectRepo{Name: r.Name, Root: r.Root, Compose: r.Compose})
	}
	for _, c := range res.Candidates {
		out.Candidates = append(out.Candidates, projectCandidate(c))
	}
	out.Next = "The draft lists the Compose services found. Add the repositories' apps and the services no Compose file defines, drop what the tests do not need, write it to a file outside .redpact/ and run `redpact project check <file>`."
	printJSON(env, out)
	return ExitPassed
}

func projectCheck(ctx context.Context, env Env, file string, content []byte) int {
	res, err := env.Projects.Check(ctx, content)
	if err != nil {
		return projectError(env, err)
	}
	started := false
	out := projectOutput{OK: true, Project: res.Name, State: string(res.State), Repos: []projectRepo{}, Services: []projectService{}, Tests: []projectTest{}, Started: &started}
	for _, r := range res.Repos {
		out.Repos = append(out.Repos, projectRepo{Name: r.Name, Location: r.Location, Problems: r.Problems})
	}
	for _, s := range res.Services {
		out.Services = append(out.Services, projectService{Name: s.Name, Kind: string(s.Kind), Repo: s.Repo, Detail: s.Detail, Problems: nonNil(s.Problems)})
	}
	for _, t := range res.Tests {
		out.Tests = append(out.Tests, projectTest(t))
	}
	if res.State == setup.ListPassed {
		out.Next = fmt.Sprintf("Show the user the list and this result, and ask whether to keep it. Only after they agree, run `redpact project apply %s`. The check starts nothing; `redpact test` starts the services each test uses.", file)
		printJSON(env, out)
		return ExitPassed
	}
	out.Next = "Fix every problem listed under repos, services and tests, then check again. Ask the user when a problem needs something only they can do, such as setting a variable or adding a remote."
	printJSON(env, out)
	return ExitFailed
}

func projectApply(ctx context.Context, env Env, content []byte, replace bool) int {
	res, err := env.Projects.Apply(ctx, content, replace)
	if err != nil {
		return projectError(env, err)
	}
	var head struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(content, &head)
	printJSON(env, projectOutput{
		OK:      true,
		Project: head.Name,
		Path:    res.Path,
		Action:  string(res.Action),
		Next:    fmt.Sprintf("The project is kept on this machine. To share it, ask the user which repository should hold it, then run `redpact project save %s` inside that repository.", head.Name),
	})
	return ExitPassed
}

func projectSave(ctx context.Context, env Env, name string, replace bool) int {
	res, err := env.Projects.Save(ctx, name, env.Dir, replace)
	if err != nil {
		return projectError(env, err)
	}
	printJSON(env, projectOutput{
		OK:      true,
		Project: name,
		Path:    res.Path,
		Action:  string(res.Action),
		Next:    "Tell the user to commit .redpact/stack.json.",
	})
	return ExitPassed
}

func projectError(env Env, err error) int {
	var perr *setup.ProjectError
	if errors.As(err, &perr) {
		printJSON(env, projectOutput{
			Error: &errorOut{Code: string(perr.Code), Message: perr.Err.Error()},
			Next:  projectErrorNext[perr.Code],
		})
		return ExitInput
	}
	printJSON(env, projectOutput{Error: &errorOut{Code: "internal", Message: err.Error()}})
	return ExitEnv
}
