package report

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/evidence"
)

// This file delivers work a person asked for as a pull request:
// Redpact itself pushes the branch with the user's Git credentials and
// opens the pull request with their signed-in gh. No agent pushes.

// Options says which ways of delivering a checkout's work can be offered.
type Options struct {
	// How is the way the settings offer first: merge or pr.
	How evidence.How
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
func (s *Merger) Options(ctx context.Context, checkoutID string) (Options, error) {
	c, err := s.checkout(checkoutID)
	if err != nil {
		return Options{}, err
	}
	how := evidence.HowMerge
	if s.deps.DeliveryHow != nil {
		how = evidence.How(s.deps.DeliveryHow(ctx, c.Path))
	}
	remote, reason, err := s.prAvailable(ctx, c.Repo)
	if err != nil {
		return Options{}, &MergeError{Code: Internal, Err: err}
	}
	return Options{How: how, PR: PROption{Available: reason == "", Reason: reason, Remote: remote}}, nil
}

// prAvailable returns origin's URL and why a pull request cannot be opened
// from repo, "" when it can.
func (s *Merger) prAvailable(ctx context.Context, repo string) (remote, reason string, err error) {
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
func (s *Merger) requestPR(ctx context.Context, c evidence.Checkout, ask Ask) (evidence.Delivery, error) {
	remote, reason, err := s.prAvailable(ctx, c.Repo)
	if err != nil {
		return evidence.Delivery{}, &MergeError{Code: Internal, Err: err}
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
		return evidence.Delivery{}, refuse(MergeInvalid, "origin has no branch %q", ask.Into)
	}
	// Whether a merge agent takes part is the settings' call, read when the
	// delivery is worked on.
	j := job{checkout: c, how: evidence.HowPR, into: ask.Into}
	version := ask.Version
	return s.accept(ctx, j, func(r Report, now evidence.SourceState, at time.Time) (Report, error) {
		want := evidence.Delivery{State: evidence.DeliveryStateQueued, How: evidence.HowPR, Into: ask.Into}
		return RequestDelivery(r, version, ask.Head, now, want, at)
	})
}

// baseRequest is the change request a branch without origin's target
// leaves for the checkout's own agent.
func baseRequest(into, base string) string {
	return fmt.Sprintf("A pull request is opened only from a branch that holds origin/%[1]s (%[2]s). Fetch origin, merge origin/%[1]s into this branch, resolve any conflicts, commit, run `redpact test --full` and submit a new summary; a person then decides on it again.", into, shortSHA(base))
}

// pullRequest runs the pull request steps: check the request holds and
// that the head already holds origin's branch, push it and open or update
// the pull request. A head that lacks origin's branch goes back to the
// branch's own agent, which merges it in where its tests run. When the
// settings want conflicts reviewed, Redpact merges and tests it instead:
// what a merge agent wrote waits for a person, and only a merge nobody had
// to write code for is pushed at once.
func (r *delivery) pullRequest(ctx context.Context) evidence.Delivery {
	git, c, into := r.deps.Git, r.job.checkout, r.job.into

	// 1. The delivery must still be what the person asked for.
	if refused := r.holds(ctx); refused != nil {
		return *refused
	}
	head := r.d.Head

	// A remote branch with commits the head lacks is for a person to sort
	// out, before anything is merged.
	remote, err := git.Fetch(ctx, c.Repo, c.Branch)
	if err != nil {
		return r.failed(evidence.DeliveryReasonPushFailed, "git fetch origin %s: %v", c.Branch, err)
	}
	if remote != "" {
		if has, err := git.IsAncestor(ctx, c.Repo, remote, head); err != nil {
			return r.internal(err)
		} else if !has {
			return r.failed(evidence.DeliveryReasonRemoteDiverged, "origin/%s has commits that %s lacks", c.Branch, shortSHA(head))
		}
	}

	// 2. The head must hold origin's branch as it is now.
	base, err := git.Fetch(ctx, c.Repo, into)
	if err != nil {
		return r.failed(evidence.DeliveryReasonPushFailed, "git fetch origin %s: %v", into, err)
	}
	if base == "" {
		return r.failed(evidence.DeliveryReasonInternal, "origin has no branch %s any more", into)
	}
	r.base = base
	if has, err := git.IsAncestor(ctx, c.Repo, base, head); err != nil {
		return r.internal(err)
	} else if !has {
		if !r.job.review {
			return r.failed(evidence.DeliveryReasonBaseNotMerged, "%s does not hold origin/%s at %s", shortSHA(head), into, shortSHA(base))
		}
		r.job.autoResolve = true
		written, refused := r.combine(ctx, base)
		if refused != nil {
			return *refused
		}
		next := r.bringIn(ctx, base, written)
		if next.State != evidence.DeliveryStatePushing {
			return next
		}
		head = next.Head
	}

	// 3. Push, never forced.
	if err := git.Push(ctx, c.Repo, head, c.Branch); err != nil {
		return r.failed(evidence.DeliveryReasonPushFailed, "%v", err)
	}

	// 4. Open the pull request, or tell the open one about this version.
	url, err := r.openPR(ctx, base, head)
	if err != nil {
		return r.failed(evidence.DeliveryReasonGHFailed, "%v", err)
	}
	done := r.d
	done.State, done.URL, done.Commit = evidence.DeliveryStatePROpen, url, ""
	return done
}

// openPR opens the pull request for the branch, or comments on the open
// one, and returns its URL.
func (r *delivery) openPR(ctx context.Context, base, head string) (string, error) {
	gh, c := r.deps.GitHub, r.job.checkout
	stored, err := r.deps.Reports.Saved(c.ID)
	if err != nil {
		return "", err
	}
	body := PullRequestBody(stored)
	url, err := gh.FindPR(ctx, c.Repo, c.Branch)
	if err != nil {
		return "", err
	}
	if url != "" {
		pushed := "Redpact pushed " + shortSHA(head)
		if stored.Version > 0 {
			pushed += fmt.Sprintf(" for version %d of the work report", stored.Version)
		}
		return url, gh.Comment(ctx, c.Repo, url, pushed+".\n\n"+body)
	}
	title, err := r.deps.Git.FirstSubject(ctx, c.Repo, base, head)
	if err != nil || title == "" {
		title = c.Branch
	}
	return gh.CreatePR(ctx, c.Repo, r.job.into, c.Branch, title, body)
}

// FollowEvery is how often open pull requests are asked about.
const FollowEvery = time.Minute

// FollowEach runs Follow on every tick until ctx ends.
func (s *Merger) FollowEach(ctx context.Context, tick <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick:
			s.Follow(ctx)
		}
	}
}

