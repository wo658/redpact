package merge

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/report"
)

// This file delivers work a person asked for as a pull request:
// Redpact itself pushes the branch with the user's Git credentials and
// opens the pull request with their signed-in gh. No agent pushes.

// Options says which ways of delivering a checkout's work can be offered.
type Options struct {
	// How is the way the settings offer first: merge or pr.
	How string
	PR  PROption
}

// PROption says whether a pull request can be opened, and on which remote.
type PROption struct {
	Available bool
	// Reason says why not, when it cannot.
	Reason string
	// Remote is origin's URL, to show before the first push.
	Remote string
}

// Options answers which ways of delivering a checkout's work the web UI
// offers, and which it picks first.
func (s *Service) Options(ctx context.Context, checkoutID string) (Options, error) {
	c, err := s.checkout(checkoutID)
	if err != nil {
		return Options{}, err
	}
	how := evidence.HowMerge
	if s.deps.DeliveryHow != nil {
		how = s.deps.DeliveryHow(ctx, c.Path)
	}
	remote, reason, err := s.prAvailable(ctx, c.Repo)
	if err != nil {
		return Options{}, &Error{Code: Internal, Err: err}
	}
	return Options{How: how, PR: PROption{Available: reason == "", Reason: reason, Remote: remote}}, nil
}

// prAvailable returns origin's URL and why a pull request cannot be opened
// from repo, "" when it can.
func (s *Service) prAvailable(ctx context.Context, repo string) (remote, reason string, err error) {
	remote, err = s.deps.Git.Remote(ctx, repo)
	if err != nil {
		return "", "", err
	}
	switch {
	case remote == "":
		return "", "the repository has no origin remote", nil
	case !strings.Contains(remote, "github.com"):
		return remote, "origin is not on GitHub: " + remote, nil
	case s.deps.GitHub == nil:
		return remote, "this runtime cannot open pull requests", nil
	}
	if err := s.deps.GitHub.Ready(ctx); err != nil {
		return remote, err.Error(), nil
	}
	return remote, "", nil
}

// requestPR checks what only a pull request needs and queues it.
func (s *Service) requestPR(ctx context.Context, c evidence.Checkout, ask Ask) (evidence.Delivery, error) {
	remote, reason, err := s.prAvailable(ctx, c.Repo)
	if err != nil {
		return evidence.Delivery{}, &Error{Code: Internal, Err: err}
	}
	if reason != "" {
		return evidence.Delivery{}, refuse(PRUnavailable, "%s", reason)
	}
	// Redpact never pushes to a URL the person was not shown.
	if ask.Remote != remote {
		return evidence.Delivery{}, refuse(RemoteChanged, "the request names %q, but origin is %q", ask.Remote, remote)
	}
	base, err := s.deps.Git.Fetch(ctx, c.Repo, ask.Into)
	if err != nil {
		return evidence.Delivery{}, refuse(PRUnavailable, "origin cannot be fetched: %v", err)
	}
	if base == "" {
		return evidence.Delivery{}, refuse(Invalid, "origin has no branch %q", ask.Into)
	}
	j := job{checkout: c, how: evidence.HowPR, into: ask.Into, autoResolve: ask.AutoResolve}
	version := ask.Version
	return s.accept(ctx, j, func(r report.Report, now evidence.SourceState, at time.Time) (report.Report, error) {
		want := evidence.Delivery{State: evidence.DeliveryQueued, How: evidence.HowPR, Into: ask.Into}
		return report.RequestDelivery(r, version, now, want, at)
	})
}

// pullRequestConflict is the change request a conflict with origin's
// branch leaves for the checkout's own agent.
func pullRequestConflict(into string, paths []string) string {
	return fmt.Sprintf("Merging origin/%[1]s into this branch conflicts in: %[2]s. Fetch origin, merge origin/%[1]s into this branch, resolve the conflicts, commit, run `redpact test --full` and submit a new summary; a person then decides on it again.", into, strings.Join(paths, ", "))
}

// pullRequest runs the pull request steps: check the request holds, try
// origin's branch against the work, resolve a conflict on the branch,
// push and open or update the pull request.
func (r *delivery) pullRequest(ctx context.Context) evidence.Delivery {
	git, c, into := r.deps.Git, r.job.checkout, r.job.into

	// 1. The delivery must still be what the person asked for.
	if refused := r.holds(ctx); refused != nil {
		return *refused
	}
	head := r.d.Head

	// 2. Try origin's branch against the work in the merge worktree.
	base, err := git.Fetch(ctx, c.Repo, into)
	if err != nil {
		return r.failed(evidence.ReasonPushFailed, "git fetch origin %s: %v", into, err)
	}
	if base == "" {
		return r.failed(evidence.ReasonInternal, "origin has no branch %s any more", into)
	}
	r.prepared = true
	if err := git.MergeWorktree(ctx, c.Repo, r.path, head); err != nil {
		return r.internal(err)
	}
	conflicts, err := git.Merge(ctx, c.Repo, r.path, base)
	if err != nil {
		return r.internal(err)
	}

	// 3. A conflict is resolved on the branch before anything is pushed.
	if len(conflicts) > 0 {
		r.d.Conflicts = conflicts
		if !r.job.autoResolve {
			stopped := r.d
			stopped.State, stopped.Reason = evidence.DeliveryConflict, evidence.ReasonConflict
			return stopped
		}
		resolved, refused := r.resolveOnBranch(ctx, conflicts)
		if refused != nil {
			return *refused
		}
		head = resolved
		r.d.Head = head
	}

	// 4. Push, never forced: a remote branch with commits the head lacks
	// is for a person to sort out.
	remote, err := git.Fetch(ctx, c.Repo, c.Branch)
	if err != nil {
		return r.failed(evidence.ReasonPushFailed, "git fetch origin %s: %v", c.Branch, err)
	}
	if remote != "" {
		if has, err := git.IsAncestor(ctx, c.Repo, remote, head); err != nil {
			return r.internal(err)
		} else if !has {
			return r.failed(evidence.ReasonRemoteDiverged, "origin/%s has commits that %s lacks", c.Branch, shortSHA(head))
		}
	}
	if err := git.Push(ctx, c.Repo, head, c.Branch); err != nil {
		return r.failed(evidence.ReasonPushFailed, "%v", err)
	}

	// 5. Open the pull request, or tell the open one about this version.
	url, err := r.openPR(ctx, base, head)
	if err != nil {
		return r.failed(evidence.ReasonGHFailed, "%v", err)
	}
	done := r.d
	done.State, done.URL, done.Commit = evidence.DeliveryPROpen, url, ""
	return done
}

