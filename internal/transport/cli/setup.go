package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/app/setup"
)

// Setup lets an agent propose settings that Redpact checks before writing
// them (decision 0010).
type Setup interface {
	Scan(ctx context.Context, dir string) (setup.ScanResult, error)
	Check(ctx context.Context, req setup.CheckRequest) (setup.CheckResult, error)
	Apply(ctx context.Context, req setup.ApplyRequest) (setup.ApplyResult, error)
}

type setupScanOutput struct {
	OK         bool             `json:"ok"`
	Repo       string           `json:"repo"`
	Settings   *connectSettings `json:"settings"`
	Candidates []setupTest      `json:"candidates"`
	Next       string           `json:"next"`
}

type setupTest struct {
	Name    string `json:"name"`
	Dir     string `json:"dir,omitempty"`
	Command string `json:"command"`
}

type setupCheckOutput struct {
	OK       bool          `json:"ok"`
	Repo     string        `json:"repo"`
	State    string        `json:"state"`
	Tests    []checkedTest `json:"tests"`
	Warnings []string      `json:"warnings"`
	Next     string        `json:"next"`
}

type checkedTest struct {
	Name     string `json:"name"`
	Dir      string `json:"dir,omitempty"`
	Command  string `json:"command"`
	Result   string `json:"result"`
	ExitCode int    `json:"exitCode"`
	Detail   string `json:"detail,omitempty"`
	LogTail  string `json:"logTail"`
}

type setupApplyOutput struct {
	OK     bool   `json:"ok"`
	Path   string `json:"path"`
	Action string `json:"action"`
	Next   string `json:"next"`
}

type setupErrorOutput struct {
	OK    bool      `json:"ok"`
	Error *errorOut `json:"error"`
	Next  string    `json:"next,omitempty"`
}

const setupScanNext = "These are guesses from the build files. Check them against the project's README, scripts and CI, add what they miss (integration tests, linters, builds), write the proposal to a file outside .redpact/ and run `redpact setup check <file>`."

var setupErrorNext = map[setup.Code]string{
	setup.NoWorktree:      "Run redpact inside the git repository you are setting up.",
	setup.SettingsInvalid: "Fix the proposal as error.message says, then check it again.",
	setup.NotSupported:    "Leave out out-of-process tests for now; to start the app for a test, name it with uses (`redpact guide setup`).",
	setup.NotChecked:      "Run `redpact setup check` on exactly this file first.",
	setup.CheckFailed:     "Read the last `redpact setup check` result: fix the proposal and check again, or pass --accept-failed only if the user agreed to keep failing tests.",
	setup.SettingsExist:   "The repository already has settings. Pass --replace only if the user asked to replace them.",
}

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
		printJSON(env, setupErrorOutput{
			Error: &errorOut{Code: "proposal_unreadable", Message: err.Error()},
			Next:  "Write the proposed settings to a file and pass its path.",
		})
		return ExitInput
	}
	if sub == "check" {
		return setupCheck(ctx, env, file, content)
	}
	return setupApply(ctx, env, content, flags["--accept-failed"], flags["--replace"])
}

func setupScan(ctx context.Context, env Env) int {
	res, err := env.Setup.Scan(ctx, env.Dir)
	if err != nil {
		return setupError(env, err)
	}
	out := setupScanOutput{
		OK:         true,
		Repo:       res.Root,
		Settings:   &connectSettings{Path: res.SettingsPath, Found: res.SettingsFound},
		Candidates: []setupTest{},
		Next:       setupScanNext,
	}
	if !res.SettingsFound {
		out.Next = "New settings run in a container by default. Set workspace.image to choose the image or workspace to null to run on the host. " + out.Next
	}
	for _, c := range res.Candidates {
		out.Candidates = append(out.Candidates, setupTest{Name: c.Name, Dir: c.Dir, Command: c.Command})
	}
	printJSON(env, out)
	return ExitPassed
}

func setupCheck(ctx context.Context, env Env, file string, content []byte) int {
	res, err := env.Setup.Check(ctx, setup.CheckRequest{
		Dir:      env.Dir,
		Content:  content,
		Env:      env.Environ,
		Observer: stderrObserver{w: env},
	})
	if err != nil {
		return setupError(env, err)
	}
	out := setupCheckOutput{OK: true, Repo: res.Root, State: string(res.State), Tests: []checkedTest{}, Warnings: nonNil(res.Warnings)}
	for _, t := range res.Tests {
		out.Tests = append(out.Tests, checkedTest{
			Name: t.Name, Dir: t.Dir, Command: t.Command, Result: string(t.Status),
			ExitCode: t.ExitCode, Detail: t.Detail, LogTail: t.LogTail,
		})
	}
	switch res.State {
	case setup.Passed:
		out.Next = fmt.Sprintf("Show the user the proposed settings and this result, and ask whether to write them. Only after they agree, run `redpact setup apply %s`.", file)
	case setup.Failing:
		out.Next = fmt.Sprintf("Some tests failed. If a command is wrong, fix the proposal and check again. If the code itself fails, show the user which tests fail and why; only if they agree to keep those tests, run `redpact setup apply %s --accept-failed`.", file)
	default:
		out.Next = "Some commands could not run: not found, not executable, timed out or canceled. Fix the proposal, or ask the user to install what is missing, then check again."
	}
	printJSON(env, out)
	if res.State == setup.Passed {
		return ExitPassed
	}
	return ExitFailed
}

func setupApply(ctx context.Context, env Env, content []byte, acceptFailed, replace bool) int {
	res, err := env.Setup.Apply(ctx, setup.ApplyRequest{Dir: env.Dir, Content: content, AcceptFailed: acceptFailed, Replace: replace})
	if err != nil {
		return setupError(env, err)
	}
	printJSON(env, setupApplyOutput{
		OK:     true,
		Path:   res.Path,
		Action: string(res.Action),
		Next:   "Commit .redpact/settings.json. From now on run `redpact test`.",
	})
	return ExitPassed
}

func setupError(env Env, err error) int {
	var serr *setup.Error
	if errors.As(err, &serr) {
		printJSON(env, setupErrorOutput{
			Error: &errorOut{Code: string(serr.Code), Message: serr.Err.Error()},
			Next:  setupErrorNext[serr.Code],
		})
		return ExitInput
	}
	printJSON(env, setupErrorOutput{Error: &errorOut{Code: "internal", Message: err.Error()}})
	return ExitEnv
}

// stderrObserver streams a check's commands and output to stderr, keeping
// stdout for the JSON result.
type stderrObserver struct{ w Env }

func (o stderrObserver) TestStarted(name, command string) {
	fmt.Fprintf(o.w.Stderr, "redpact: checking %s: %s\n", name, command)
}

func (o stderrObserver) TestOutput(_ string, p []byte) {
	_, _ = o.w.Stderr.Write(p)
}

func (o stderrObserver) TestFinished(run runner.TestRun) {
	fmt.Fprintf(o.w.Stderr, "redpact: %s %s (exit %d)\n", run.Name, run.Status, run.ExitCode)
}
