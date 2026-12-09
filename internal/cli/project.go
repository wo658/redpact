package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wo658/redpact/internal/api"
)

// Projects drafts, checks, keeps and saves projects' service lists and
// answers with what `redpact project` prints.
type Projects interface {
	Scan(ctx context.Context, req api.ProjectScanRequest) (api.ProjectOutput, error)
	Check(ctx context.Context, req api.ProjectCheckRequest) (api.ProjectOutput, error)
	Apply(ctx context.Context, req api.ProjectApplyRequest) (api.ProjectOutput, error)
	Save(ctx context.Context, req api.ProjectSaveRequest) (api.ProjectOutput, error)
}

// RuntimeProjects asks the runtime, which alone keeps the data folder's
// project lists and their checks and writes every answer, a scan's
// included.
type RuntimeProjects struct {
	Connect Connect
}

func (r RuntimeProjects) Scan(ctx context.Context, req api.ProjectScanRequest) (api.ProjectOutput, error) {
	client, err := r.Connect(ctx)
	if err != nil {
		return api.ProjectOutput{}, err
	}
	return client.ScanProjects(ctx, req)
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
	// The runtime runs in its own folder, so it gets absolute paths.
	for i, d := range dirs {
		if !filepath.IsAbs(d) {
			dirs[i] = filepath.Join(env.Dir, d)
		}
	}
	if env.Projects == nil {
		return projectAnswer(env, api.ProjectOutput{}, errNoLists)
	}
	out, err := env.Projects.Scan(ctx, api.ProjectScanRequest{Dirs: dirs})
	return projectAnswer(env, out, err)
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
	case out.Passed():
		return ExitPassed
	case out.Error == nil:
		return ExitFailed
	case out.Error.Code != "internal" && slices.Contains(api.ProjectCodes, out.Error.Code):
		return ExitInput
	default:
		return ExitEnv
	}
}
