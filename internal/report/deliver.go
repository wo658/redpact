package report

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/agent"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/runner"
)

// deliver works one accepted delivery through its steps and stores
// how it ended.
func (s *Merger) deliver(j job) {
	if j.how == evidence.HowMerge && s.ctx.Err() != nil {
		return // Leave waiting requests in their original queue order.
	}
	// What is stored outlives a canceled delivery.
	keep := context.WithoutCancel(s.ctx)
	id, repo := j.checkout.ID, j.checkout.Repo
	j.review = s.deps.ReviewConflicts != nil && s.deps.ReviewConflicts(keep, j.checkout.Path)

	working := evidence.DeliveryStateMerging
	if j.how == evidence.HowPR {
		working = evidence.DeliveryStatePushing
	}
	d, err := s.note(keep, id, func(r Report, at time.Time) (Report, error) {
		if r.Delivery == nil {
			return r, fmt.Errorf("checkout %s has no delivery to work on", id)
		}
		next := *r.Delivery
		next.State = working
		next.AutoResolve = j.autoResolve
		return SetDelivery(r, next, at), nil
	})
	if err != nil {
		// Without a stored delivery there is nothing to tell anyone.
		return
	}

	run := &delivery{Merger: s, job: j, path: s.path(repo), d: d}
	var end evidence.Delivery
	if j.how == evidence.HowPR {
		end = run.pullRequest(s.ctx)
	} else {
		end = run.steps(s.ctx)
	}
	landed := end.State == evidence.DeliveryStateMerged || end.State == evidence.DeliveryStatePROpen || end.State == evidence.DeliveryStateResolved
	if s.ctx.Err() != nil && !landed {
		if j.how == evidence.HowMerge {
			return // Recovery checks the target before retrying this attempt.
		}
		end = run.failed(evidence.DeliveryReasonCanceled, "the runtime stopped during the delivery")
	}
	if end.State != evidence.DeliveryStateMerged && run.prepared {
		// A failed attempt leaves nothing behind. Best effort: the next delivery resets the worktree anyway.
		_ = s.deps.Git.CleanMerge(keep, repo, run.path)
	}

	_, _ = s.note(keep, id, func(r Report, at time.Time) (Report, error) {
		switch end.State {
		case evidence.DeliveryStateMerged, evidence.DeliveryStatePROpen:
			return Landed(r, end, at), nil
		case evidence.DeliveryStateResolved:
			// Stored with the move of the branch.
			return r, nil
		case evidence.DeliveryStateConflict:
			return Conflicted(r, end, conflictRequest(j.into, end.Conflicts), at), nil
		}
		switch end.Reason {
		case evidence.DeliveryReasonTestsFailed:
			return Conflicted(r, end, testsRequest(j.target(), run.broken), at), nil
		case evidence.DeliveryReasonBaseNotMerged:
			return Conflicted(r, end, baseRequest(j.into, run.base), at), nil
		}
		return SetDelivery(r, end, at), nil
	})
	if end.State == evidence.DeliveryStateMerged {
		// The target moved: other work may now be on it.
		s.Settle(keep)
	}
}

// conflictRequest is the change request a conflict leaves for the
// checkout's own agent.
func conflictRequest(into string, paths []string) string {
	return fmt.Sprintf("Merging this branch into %[1]s conflicts in: %[2]s. Merge %[1]s into this branch, resolve the conflicts, commit, run `redpact test --full` and submit a new summary; a person then decides on it again.", into, strings.Join(paths, ", "))
}

// testsRequest is the change request tests the merge broke leave for the
// checkout's own agent.
func testsRequest(into string, tests []string) string {
	return fmt.Sprintf("Merged into %[1]s, this branch fails tests that pass on %[1]s: %[2]s. Merge %[1]s into this branch, fix them, commit, run `redpact test --full` and submit a new summary; a person then decides on it again.", into, strings.Join(tests, ", "))
}

// delivery is one job on its way through the steps.
type delivery struct {
	*Merger
	job  job
	path string
	// d is the delivery as it was last stored.
	d evidence.Delivery
	// prepared is true once the merge worktree was touched.
	prepared bool
	// base is origin's target a pull request's head was checked against.
	base string
	// broken are the tests the merge broke in the last run on merged code;
	// notes what a merged delivery's detail says about that run.
	broken []string
	notes  []string
	// repaired is true once a merge agent changed code to fix them.
	repaired bool
}