// Follow asks GitHub about every open pull request and closes the
// delivery of one that was merged or closed.
func (s *Merger) Follow(ctx context.Context) {
	if s.deps.GitHub == nil {
		return
	}
	// It runs every minute, so it reads no worktree: the checkouts are as
	// memory has them, and an open pull request stands for the version it
	// delivered whatever the worktree holds now.
	for _, c := range s.deps.Checkouts.Known() {
		if c.Repo == "" {
			continue
		}
		stored, err := s.deps.Reports.Saved(c.ID)
		if err != nil {
			continue
		}
		d := Standing(stored, evidence.SourceState{})
		if d.State != evidence.DeliveryStatePROpen || d.URL == "" {
			continue
		}
		status, err := s.deps.GitHub.View(ctx, c.Repo, d.URL)
		if err != nil || (status.State != PRMerged && status.State != PRClosed) {
			continue
		}
		// Best effort: one that cannot be changed is followed next time.
		_, _ = s.note(ctx, c.ID, func(r Report, at time.Time) (Report, error) {
			// The pull request may have been replaced meanwhile.
			if r.Delivery == nil || r.Delivery.State != evidence.DeliveryStatePROpen || r.Delivery.URL != d.URL {
				return r, nil
			}
			next := *r.Delivery
			if status.State == PRMerged {
				next.State, next.Commit = evidence.DeliveryStateMerged, status.MergeCommit
				return Landed(r, next, at), nil
			}
			next.State, next.Reason, next.Detail = evidence.DeliveryStateFailed, evidence.DeliveryReasonPRClosed, "the pull request was closed without merging"
			return SetDelivery(r, next, at), nil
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
