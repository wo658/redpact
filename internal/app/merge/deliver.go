package merge

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/app/baseline"
	"github.com/wo658/redpact/internal/app/launch"
	"github.com/wo658/redpact/internal/app/record"
	"github.com/wo658/redpact/internal/domain/agent"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/report"
)

// deliver works one accepted delivery through the steps of decision 0015
// and stores how it ended.
func (s *Service) deliver(j job) {
	if j.how == evidence.HowMerge && s.ctx.Err() != nil {
		return // Leave waiting requests in their original queue order.
	}
	// What is stored outlives a canceled delivery.
	keep := context.WithoutCancel(s.ctx)
	id, repo := j.checkout.ID, j.checkout.Repo

	working := evidence.DeliveryMerging
	if j.how == evidence.HowPR {
		working = evidence.DeliveryPushing
	}
	d, err := s.store(keep, id, func(r report.Report, _ evidence.SourceState, at time.Time) (report.Report, error) {
		if r.Delivery == nil {
			return r, fmt.Errorf("checkout %s has no delivery to work on", id)
		}
		next := *r.Delivery
		next.State = working
		next.AutoResolve = j.autoResolve
		return report.SetDelivery(r, next, at), nil
	})
	if err != nil {
		// Without a stored delivery there is nothing to tell anyone.
		return
	}

	run := &delivery{Service: s, job: j, path: s.path(repo), d: d}
	var end evidence.Delivery
	if j.how == evidence.HowPR {
		end = run.pullRequest(s.ctx)
	} else {
		end = run.steps(s.ctx)
	}
	landed := end.State == evidence.DeliveryMerged || end.State == evidence.DeliveryPROpen
	if s.ctx.Err() != nil && !landed {
		if j.how == evidence.HowMerge {
			return // Recovery checks the target before retrying this attempt.
		}
		end = run.failed(evidence.ReasonCanceled, "the runtime stopped during the delivery")
	}
	if end.State != evidence.DeliveryMerged && run.prepared {
		// A failed attempt, or a pull request's trial merge, leaves nothing
		// behind. Best effort: the next delivery resets the worktree anyway.
		_ = s.deps.Git.CleanMerge(keep, repo, run.path)
	}

	_, _ = s.store(keep, id, func(r report.Report, _ evidence.SourceState, at time.Time) (report.Report, error) {
		switch end.State {
		case evidence.DeliveryMerged, evidence.DeliveryPROpen:
			return report.Landed(r, end, at), nil
		case evidence.DeliveryConflict:
			body := conflictRequest(j.into, end.Conflicts)
			if j.how == evidence.HowPR {
				body = pullRequestConflict(j.into, end.Conflicts)
			}
			return report.Conflicted(r, end, body, at), nil
		}
		if end.Reason == evidence.ReasonTestsFailed {
			return report.Conflicted(r, end, testsRequest(j.into, run.broken), at), nil
		}
		return report.SetDelivery(r, end, at), nil
	})
	if end.State == evidence.DeliveryMerged {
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
	*Service
	job  job
	path string
	// d is the delivery as it was last stored.
	d evidence.Delivery
	// prepared is true once the merge worktree was touched.
	prepared bool
	// broken are the tests the merge broke in the last run on merged code;
	// notes what a merged delivery's detail says about that run.
	broken []string
	notes  []string
}

// failed is the delivery ended without landing anything.
func (r *delivery) failed(reason evidence.DeliveryReason, format string, args ...any) evidence.Delivery {
	d := r.d
	d.State, d.Reason, d.Detail = evidence.DeliveryFailed, reason, fmt.Sprintf(format, args...)
	return d
}

func (r *delivery) internal(err error) evidence.Delivery {
	return r.failed(evidence.ReasonInternal, "%v", err)
}

// progress stores the delivery as it stands, so whoever watches sees it.
func (r *delivery) progress() {
	want := r.d
	// The stored report keeps its own times and version.
	_, _ = r.store(context.WithoutCancel(r.ctx), r.job.checkout.ID, func(rep report.Report, _ evidence.SourceState, at time.Time) (report.Report, error) {
		return report.SetDelivery(rep, want, at), nil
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
			return r.failed(evidence.ReasonTargetMoved, "%s moved while the merge was tested, %d times in a row", r.job.into, MaxAttempts)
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
		return r.failed(evidence.ReasonInternal, "%s is not a local branch any more", into), false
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
		done.State, done.Commit = evidence.DeliveryMerged, ""
		return done, false
	}
	r.prepared = true
	if err := git.MergeWorktree(ctx, repo, r.path, tip); err != nil {
		return r.internal(err), false
	}
	conflicts, err := git.Merge(ctx, repo, r.path, head)
	if err != nil {
		return r.internal(err), false
	}

	// 3. The conflict policy.
	if len(conflicts) > 0 {
		r.d.Conflicts = conflicts
		if !r.job.autoResolve {
			stopped := r.d
			stopped.State, stopped.Reason = evidence.DeliveryConflict, evidence.ReasonConflict
			return stopped, false
		}
		if refused := r.resolve(ctx, conflicts); refused != nil {
			return *refused, false
		}
	}

	// 4. Test the merged code unless it is the code the person read: the
	// target moved since the branch left it, or a merge agent wrote code.
	r.notes = nil
	same, err := git.IsAncestor(ctx, repo, tip, head)
	if err != nil {
		return r.internal(err), false
	}
	if !same || len(conflicts) > 0 {
		if refused := r.test(ctx, tip); refused != nil {
			return *refused, false
		}
		// 5. The tests took time; what lands must still be what was
		// asked for.
		if refused := r.holds(ctx); refused != nil {
			return *refused, false
		}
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
			return r.failed(evidence.ReasonTargetDirty, "%s is checked out at %s, which could not be fast-forwarded: %v", into, worktree, err), false
		}
		return r.internal(err), false
	}
	done := r.d
	done.State, done.Commit, done.Detail = evidence.DeliveryMerged, commit, strings.Join(r.notes, " ")
	return done, false
}

// test runs the default tests on the merged code and, when the merge broke
// some, lets the merge agent fix them once (decision 0015). It returns the
// failed delivery, or nil when the merge may land.
func (r *delivery) test(ctx context.Context, tip string) *evidence.Delivery {
	tested, refused := r.runTests(ctx, tip)
	if refused != nil || len(r.broken) == 0 {
		return refused
	}
	if !r.job.autoResolve {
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
		refused := r.failed(evidence.ReasonInternal, format, args...)
		return evidence.Run{}, &refused
	}
	tree, err := git.Resolve(ctx, repo, tip+"^{tree}")
	if err != nil {
		return fail("%v", err)
	}
	queued, err := r.deps.Recorder.Queue(ctx, record.Request{Dir: r.path, Env: r.deps.Env, Checkout: r.job.checkout.ID, Purpose: evidence.PurposeMerge})
	if err != nil {
		return fail("the merged code cannot be tested: %v", err)
	}
	r.d.RunID = queued.ID
	r.progress()
	tested, err := r.deps.Recorder.ExecuteOn(ctx, queued, r.deps.Env, &baseline.Ref{Repo: repo, Branch: r.job.into, Commit: tip, Tree: tree})
	if err != nil {
		return fail("%v", err)
	}
	if tested.Status != evidence.Finished {
		return fail("the run on the merged code ended as %s", tested.Status)
	}
	broken, unverified := report.Broken(tested.Tests)
	r.broken, r.notes = broken, nil
	if len(unverified) > 0 {
		r.notes = []string{fmt.Sprintf("Not verified on the merged code, because it could not run in the merge worktree: %s.", strings.Join(unverified, ", "))}
	}
	return tested, nil
}

// testsFailed ends the delivery on the tests the merge broke.
func (r *delivery) testsFailed() *evidence.Delivery {
	refused := r.failed(evidence.ReasonTestsFailed, "the merged code fails tests that pass on %s: %s", r.job.into, strings.Join(r.broken, ", "))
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
		return fail(evidence.ReasonInternal, "%v", err)
	}
	req.Prompt = testsPrompt(r.job.checkout.Branch, r.job.into, tested.Tests, r.broken)
	if refused := r.runAgent(ctx, req); refused != nil {
		return nil, refused
	}
	changed, err := git.Touched(ctx, repo, r.path)
	if err != nil {
		return fail(evidence.ReasonAgentFailed, "the merge worktree cannot be checked after the agent: %v", err)
	}
	marked, err := git.Markers(ctx, repo, r.path, changed)
	if err != nil {
		return fail(evidence.ReasonAgentFailed, "the merge worktree cannot be checked after the agent: %v", err)
	}
	if len(marked) > 0 {
		return fail(evidence.ReasonAgentFailed, "the merge agent left conflict markers in: %s", strings.Join(marked, ", "))
	}
	if err := git.Stage(ctx, repo, r.path, changed); err != nil {
		return fail(evidence.ReasonAgentFailed, "the changed files cannot be staged: %v", err)
	}
	r.d.State = evidence.DeliveryMerging
	r.progress()
	return changed, nil
}