// failed is the delivery ended without landing anything.
func (r *delivery) failed(reason evidence.DeliveryReason, format string, args ...any) evidence.Delivery {
	d := r.d
	d.State, d.Reason, d.Detail = evidence.DeliveryStateFailed, reason, fmt.Sprintf(format, args...)
	return d
}

func (r *delivery) internal(err error) evidence.Delivery {
	return r.failed(evidence.DeliveryReasonInternal, "%v", err)
}

// progress stores the delivery as it stands, so whoever watches sees it.
func (r *delivery) progress() {
	want := r.d
	// The stored report keeps its own times and version.
	_, _ = r.note(context.WithoutCancel(r.ctx), r.job.checkout.ID, func(rep Report, at time.Time) (Report, error) {
		return SetDelivery(rep, want, at), nil
	})
}

// steps merges until the work landed, was refused, or the target
// moved under it once too often.
func (r *delivery) steps(ctx context.Context) evidence.Delivery {
	for attempt := 1; ; attempt++ {
		end, moved := r.attempt(ctx)
		if !moved {
			return end
		}
		if attempt == MaxAttempts {
			return r.failed(evidence.DeliveryReasonTargetMoved, "%s moved while the merge was tested, %d times in a row", r.job.into, MaxAttempts)
		}
	}
}

// attempt is steps 1 to 5 once. moved is true when the target branch no
// longer points where the merge started, so everything must be done again.
func (r *delivery) attempt(ctx context.Context) (end evidence.Delivery, moved bool) {
	git, repo, into := r.deps.Git, r.job.checkout.Repo, r.job.into

	head := r.d.Head

	// 2. Merge the branch head into the tip of the target.
	tip, err := git.LocalBranch(ctx, repo, into)
	if err != nil {
		return r.internal(err), false
	}
	if tip == "" {
		return r.failed(evidence.DeliveryReasonInternal, "%s is not a local branch any more", into), false
	}
	has, err := git.IsAncestor(ctx, repo, head, tip)
	if err != nil {
		return r.internal(err), false
	}
	if !r.job.recovered || !has {
		if refused := r.holds(ctx); refused != nil {
			return *refused, false
		}
		// Asked here too, so a target that cannot be moved fails before the
		// tests rather than after them.
		if refused := r.targetDirty(ctx); refused != nil {
			return *refused, false
		}
	}
	if has {
		done := r.d
		done.State, done.Commit = evidence.DeliveryStateMerged, ""
		return done, false
	}
	written, refused := r.combine(ctx, tip)
	if refused != nil {
		return *refused, false
	}
	if written && r.job.review {
		return r.bringIn(ctx, tip, true), false
	}

	// 5. Commit the merge and move the target, if it is where step 2 read
	// it; 6. a checked-out target is fast-forwarded in its worktree.
	if refused := r.targetDirty(ctx); refused != nil {
		return *refused, false
	}
	commit, err := git.CommitMerge(ctx, repo, r.path, fmt.Sprintf("Merge branch '%s' into %s", r.job.checkout.Branch, into))
	if err != nil {
		return r.internal(err), false
	}
	worktree, err := git.BranchWorktree(ctx, repo, into)
	if err != nil {
		return r.internal(err), false
	}
	if worktree == "" {
		err = git.UpdateRef(ctx, repo, into, commit, tip)
	} else if now, _ := git.LocalBranch(ctx, repo, into); now != tip {
		return evidence.Delivery{}, true
	} else {
		err = git.FastForward(ctx, worktree, commit)
	}
	if err != nil {
		if now, _ := git.LocalBranch(ctx, repo, into); now != tip {
			return evidence.Delivery{}, true
		}
		if worktree != "" {
			// A file Git does not track there is in the way.
			return r.failed(evidence.DeliveryReasonTargetDirty, "%s is checked out at %s, which could not be fast-forwarded: %v", into, worktree, err), false
		}
		return r.internal(err), false
	}
	done := r.d
	done.State, done.Commit, done.Detail = evidence.DeliveryStateMerged, commit, strings.Join(r.notes, " ")
	return done, false
}

