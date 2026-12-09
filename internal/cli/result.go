package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/runner"
)

// Reporter reads and submits work reports through the runtime, which
// answers with what `redpact result` prints.
type Reporter interface {
	Result(ctx context.Context, req api.ResultRequest) (api.ResultOutput, error)
}

// RuntimeReporter asks the runtime, which keeps the work reports.
type RuntimeReporter struct {
	Connect Connect
}

func (r RuntimeReporter) Result(ctx context.Context, req api.ResultRequest) (api.ResultOutput, error) {
	client, err := r.Connect(ctx)
	if err != nil {
		return api.ResultOutput{}, err
	}
	return client.Result(ctx, req)
}

func result(ctx context.Context, args []string, env Env) int {
	req := api.ResultRequest{Dir: env.Dir}
	var file string
	for i := 0; i < len(args); i++ {
		name, value, inline := strings.Cut(args[i], "=")
		if name != "--summary" && name != "--summary-file" {
			fmt.Fprintf(env.Stderr, "redpact result: unexpected argument %q\n%s\n", args[i], usage)
			return ExitInput
		}
		if !inline {
			if i+1 >= len(args) {
				fmt.Fprintf(env.Stderr, "redpact result: %s needs a value\n%s\n", name, usage)
				return ExitInput
			}
			i++
			value = args[i]
		}
		if req.Submit {
			fmt.Fprintf(env.Stderr, "redpact result: pass --summary or --summary-file once, not both\n%s\n", usage)
			return ExitInput
		}
		req.Submit = true
		if name == "--summary" {
			req.Summary = value
		} else {
			file = value
		}
	}
	if file != "" {
		// The file is in the caller's sandbox, which the runtime may not
		// read, so its text travels instead.
		if !filepath.IsAbs(file) {
			file = filepath.Join(env.Dir, file)
		}
		data, err := env.ReadFile(file)
		if err != nil {
			printJSON(env, api.ResultOutput{
				Error: &api.Problem{Code: "invalid_request", Message: fmt.Sprintf("cannot read the summary file: %v", err)},
				Next:  api.WithStyle("Write the report to a file and pass its path: "+api.SummaryHint+".", env.reportStyle(ctx)),
			})
			return ExitInput
		}
		req.Summary, req.File = string(data), filepath.Base(file)
	}
	if env.Reporter == nil {
		printJSON(env, api.ResultOutput{Error: &api.Problem{Code: "internal", Message: "reports are not available in this build"}})
		return ExitEnv
	}
	out, err := env.Reporter.Result(ctx, req)
	if err != nil && (ctx.Err() != nil || errors.Is(err, context.Canceled)) {
		printJSON(env, api.ResultOutput{
			Error: &api.Problem{Code: "interrupted", Message: "interrupted while waiting for the runtime"},
			Next:  "Run `redpact result` again to see whether the summary was stored.",
		})
		return ExitInterrupted
	}
	if err != nil {
		out = api.ResultOutput{Error: unreached(err, api.ResultCodes)}
	}
	printJSON(env, out)
	return exitOf(out.Error)
}

// unreached is the error of a runtime that could not be reached or
// started, keeping a code the command's schema lists.
func unreached(err error, codes []string) *api.Problem {
	code := "internal"
	var coded interface{ ErrorCode() string }
	if errors.As(err, &coded) && slices.Contains(codes, coded.ErrorCode()) {
		code = coded.ErrorCode()
	}
	return &api.Problem{Code: code, Message: err.Error()}
}

// exitOf is the exit code of an answer with problem: 0 without one, 3 for
// a code that means an environment problem, 2 for the rest.
func exitOf(problem *api.Problem) int {
	if problem == nil {
		return ExitPassed
	}
	return exitFor(runner.Code(problem.Code))
}