// holds checks that the delivery is still what the person asked for: the
// report's version, on the commit the worktree held then, with no change
// request of theirs since.
func (r *delivery) holds(ctx context.Context) *evidence.Delivery {
	stored, now, err := r.deps.Reports.Stored(ctx, r.job.checkout.ID)
	if err != nil {
		refused := r.internal(err)
		return &refused
	}
	if !report.Holds(stored, r.d, now) {
		refused := r.failed(evidence.ReasonStale, "the code, the summary or the change requests moved on after the merge was asked for; read the report and merge again")
		return &refused
	}
	return nil
}

// targetDirty refuses a target that is checked out in a worktree with
// uncommitted changes: fast-forwarding it could lose them.
func (r *delivery) targetDirty(ctx context.Context) *evidence.Delivery {
	git, repo, into := r.deps.Git, r.job.checkout.Repo, r.job.into
	worktree, err := git.BranchWorktree(ctx, repo, into)
	if err != nil {
		refused := r.internal(err)
		return &refused
	}
	if worktree == "" {
		return nil
	}
	dirty, err := git.Dirty(ctx, worktree)
	if err != nil {
		refused := r.internal(err)
		return &refused
	}
	if dirty {
		refused := r.failed(evidence.ReasonTargetDirty, "%s is checked out at %s, which has uncommitted changes", into, worktree)
		return &refused
	}
	return nil
}