// combine merges the branch head into tip in the merge worktree and leaves
// it staged and tested there. written is true when a merge agent wrote code
// for it.
func (r *delivery) combine(ctx context.Context, tip string) (written bool, refused *evidence.Delivery) {
	git, repo, head := r.deps.Git, r.job.checkout.Repo, r.d.Head
	fail := func(err error) (bool, *evidence.Delivery) {
		failed := r.internal(err)
		return false, &failed
	}
	r.prepared = true
	if err := git.MergeWorktree(ctx, repo, r.path, tip); err != nil {
		return fail(err)
	}
	conflicts, err := git.Merge(ctx, repo, r.path, head)
	if err != nil {
		return fail(err)
	}

	// 3. The conflict policy.
	r.d.Conflicts = append([]string{}, conflicts...)
	if len(conflicts) > 0 {
		if !r.job.autoResolve {
			stopped := r.d
			stopped.State, stopped.Reason = evidence.DeliveryStateConflict, evidence.DeliveryReasonConflict
			return false, &stopped
		}
		if r.job.review {
			// Asked before the agent works for nothing.
			if refused := r.branchDirty(ctx); refused != nil {
				return false, refused
			}
		}
		if refused := r.resolve(ctx, conflicts); refused != nil {
			return false, refused
		}
	}

	// 4. Test the merged code unless it is the code the person read: the
	// target moved since the branch left it, or a merge agent wrote code.
	// Work without a report comes with no run a person read, so it is
	// always tested.
	r.notes, r.repaired = nil, false
	same, err := git.IsAncestor(ctx, repo, tip, head)
	if err != nil {
		return fail(err)
	}
	if !same || len(conflicts) > 0 || !r.reported() {
		if refused := r.test(ctx, tip); refused != nil {
			return false, refused
		}
		// 5. The tests took time; what lands must still be what was
		// asked for.
		if refused := r.holds(ctx); refused != nil {
			return false, refused
		}
	}
	return len(conflicts) > 0 || r.repaired, nil
}

// bringIn commits the merge combine left as one of tip into the checkout's
// branch and moves the branch, with its worktree, to it. The tree is the one
// that was tested; only the parents' order differs from landing it. With
// written it ends the delivery: a person reads the merge first. Otherwise
// the returned delivery goes on with the merge as its head.
func (r *delivery) bringIn(ctx context.Context, tip string, written bool) evidence.Delivery {
	git, repo, branch, head := r.deps.Git, r.job.checkout.Repo, r.job.checkout.Branch, r.d.Head
	if refused := r.branchDirty(ctx); refused != nil {
		return *refused
	}
	commit, err := git.CommitOnto(ctx, repo, r.path, head, tip, fmt.Sprintf("Merge branch '%s' into %s", r.job.target(), branch))
	if err != nil {
		return r.internal(err)
	}
	worktree, err := git.BranchWorktree(ctx, repo, branch)
	if err != nil {
		return r.internal(err)
	}
	if worktree == "" {
		err = git.UpdateRef(ctx, repo, branch, commit, head)
	} else {
		err = git.FastForward(ctx, worktree, commit)
	}
	if err != nil {
		if now, _ := git.LocalBranch(ctx, repo, branch); now != head {
			return r.failed(evidence.DeliveryReasonStale, "%s moved while %s was merged into it; read the report and ask again", branch, r.job.target())
		}
		return r.failed(evidence.DeliveryReasonUncommitted, "%s could not be moved to the merge with %s: %v", branch, r.job.target(), err)
	}

	next := r.d
	next.Head = commit
	if written {
		next.State, next.Commit, next.Detail = evidence.DeliveryStateResolved, commit, strings.Join(r.notes, " ")
	}
	// In one step, so a runtime that stops here never lands what nobody read.
	stored, err := r.store(context.WithoutCancel(ctx), r.job.checkout.ID, func(rep Report, now evidence.SourceState, at time.Time) (Report, error) {
		if now.Commit == commit {
			rep = BroughtIn(rep, head, now)
		}
		if written {
			return Resolved(rep, next, r.job.target(), at), nil
		}
		return SetDelivery(rep, next, at), nil
	})
	if err != nil {
		return r.internal(err)
	}
	r.d = stored
	return stored
}

// branchDirty refuses to move the checkout's branch while its worktree has
// changes that are not committed: whoever works there still does.
func (r *delivery) branchDirty(ctx context.Context) *evidence.Delivery {
	branch := r.job.checkout.Branch
	worktree, dirty, err := r.dirtyWorktree(ctx, branch)
	if err != nil {
		refused := r.internal(err)
		return &refused
	}
	if dirty {
		refused := r.failed(evidence.DeliveryReasonUncommitted, "%s has uncommitted changes at %s, so %s cannot be merged into it", branch, worktree, r.job.target())
		return &refused
	}
	return nil
}

