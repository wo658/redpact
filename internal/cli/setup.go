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

// SetupScanner guesses test commands from a worktree's build files;
// setup.Service is one. A scan only reads the repository, touching neither
// the data folder nor Docker, so it runs in this process and works without
// a data folder or a runtime.
type SetupScanner interface {
	Scan(ctx context.Context, dir string) (setup.ScanResult, error)
}

// Setup checks and writes proposed settings and answers with what
// `redpact setup` prints.
type Setup interface {
	Check(ctx context.Context, req api.SetupCheckRequest, progress func(api.SetupProgress)) (api.SetupOutput, error)
	Apply(ctx context.Context, req api.SetupApplyRequest) (api.SetupOutput, error)
}

// RuntimeSetup asks the runtime: a check runs tests with its services and
// build locks, and both keep the check in the data folder, which only the
// runtime changes.
type RuntimeSetup struct {
	Connect Connect
}

func (r RuntimeSetup) Check(ctx context.Context, req api.SetupCheckRequest, progress func(api.SetupProgress)) (api.SetupOutput, error) {
	client, err := r.Connect(ctx)
	if err != nil {
		return api.SetupOutput{}, err
	}
	return client.CheckSetup(ctx, req, progress)
}

func (r RuntimeSetup) Apply(ctx context.Context, req api.SetupApplyRequest) (api.SetupOutput, error) {
	client, err := r.Connect(ctx)
	if err != nil {
		return api.SetupOutput{}, err
	}
	return client.ApplySetup(ctx, req)
}

var errNoSetup = errors.New("checking settings needs Redpact's data folder, which this machine does not have")

const setupScanNext = "These are guesses from the build files. Check them against the project's README, scripts and CI, add what they miss (integration tests, linters, builds), write the proposal to a file outside .redpact/ and run `redpact setup check <file>`."

func setupCommand(ctx context.Context, args []string, env Env) int {
	if len(args) == 0 {
		fmt.Fprintf(env.Stderr, "redpact setup: expected scan, check or apply\n%s\n", usage)
		return ExitInput
	}
	sub, rest := args[0], args[1:]
	allowed := map[string]bool{}
	wantFile := true
	switch sub {
	case "scan":
		wantFile = false
	case "check":
	case "apply":
		allowed["--accept-failed"], allowed["--replace"] = true, true
	default:
		fmt.Fprintf(env.Stderr, "redpact setup: unknown subcommand %q\n%s\n", sub, usage)
		return ExitInput
	}
	var file string
	flags := map[string]bool{}
	for _, arg := range rest {
		switch {
		case strings.HasPrefix(arg, "-"):
			if !allowed[arg] {
				fmt.Fprintf(env.Stderr, "redpact setup %s: unknown flag %q\n%s\n", sub, arg, usage)
				return ExitInput
			}
			flags[arg] = true
		case wantFile && file == "":
			file = arg
		default:
			fmt.Fprintf(env.Stderr, "redpact setup %s: unexpected argument %q\n%s\n", sub, arg, usage)
			return ExitInput
		}
	}
	if wantFile && file == "" {
		fmt.Fprintf(env.Stderr, "redpact setup %s: expected the proposal file\n%s\n", sub, usage)
		return ExitInput
	}

	if sub == "scan" {
		return setupScan(ctx, env)
	}
	path := file
	if !filepath.IsAbs(path) {
		path = filepath.Join(env.Dir, path)
	}
	content, err := env.ReadFile(path)
	if err != nil {
		printJSON(env, api.SetupOutput{
			Error: &api.Problem{Code: "proposal_unreadable", Message: err.Error()},
			Next:  "Write the proposed settings to a file and pass its path.",
		})
		return ExitInput
	}
	if env.Setup == nil {
		return setupAnswer(env, api.SetupOutput{}, errNoSetup)
	}
	if sub == "check" {
		req := api.SetupCheckRequest{Dir: env.Dir, Settings: string(content), File: file, Env: env.Environ}
		out, err := env.Setup.Check(ctx, req, stderrProgress(env))
		return setupAnswer(env, out, err)
	}
	req := api.SetupApplyRequest{Dir: env.Dir, Settings: string(content), AcceptFailed: flags["--accept-failed"], Replace: flags["--replace"]}
	out, err := env.Setup.Apply(ctx, req)
	return setupAnswer(env, out, err)
}

func setupScan(ctx context.Context, env Env) int {
	res, err := env.SetupScanner.Scan(ctx, env.Dir)
	if err != nil {
		_, out := api.SetupRefusal(err)
		return setupAnswer(env, out, nil)
	}
	candidates := []api.SetupTest{}
	for _, c := range res.Candidates {
		candidates = append(candidates, api.SetupTest{Name: c.Name, Dir: c.Dir, Command: c.Command})
	}
	out := api.SetupOutput{
		OK:         true,
		Repo:       res.Root,
		Settings:   &api.SetupSettings{Path: res.SettingsPath, Found: res.SettingsFound},
		Candidates: &candidates,
		Next:       setupScanNext,
	}
	if !res.SettingsFound {
		out.Next = "New settings run in a container by default. Set workspace.image to choose the image or workspace to null to run on the host. " + out.Next
	}
	return setupAnswer(env, out, nil)
}

// setupAnswer prints an answer, or err as an internal one, and picks the
// exit code: a check whose tests did not all pass exits 1, a request that
// could not be done 2, and a problem of this machine 3.
func setupAnswer(env Env, out api.SetupOutput, err error) int {
	if err != nil {
		out = api.SetupOutput{Error: &api.Problem{Code: "internal", Message: err.Error()}}
	}
	printJSON(env, out)
	switch {
	case out.Error == nil && (out.State == "" || out.State == string(setup.Passed)):
		return ExitPassed
	case out.Error == nil:
		return ExitFailed
	case out.Error.Code != "internal" && slices.Contains(api.SetupCodes, out.Error.Code):
		return ExitInput
	default:
		return ExitEnv
	}
}

// stderrProgress streams a check's commands and output to stderr, keeping
// stdout for the JSON result.
func stderrProgress(env Env) func(api.SetupProgress) {
	return func(p api.SetupProgress) {
		switch p.Step {
		case api.SetupStarted:
			fmt.Fprintf(env.Stderr, "redpact: checking %s: %s\n", p.Test, p.Command)
		case api.SetupOutputs:
			_, _ = env.Stderr.Write(p.Output)
		case api.SetupFinished:
			fmt.Fprintf(env.Stderr, "redpact: %s %s (exit %d)\n", p.Test, p.Result, p.ExitCode)
		}
	}
}
