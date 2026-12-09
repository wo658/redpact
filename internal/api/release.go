package api

import (
	"context"
	"net/http"

	"github.com/wo658/redpact/internal/runner"
)

// Releaser removes the workspace volume of the worktree holding a folder;
// *runner.Sweeper is one. The runtime's own sweeper knows which runs are
// under way, so a release never pulls a volume from under one.
type Releaser interface {
	Release(ctx context.Context, dir string) (runner.Released, error)
}

// ReleaseOutput is the answer to releasing a worktree's workspace volume.
// The runtime sends it and `redpact release` prints it as it is.
type ReleaseOutput struct {
	OK         bool             `json:"ok"`
	Worktree   string           `json:"worktree,omitempty"`
	CheckoutID string           `json:"checkoutId,omitempty"`
	Containers *[]string        `json:"containers,omitempty"`
	Volumes    *[]string        `json:"volumes,omitempty"`
	Failed     []ReleaseFailure `json:"failed,omitempty"`
	Error      *Problem         `json:"error,omitempty"`
	Next       string           `json:"next,omitempty"`
}

// ReleaseFailure is a container or volume a release could not remove.
type ReleaseFailure struct {
	Name    string `json:"name"`
	Message string `json:"message"`
}

// ReleaseCodes are the error codes a release answers with.
var ReleaseCodes = []string{string(runner.ReleaseNoWorktree), string(runner.GitMissing), string(runner.ReleaseBusy), string(runner.ReleasePartial), string(runner.ReleaseEngineFailed), "internal"}

var releaseRefusals = refusals{other: http.StatusInternalServerError, codes: map[string]refusal{
	string(runner.ReleaseNoWorktree):   {http.StatusBadRequest, "Run redpact release inside the worktree whose volume you want to release."},
	string(runner.GitMissing):          {http.StatusServiceUnavailable, GitMissingNext},
	string(runner.ReleaseBusy):         {http.StatusConflict, "Wait for the run to end, then run `redpact release` again."},
	string(runner.ReleasePartial):      {0, "Some of the worktree's containers or volumes could not be removed (see failed). Run `redpact release` again; if it keeps failing, tell the user."},
	string(runner.ReleaseEngineFailed): {http.StatusServiceUnavailable, "Ask the user to start Docker, then run `redpact release` again."},
}}

func (h *handler) release(w http.ResponseWriter, r *http.Request) {
	c, ok := h.checkoutAt(w, r)
	if !ok {
		return
	}
	if h.Releaser == nil {
		writeJSON(w, http.StatusServiceUnavailable, ReleaseOutput{Error: &Problem{Code: "internal", Message: "this runtime cannot release workspace volumes"}})
		return
	}
	// Once started, removals finish whether or not the client waits.
	status, out := releaseAnswer(h.Releaser.Release(context.WithoutCancel(r.Context()), c.Path))
	writeJSON(w, status, out)
}

// releaseAnswer turns a release into its HTTP status and answer.
func releaseAnswer(got runner.Released, err error) (int, ReleaseOutput) {
	if err == nil {
		next := "Released this worktree's workspace volume. A later `redpact test` here starts from a fresh copy."
		if len(got.Volumes) == 0 {
			next = "This worktree has no workspace volume; nothing to release."
		}
		return http.StatusOK, ReleaseOutput{OK: true, Worktree: got.Worktree, CheckoutID: got.Checkout, Containers: list(got.Containers), Volumes: list(got.Volumes), Next: next}
	}
	status, problem, next := coded(releaseRefusals, err, func(e *runner.ReleaseError) (string, error) { return string(e.Code), e.Err })
	out := ReleaseOutput{Error: problem, Next: next}
	if problem.Code == string(runner.ReleasePartial) {
		// Say what went as well as what did not.
		out.Worktree, out.CheckoutID = got.Worktree, got.Checkout
		out.Containers, out.Volumes = list(got.Containers), list(got.Volumes)
		for _, f := range got.Failed {
			out.Failed = append(out.Failed, ReleaseFailure{Name: f.Name, Message: f.Err.Error()})
		}
	}
	return status, out
}

// list keeps an empty list in the output as [].
func list[T any](items []T) *[]T {
	if items == nil {
		items = []T{}
	}
	return &items
}

// Release removes the workspace volume of the worktree holding dir,
// through its checkout as the web does. A release the runtime refused is
// an answer, not an error: its Error says why.
func (c Client) Release(ctx context.Context, dir string) (ReleaseOutput, error) {
	co, refused, err := c.checkoutOf(ctx, dir)
	if err != nil || refused != nil {
		return ReleaseOutput{Error: refused, Next: releaseRefusals.next(refused)}, err
	}
	return ask[ReleaseOutput](ctx, c, http.MethodPost, checkoutPath(co.ID)+":release", nil)
}