// dirtyWorktree returns the worktree that has branch checked out, "" when
// none has, and whether it has uncommitted changes.
func (r *delivery) dirtyWorktree(ctx context.Context, branch string) (string, bool, error) {
	worktree, err := r.deps.Git.BranchWorktree(ctx, r.job.checkout.Repo, branch)
	if err != nil || worktree == "" {
		return "", false, err
	}
	dirty, err := r.deps.Git.Dirty(ctx, worktree)
	return worktree, dirty, err
}

// reported says whether the delivered work has a report: summaries count
// from version 1.
func (r *delivery) reported() bool { return r.d.Version > 0 }

// test runs the default tests on the merged code and, when the merge broke
// some, lets the merge agent fix them once. Tests that work without a report
// fails may never have passed on it, so they are its author's to fix, not the
// merge agent's. It returns the failed delivery, or nil when the merge may
// land.
func (r *delivery) test(ctx context.Context, tip string) *evidence.Delivery {
	tested, refused := r.runTests(ctx, tip)
	if refused != nil || len(r.broken) == 0 {
		return refused
	}
	if !r.job.autoResolve || !r.reported() {
		return r.testsFailed()
	}
	changed, refused := r.repair(ctx, tested)
	if refused != nil {
		return refused
	}
	if _, refused := r.runTests(ctx, tip); refused != nil || len(r.broken) > 0 {
		if refused != nil {
			return refused
		}
		return r.testsFailed()
	}
	if len(changed) > 0 {
		r.repaired = true
		r.notes = append([]string{fmt.Sprintf("The merge agent changed %s so that the merged code passes its tests.", strings.Join(changed, ", "))}, r.notes...)
	}
	return nil
}

// runTests records one run of the default tests in the merge worktree,
// compared with the target's tip, and notes what it broke and what it could
// not verify.
func (r *delivery) runTests(ctx context.Context, tip string) (evidence.Run, *evidence.Delivery) {
	git, repo := r.deps.Git, r.job.checkout.Repo
	fail := func(format string, args ...any) (evidence.Run, *evidence.Delivery) {
		refused := r.failed(evidence.DeliveryReasonInternal, format, args...)
		return evidence.Run{}, &refused
	}
	tree, err := git.Resolve(ctx, repo, tip+"^{tree}")
	if err != nil {
		return fail("%v", err)
	}
	queued, err := r.deps.Recorder.Queue(ctx, runner.RecordRequest{Dir: r.path, Env: r.deps.Env, Checkout: r.job.checkout.ID, Purpose: evidence.PurposeMerge})
	if err != nil {
		return fail("the merged code cannot be tested: %v", err)
	}
	r.d.RunID = queued.ID
	r.progress()
	tested, err := r.deps.Recorder.ExecuteOn(ctx, queued, r.deps.Env, &runner.Ref{Repo: repo, Branch: r.job.target(), Commit: tip, Tree: tree})
	if err != nil {
		return fail("%v", err)
	}
	if tested.Status != evidence.StatusFinished {
		return fail("the run on the merged code ended as %s", tested.Status)
	}
	broken, unverified := Broken(tested.Tests)
	r.broken, r.notes = broken, nil
	if len(unverified) > 0 {
		r.notes = []string{fmt.Sprintf("Not verified on the merged code, because it could not run in the merge worktree or fails on %s too: %s.", r.job.target(), strings.Join(unverified, ", "))}
	}
	return tested, nil
}

// testsFailed ends the delivery on the tests the merge broke.
func (r *delivery) testsFailed() *evidence.Delivery {
	refused := r.failed(evidence.DeliveryReasonTestsFailed, "the merged code fails tests that pass on %s: %s", r.job.target(), strings.Join(r.broken, ", "))
	return &refused
}

