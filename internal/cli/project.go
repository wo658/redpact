package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/setup"
)

// ProjectScanner drafts a project's service list from its repositories'
// Compose files; setup.Lists is one. A scan reads the repositories and
// asks `docker compose config` to read the files, which needs no engine;
// it touches neither the data folder nor Docker's state, so it runs in
// this process and works without a data folder or a runtime.
type ProjectScanner interface {
	Scan(ctx context.Context, dirs []string) (setup.ProjectScanResult, error)
}

// Projects checks, keeps and saves projects' service lists and answers
// with what `redpact project` prints.
type Projects interface {
	Check(ctx context.Context, req api.ProjectCheckRequest) (api.ProjectOutput, error)
	Apply(ctx context.Context, req api.ProjectApplyRequest) (api.ProjectOutput, error)
	Save(ctx context.Context, req api.ProjectSaveRequest) (api.ProjectOutput, error)
}

// RuntimeProjects asks the runtime, which alone keeps the data folder's
// project lists and their checks.
type RuntimeProjects struct {
	Connect Connect
}

func (r RuntimeProjects) Check(ctx context.Context, req api.ProjectCheckRequest) (api.ProjectOutput, error) {
	client, err := r.Connect(ctx)
	if err != nil {
		return api.ProjectOutput{}, err
	}
	return client.CheckProjectList(ctx, req)
}

func (r RuntimeProjects) Apply(ctx context.Context, req api.ProjectApplyRequest) (api.ProjectOutput, error) {
	client, err := r.Connect(ctx)
	if err != nil {
		return api.ProjectOutput{}, err
	}
	return client.ApplyProjectList(ctx, req)
}

func (r RuntimeProjects) Save(ctx context.Context, req api.ProjectSaveRequest) (api.ProjectOutput, error) {
	client, err := r.Connect(ctx)
	if err != nil {
		return api.ProjectOutput{}, err
	}
	return client.SaveProjectList(ctx, req)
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
	replace := false
	for _, arg := range rest {
		switch {
		case arg == "--replace" && (sub == "apply" || sub == "save"):
			replace = true
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(env.Stderr, "redpact project %s: unknown flag %q\n%s\n", sub, arg, usage)
			return ExitInput
		default:
			positional = append(positional, arg)
		}
	}
	switch sub {
	case "scan":
		return projectScan(ctx, env, positional)
	case "check", "apply", "save":
	default:
		fmt.Fprintf(env.Stderr, "redpact project: unknown subcommand %q\n%s\n", sub, usage)
		return ExitInput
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
		printJSON(env, api.ProjectOutput{
			Error: &api.Problem{Code: "proposal_unreadable", Message: err.Error()},
			Next:  "Write the proposed list to a file and pass its path.",
		})
		return ExitInput
	}
	if env.Projects == nil {
		return projectAnswer(env, api.ProjectOutput{}, errNoLists)
	}
	if sub == "check" {
		out, err := env.Projects.Check(ctx, api.ProjectCheckRequest{List: string(content), File: positional[0]})
		return projectAnswer(env, out, err)
	}
	out, err := env.Projects.Apply(ctx, api.ProjectApplyRequest{List: string(content), Replace: replace})
	return projectAnswer(env, out, err)
}

var errNoLists = errors.New("project lists need Redpact's data folder, which this machine does not have")

func projectScan(ctx context.Context, env Env, dirs []string) int {
	if len(dirs) == 0 {
		dirs = []string{env.Dir}
	}
	for i, d := range dirs {
		if !filepath.IsAbs(d) {
			dirs[i] = filepath.Join(env.Dir, d)
		}
	}
	res, err := env.ProjectScanner.Scan(ctx, dirs)
	if err != nil {
		_, out := api.ProjectRefusal(err)
		return projectAnswer(env, out, nil)
	}
	out := api.ProjectOutput{OK: true, Draft: res.Draft, Warnings: nonNil(res.Warnings)}
	for _, r := range res.Repos {
		out.Repos = append(out.Repos, api.ProjectRepo{Name: r.Name, Root: r.Root, Compose: r.Compose})
	}
	for _, c := range res.Candidates {
		out.Candidates = append(out.Candidates, api.ProjectCandidate(c))
	}
	out.Next = "The draft lists the Compose services found. Add the repositories' apps and the services no Compose file defines, drop what the tests do not need, write it to a file outside .redpact/ and run `redpact project check <file>`."
	return projectAnswer(env, out, nil)
}

func projectSave(ctx context.Context, env Env, name string, replace bool) int {
	if env.Projects == nil {
		return projectAnswer(env, api.ProjectOutput{}, errNoLists)
	}
	out, err := env.Projects.Save(ctx, api.ProjectSaveRequest{Name: name, Dir: env.Dir, Replace: replace})
	return projectAnswer(env, out, err)
}

// projectAnswer prints an answer, or err as an internal one, and picks the
// exit code: a check that found problems exits 1, a request that could
// not be done 2, and a problem of this machine 3.
func projectAnswer(env Env, out api.ProjectOutput, err error) int {
	if err != nil {
		out = api.ProjectOutput{Error: &api.Problem{Code: "internal", Message: err.Error()}}
	}
	printJSON(env, out)
	switch {
	case out.Error == nil && (out.State == "" || out.State == string(setup.ListPassed)):
		return ExitPassed
	case out.Error == nil:
		return ExitFailed
	case out.Error.Code != "internal" && slices.Contains(api.ProjectCodes, out.Error.Code):
		return ExitInput
	default:
		return ExitEnv
	}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
