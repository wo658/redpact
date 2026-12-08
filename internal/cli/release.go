package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/wo658/redpact/internal/runner"
)

// Releaser removes the workspace volume of the worktree holding a folder.
type Releaser interface {
	Release(ctx context.Context, dir string) (runner.Released, error)
}

// releaseOutput follows schema/release-output.schema.json.
type releaseOutput struct {
	OK         bool      `json:"ok"`
	Worktree   string    `json:"worktree,omitempty"`
	CheckoutID string    `json:"checkoutId,omitempty"`
	Containers *[]string `json:"containers,omitempty"`
	Volumes    *[]string `json:"volumes,omitempty"`
	Failed     []failure `json:"failed,omitempty"`
	Error      *errorOut `json:"error,omitempty"`
	Next       string    `json:"next,omitempty"`
}

type failure struct {
	Name    string `json:"name"`
	Message string `json:"message"`
}

// releaseCodes are the error codes release-output.schema.json lists.
var releaseCodes = []string{string(runner.ReleaseNoWorktree), string(runner.ReleaseBusy), string(runner.ReleasePartial), string(runner.ReleaseEngineFailed), "internal"}

var releaseNext = map[runner.ReleaseCode]string{
	runner.ReleaseNoWorktree:   "Run redpact release inside the worktree whose volume you want to release.",
	runner.ReleaseBusy:         "Wait for the run to end, then run `redpact release` again.",
	runner.ReleasePartial:      "Some of the worktree's containers or volumes could not be removed (see failed). Run `redpact release` again; if it keeps failing, tell the user.",
	runner.ReleaseEngineFailed: "Ask the user to start Docker, then run `redpact release` again.",
}

// release removes the worktree's workspace volume: the
// agent says it is done, so the disk is freed now rather than after 7 days.
func release(ctx context.Context, args []string, env Env) int {
	if len(args) > 0 {
		fmt.Fprintf(env.Stderr, "redpact release: unexpected argument %q\n%s\n", args[0], usage)
		return ExitInput
	}
	if env.Releaser == nil {
		writeReleaseJSON(env, releaseOutput{Error: &errorOut{Code: "internal", Message: "releasing needs Redpact's data folder, which this machine does not have"}})
		return ExitEnv
	}
	got, err := env.Releaser.Release(ctx, env.Dir)
	if err != nil {
		var serr *runner.ReleaseError
		if !errors.As(err, &serr) {
			writeReleaseJSON(env, releaseOutput{Error: &errorOut{Code: "internal", Message: err.Error()}})
			return ExitEnv
		}
		out := releaseOutput{Error: &errorOut{Code: string(serr.Code), Message: serr.Err.Error()}, Next: releaseNext[serr.Code]}
		if serr.Code == runner.ReleasePartial {
			// Say what went as well as what did not.
			out.Worktree, out.CheckoutID = got.Worktree, got.Checkout
			out.Containers, out.Volumes = list(got.Containers), list(got.Volumes)
			for _, f := range got.Failed {
				out.Failed = append(out.Failed, failure{Name: f.Name, Message: f.Err.Error()})
			}
		}
		writeReleaseJSON(env, out)
		if serr.Code == runner.ReleaseNoWorktree {
			return ExitInput
		}
		return ExitEnv
	}
	next := "Released this worktree's workspace volume. A later `redpact test` here starts from a fresh copy."
	if len(got.Volumes) == 0 {
		next = "This worktree has no workspace volume; nothing to release."
	}
	writeReleaseJSON(env, releaseOutput{OK: true, Worktree: got.Worktree, CheckoutID: got.Checkout, Containers: list(got.Containers), Volumes: list(got.Volumes), Next: next})
	return ExitPassed
}

// list keeps an empty list in the output as [].
func list(names []string) *[]string {
	if names == nil {
		names = []string{}
	}
	return &names
}

func writeReleaseJSON(env Env, out releaseOutput) {
	enc := json.NewEncoder(env.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(out); err != nil {
		fmt.Fprintf(env.Stderr, "redpact: cannot write output: %v\n", err)
	}
}