// repair lets one merge agent fix the tests the merge broke, then checks
// the worktree itself and stages what the agent changed. It returns the
// changed paths, or the failed delivery.
func (r *delivery) repair(ctx context.Context, tested evidence.Run) ([]string, *evidence.Delivery) {
	git, repo := r.deps.Git, r.job.checkout.Repo
	fail := func(reason evidence.DeliveryReason, format string, args ...any) ([]string, *evidence.Delivery) {
		refused := r.failed(reason, format, args...)
		return nil, &refused
	}
	req, err := r.agentRequest(ctx, r.job, nil)
	if err != nil {
		return fail(evidence.DeliveryReasonInternal, "%v", err)
	}
	// Merging or pushing, which the delivery goes back to afterwards.
	working := r.d.State
	req.Prompt = testsPrompt(r.job.checkout.Branch, r.job.target(), tested.Tests, r.broken)
	if refused := r.runAgent(ctx, req); refused != nil {
		return nil, refused
	}
	changed, err := git.Touched(ctx, repo, r.path)
	if err != nil {
		return fail(evidence.DeliveryReasonAgentFailed, "the merge worktree cannot be checked after the agent: %v", err)
	}
	marked, err := git.Markers(ctx, repo, r.path, changed)
	if err != nil {
		return fail(evidence.DeliveryReasonAgentFailed, "the merge worktree cannot be checked after the agent: %v", err)
	}
	if len(marked) > 0 {
		return fail(evidence.DeliveryReasonAgentFailed, "the merge agent left conflict markers in: %s", strings.Join(marked, ", "))
	}
	if err := git.Stage(ctx, repo, r.path, changed); err != nil {
		return fail(evidence.DeliveryReasonAgentFailed, "the changed files cannot be staged: %v", err)
	}
	r.d.State = working
	r.progress()
	return changed, nil
}

// holds checks that the delivery is still what the person asked for: the
// report's version, on the commit the worktree held then.
func (r *delivery) holds(ctx context.Context) *evidence.Delivery {
	stored, now, err := r.deps.Reports.Stored(ctx, r.job.checkout.ID)
	if err != nil {
		refused := r.internal(err)
		return &refused
	}
	if !Holds(stored, r.d, now) {
		refused := r.failed(evidence.DeliveryReasonStale, "the code or the summary moved on after the merge was asked for; read the report and merge again")
		return &refused
	}
	return nil
}

// targetDirty refuses a target that is checked out in a worktree with
// uncommitted changes: fast-forwarding it could lose them.
func (r *delivery) targetDirty(ctx context.Context) *evidence.Delivery {
	into := r.job.into
	worktree, dirty, err := r.dirtyWorktree(ctx, into)
	if err != nil {
		refused := r.internal(err)
		return &refused
	}
	if dirty {
		refused := r.failed(evidence.DeliveryReasonTargetDirty, "%s is checked out at %s, which has uncommitted changes", into, worktree)
		return &refused
	}
	return nil
}

// resolve lets one merge agent work on the conflicted paths, then checks
// the worktree itself and stages what the agent could not. It returns the
// failed delivery, or nil when the merge is ready
// to be committed.
func (r *delivery) resolve(ctx context.Context, conflicts []string) *evidence.Delivery {
	git, repo := r.deps.Git, r.job.checkout.Repo
	fail := func(reason evidence.DeliveryReason, format string, args ...any) *evidence.Delivery {
		refused := r.failed(reason, format, args...)
		return &refused
	}
	req, err := r.agentRequest(ctx, r.job, conflicts)
	if err != nil {
		return fail(evidence.DeliveryReasonInternal, "%v", err)
	}
	// Merging or pushing, which the delivery goes back to afterwards.
	working := r.d.State
	if refused := r.runAgent(ctx, req); refused != nil {
		return refused
	}

	// The agent's word is not taken for anything: the worktree is read.
	marked, err := git.Markers(ctx, repo, r.path, conflicts)
	if err != nil {
		return fail(evidence.DeliveryReasonAgentFailed, "the merge worktree cannot be checked after the agent: %v", err)
	}
	if len(marked) > 0 {
		return fail(evidence.DeliveryReasonAgentFailed, "the merge agent left conflict markers in: %s", strings.Join(marked, ", "))
	}
	touched, err := git.Touched(ctx, repo, r.path)
	if err != nil {
		return fail(evidence.DeliveryReasonAgentFailed, "the merge worktree cannot be checked after the agent: %v", err)
	}
	if extra := Overreach(touched, conflicts); len(extra) > 0 {
		return fail(evidence.DeliveryReasonAgentOverreach, "the merge agent changed files that did not conflict: %s", strings.Join(extra, ", "))
	}
	if err := git.Stage(ctx, repo, r.path, conflicts); err != nil {
		return fail(evidence.DeliveryReasonAgentFailed, "the resolved files cannot be staged: %v", err)
	}
	left, err := git.Unmerged(ctx, repo, r.path)
	if err != nil {
		return fail(evidence.DeliveryReasonAgentFailed, "the merge worktree cannot be checked after the agent: %v", err)
	}
	if len(left) > 0 {
		return fail(evidence.DeliveryReasonAgentFailed, "the merge agent left paths unmerged: %s", strings.Join(left, ", "))
	}
	r.d.State = working
	r.progress()
	return nil
}