// resolveOnBranch lets the merge agent resolve the conflicts, commits the
// merge on the work and moves the checkout's worktree to it, which carries
// the delivery along. It returns the new head, or why it
// was refused.
func (r *delivery) resolveOnBranch(ctx context.Context, conflicts []string) (string, *evidence.Delivery) {
	git, c, into := r.deps.Git, r.job.checkout, r.job.into
	fail := func(reason evidence.DeliveryReason, format string, args ...any) (string, *evidence.Delivery) {
		refused := r.failed(reason, format, args...)
		return "", &refused
	}
	if refused := r.resolve(ctx, conflicts); refused != nil {
		return "", refused
	}
	// The worktree takes the resolution by a fast-forward, which changes
	// nobody's uncommitted work.
	dirty, err := git.Dirty(ctx, c.Path)
	if err != nil {
		return fail(evidence.ReasonInternal, "%v", err)
	}
	if dirty {
		return fail(evidence.ReasonTargetDirty, "%s has uncommitted changes, so it cannot take the resolved merge with origin/%s", c.Path, into)
	}
	commit, err := git.CommitMerge(ctx, c.Repo, r.path, fmt.Sprintf("Merge remote-tracking branch 'origin/%s' into %s", into, c.Branch))
	if err != nil {
		return fail(evidence.ReasonInternal, "%v", err)
	}
	if err := git.FastForward(ctx, c.Path, commit); err != nil {
		return fail(evidence.ReasonTargetDirty, "%s could not be fast-forwarded to the resolved merge: %v", c.Path, err)
	}
	if _, err := r.store(context.WithoutCancel(ctx), c.ID, func(rep report.Report, _ evidence.SourceState, at time.Time) (report.Report, error) {
		return report.Carried(rep, commit, at), nil
	}); err != nil {
		return fail(evidence.ReasonInternal, "%v", err)
	}
	return commit, nil
}

// openPR opens the pull request for the branch, or comments on the open
// one, and returns its URL.
func (r *delivery) openPR(ctx context.Context, base, head string) (string, error) {
	gh, c := r.deps.GitHub, r.job.checkout
	stored, _, err := r.deps.Reports.Stored(ctx, c.ID)
	if err != nil {
		return "", err
	}
	body := report.PullRequestBody(stored)
	url, err := gh.FindPR(ctx, c.Repo, c.Branch)
	if err != nil {
		return "", err
	}
	if url != "" {
		return url, gh.Comment(ctx, c.Repo, url, fmt.Sprintf("Redpact pushed %s for version %d of the work report.\n\n%s", shortSHA(head), stored.Version, body))
	}
	title, err := r.deps.Git.FirstSubject(ctx, c.Repo, base, head)
	if err != nil || title == "" {
		title = c.Branch
	}
	return gh.CreatePR(ctx, c.Repo, r.job.into, c.Branch, title, body)
}

// Follow asks GitHub about every open pull request and closes the
// delivery of one that was merged or closed.
func (s *Service) Follow(ctx context.Context) {
	if s.deps.GitHub == nil {
		return
	}
	for _, c := range s.deps.Checkouts.List() {
		if c.Repo == "" {
			continue
		}
		// It runs every minute, so it reads no worktree: an open pull
		// request stands for the version it delivered whatever the
		// worktree holds now.
		stored, err := s.deps.Reports.Saved(c.ID)
		if err != nil {
			continue
		}
		d := report.Standing(stored, evidence.SourceState{})
		if d.State != evidence.DeliveryPROpen || d.URL == "" {
			continue
		}
		status, err := s.deps.GitHub.View(ctx, c.Repo, d.URL)
		if err != nil || (status.State != PRMerged && status.State != PRClosed) {
			continue
		}
		// Best effort: one that cannot be changed is followed next time.
		_, _ = s.store(ctx, c.ID, func(r report.Report, _ evidence.SourceState, at time.Time) (report.Report, error) {
			// The pull request may have been replaced meanwhile.
			if r.Delivery == nil || r.Delivery.State != evidence.DeliveryPROpen || r.Delivery.URL != d.URL {
				return r, nil
			}
			next := *r.Delivery
			if status.State == PRMerged {
				next.State, next.Commit = evidence.DeliveryMerged, status.MergeCommit
				return report.Landed(r, next, at), nil
			}
			next.State, next.Reason, next.Detail = evidence.DeliveryFailed, evidence.ReasonPRClosed, "the pull request was closed without merging"
			return report.SetDelivery(r, next, at), nil
		})
	}
}

// shortSHA is a commit as people read it.
func shortSHA(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}