// resolve lets one merge agent work on the conflicted paths, then checks
// the worktree itself and stages what the agent could not (decisions 0007
// and 0015). It returns the failed delivery, or nil when the merge is ready
// to be committed.
func (r *delivery) resolve(ctx context.Context, conflicts []string) *evidence.Delivery {
	git, repo := r.deps.Git, r.job.checkout.Repo
	fail := func(reason evidence.DeliveryReason, format string, args ...any) *evidence.Delivery {
		refused := r.failed(reason, format, args...)
		return &refused
	}
	req, err := r.agentRequest(ctx, r.job, conflicts)
	if err != nil {
		return fail(evidence.ReasonInternal, "%v", err)
	}
	// Merging or pushing, which the delivery goes back to afterwards.
	working := r.d.State
	if refused := r.runAgent(ctx, req); refused != nil {
		return refused
	}

	// The agent's word is not taken for anything: the worktree is read.
	marked, err := git.Markers(ctx, repo, r.path, conflicts)
	if err != nil {
		return fail(evidence.ReasonAgentFailed, "the merge worktree cannot be checked after the agent: %v", err)
	}
	if len(marked) > 0 {
		return fail(evidence.ReasonAgentFailed, "the merge agent left conflict markers in: %s", strings.Join(marked, ", "))
	}
	touched, err := git.Touched(ctx, repo, r.path)
	if err != nil {
		return fail(evidence.ReasonAgentFailed, "the merge worktree cannot be checked after the agent: %v", err)
	}
	if extra := report.Overreach(touched, conflicts); len(extra) > 0 {
		return fail(evidence.ReasonAgentOverreach, "the merge agent changed files that did not conflict: %s", strings.Join(extra, ", "))
	}
	if err := git.Stage(ctx, repo, r.path, conflicts); err != nil {
		return fail(evidence.ReasonAgentFailed, "the resolved files cannot be staged: %v", err)
	}
	left, err := git.Unmerged(ctx, repo, r.path)
	if err != nil {
		return fail(evidence.ReasonAgentFailed, "the merge worktree cannot be checked after the agent: %v", err)
	}
	if len(left) > 0 {
		return fail(evidence.ReasonAgentFailed, "the merge agent left paths unmerged: %s", strings.Join(left, ", "))
	}
	r.d.State = working
	r.progress()
	return nil
}