// runAgent starts one merge agent and waits until it exits. It returns the
// failed delivery when the agent did not finish.
func (r *delivery) runAgent(ctx context.Context, req agent.Request) *evidence.Delivery {
	fail := func(format string, args ...any) *evidence.Delivery {
		refused := r.failed(evidence.DeliveryReasonAgentFailed, format, args...)
		return &refused
	}
	r.d.State = evidence.DeliveryStateResolving
	r.progress()
	first, done, err := r.deps.Agents.Start(ctx, req)
	if err != nil {
		return fail("the merge agent could not be started: %v", err)
	}
	r.d.AgentID = first.ID
	r.progress()
	last := <-done
	if last.State != evidence.AgentStateExited {
		return fail("the merge agent ended as %s; its log is agents/%s/agent.log in the data folder", last.State, first.ID)
	}
	return nil
}

func (s *Merger) harness() evidence.Harness {
	if s.deps.HarnessOf != nil {
		if h := s.deps.HarnessOf(); h != "" {
			return h
		}
	}
	if s.deps.Harness != "" {
		return s.deps.Harness
	}
	return evidence.HarnessClaude
}

// agentRequest describes the merge agent for a delivery: it works in the
// merge worktree and may only read the repository's Git folder.
func (s *Merger) agentRequest(ctx context.Context, j job, conflicts []string) (agent.Request, error) {
	if s.deps.Plugin == "" {
		// Its limits are in the skill.
		return agent.Request{}, errors.New("the merge agent's skills could not be unpacked, so it was not started")
	}
	gitDir, err := s.deps.Git.CommonDir(ctx, j.checkout.Repo)
	if err != nil {
		return agent.Request{}, err
	}
	return agent.Request{
		Checkout: j.checkout.ID,
		Spec:     agent.Spec{Role: evidence.RoleMerge, Harness: s.harness(), Worktree: s.path(j.checkout.Repo), GitDir: gitDir, Home: s.deps.Home, DataDir: s.deps.DataDir, Plugin: s.deps.Plugin},
		Prompt:   agentPrompt(j.checkout.Branch, j.target(), conflicts),
	}, nil
}

// The prompts hold only what this merge is; how to work on it and the
// limits are in the skill of the situation, which the agent loads. Redpact
// checks the limits afterwards.

// agentPrompt tells the merge agent which merge stopped on which conflicts.
// incoming is merged into target, which is checked out.
func agentPrompt(incoming, target string, conflicts []string) string {
	var b strings.Builder
	loadSkill(&b, agent.SkillResolveConflicts)
	fmt.Fprintf(&b, "You are in a Git worktree where %q is being merged into %q. The merge stopped on conflicts in these files:\n\n", incoming, target)
	for _, p := range conflicts {
		fmt.Fprintf(&b, "- %s\n", p)
	}
	return b.String()
}

// testsPrompt tells the merge agent which tests the merge broke and how they
// failed.
func testsPrompt(branch, into string, tests []evidence.Test, broken []string) string {
	var b strings.Builder
	loadSkill(&b, agent.SkillRepairTests)
	fmt.Fprintf(&b, "You are in a Git worktree where branch %q was merged into %q. Each passed its tests alone, but the merged code fails these tests, which pass on %q:\n\n", branch, into, into)
	for _, t := range tests {
		if !slices.Contains(broken, t.Name) {
			continue
		}
		fmt.Fprintf(&b, "- %s: `%s`\n", t.Name, t.Command)
		for _, c := range t.Cases {
			fmt.Fprintf(&b, "  - %s: %s\n", strings.TrimPrefix(c.Suite+" "+c.Name, " "), c.Message)
		}
	}
	return b.String()
}

func loadSkill(b *strings.Builder, name string) {
	fmt.Fprintf(b, "Load the %s skill first and follow it.\n\n", name)
}