// runAgent starts one merge agent and waits until it exits. It returns the
// failed delivery when the agent did not finish.
func (r *delivery) runAgent(ctx context.Context, req launch.Request) *evidence.Delivery {
	fail := func(format string, args ...any) *evidence.Delivery {
		refused := r.failed(evidence.ReasonAgentFailed, format, args...)
		return &refused
	}
	r.d.State = evidence.DeliveryResolving
	r.progress()
	first, done, err := r.deps.Agents.Start(ctx, req)
	if err != nil {
		return fail("the merge agent could not be started: %v", err)
	}
	r.d.AgentID = first.ID
	r.progress()
	last := <-done
	if last.State != agent.Exited {
		return fail("the merge agent ended as %s; its log is agents/%s/agent.log in the data folder", last.State, first.ID)
	}
	return nil
}

// agentRequest describes the merge agent for a delivery: it works in the
// merge worktree and may only read the repository's Git folder.
func (s *Service) agentRequest(ctx context.Context, j job, conflicts []string) (launch.Request, error) {
	gitDir, err := s.deps.Git.CommonDir(ctx, j.checkout.Repo)
	if err != nil {
		return launch.Request{}, err
	}
	// A pull request merges origin's branch into the work; a local merge
	// the work into the branch.
	incoming, target := j.checkout.Branch, j.into
	if j.how == evidence.HowPR {
		incoming, target = "origin/"+j.into, j.checkout.Branch
	}
	return launch.Request{
		Checkout: j.checkout.ID,
		Spec:     agent.Spec{Role: agent.Merge, Harness: s.deps.Harness, Worktree: s.path(j.checkout.Repo), GitDir: gitDir, Home: s.deps.Home, DataDir: s.deps.DataDir},
		Prompt:   agentPrompt(incoming, target, conflicts),
	}, nil
}

// agentPrompt tells the merge agent its job and its limits. Redpact checks
// both afterwards, so the prompt only saves the agent from wasted work.
// incoming is merged into target, which is checked out.
func agentPrompt(incoming, target string, conflicts []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "You are in a Git worktree where %q is being merged into %q. The merge stopped on conflicts in these files:\n\n", incoming, target)
	for _, p := range conflicts {
		fmt.Fprintf(&b, "- %s\n", p)
	}
	b.WriteString(`
Resolve every conflict by editing those files so that both sides' intent is kept.

Rules:
- Change only the files listed above. A change to any other file makes the whole merge be refused.
- Leave no conflict marker (<<<<<<<, =======, >>>>>>>) behind.
- You can read both sides with "git show :2:<path>" (what is merged into) and "git show :3:<path>" (what is being merged), and the common ancestor with "git show :1:<path>".
- Do not run "git add", "git commit", "git merge" or "git checkout": you cannot write to the repository. The files are staged and committed for you after you exit.
- When a file was deleted on one side and changed on the other, keep the file with the change unless the deletion is clearly what both sides need.

When every listed file is resolved, stop.
`)
	return b.String()
}

// testsPrompt tells the merge agent which tests the merge broke and how to
// run them. Redpact tests the merged code again after it exits.
func testsPrompt(branch, into string, tests []evidence.Test, broken []string) string {
	var b strings.Builder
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
	b.WriteString(`
Run those commands to see the failures, and change the code so that both sides' intent is kept and the tests pass.

Rules:
- Fix what the merge broke, such as a call written against what the other side changed. Do not delete or skip tests, and do not change what a test expects unless the other side changed that behaviour on purpose.
- Do not run "git add", "git commit", "git merge" or "git checkout": you cannot write to the repository. Your changes are staged and committed for you after you exit, and the tests then run again to decide whether the merge lands.

When the listed tests pass, stop.
`)
	return b.String()
}
