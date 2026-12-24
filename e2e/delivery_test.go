package e2e_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/store"
)

// fakeClaude is a `claude` executable put first on the runtime's PATH. It
// records how the runtime started it and runs the plan the test set, in the
// merge worktree it was started in, the way an agent would edit files.
// Claude's sandbox is configured through its own arguments, so nothing
// wraps the fake and it may write outside the worktree.
type fakeClaude struct {
	dir string
}

func newFakeClaude(t *testing.T) fakeClaude {
	t.Helper()
	f := fakeClaude{dir: t.TempDir()}
	bin := filepath.Join(f.dir, "bin")
	// Only an agent start (-p) records; anything else asking the CLI exits.
	script := `#!/bin/sh
[ "$1" = "-p" ] || exit 0
last='` + f.dir + `/last'
rm -rf "$last" && mkdir -p "$last"
printf '%s\n' "$@" > "$last/args"
pwd -P > "$last/dir"
env > "$last/env"
cat > "$last/prompt"
if [ -f '` + f.dir + `/plan' ]; then
	. '` + f.dir + `/plan'
fi
`
	writeFile(t, bin, "claude", script)
	if err := os.Chmod(filepath.Join(bin, "claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	return f
}

// path is PATH with the fake first.
func (f fakeClaude) path() string {
	return "PATH=" + filepath.Join(f.dir, "bin") + string(os.PathListSeparator) + os.Getenv("PATH")
}

// plan sets the shell the next agent runs in its worktree; "" does nothing.
func (f fakeClaude) plan(t *testing.T, script string) {
	t.Helper()
	path := filepath.Join(f.dir, "plan")
	if script == "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return
	}
	writeFile(t, f.dir, "plan", script)
}

// fakeStart is how the runtime started the last agent.
type fakeStart struct {
	args   []string
	dir    string
	env    []string
	prompt string
}

func (f fakeClaude) last(t *testing.T) fakeStart {
	t.Helper()
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(f.dir, "last", name))
		if err != nil {
			t.Fatalf("no agent started: %v", err)
		}
		return string(data)
	}
	return fakeStart{
		args:   strings.Split(strings.TrimSuffix(read("args"), "\n"), "\n"),
		dir:    strings.TrimSpace(read("dir")),
		env:    strings.Split(read("env"), "\n"),
		prompt: read("prompt"),
	}
}

// settings decodes the sandbox settings the agent was started with.
func (s fakeStart) settings(t *testing.T) (denyWrite, denyRead []string) {
	t.Helper()
	i := slices.Index(s.args, "--settings")
	if i < 0 || i+1 >= len(s.args) {
		t.Fatalf("args = %q, want --settings", s.args)
	}
	var v struct {
		Sandbox struct {
			Filesystem struct{ DenyWrite, DenyRead []string }
		}
	}
	if err := json.Unmarshal([]byte(s.args[i+1]), &v); err != nil {
		t.Fatalf("settings %q: %v", s.args[i+1], err)
	}
	return v.Sandbox.Filesystem.DenyWrite, v.Sandbox.Filesystem.DenyRead
}

// conflictingRepo is a repository whose branch feat and main both changed
// the second line of a.txt. Its test fails on conflict markers.
func conflictingRepo(t *testing.T) (repo, feat string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo, feat = filepath.Join(root, "repo"), filepath.Join(root, "feat")
	gitIn(t, root, "init", "-q", "-b", "main", repo)
	gitIn(t, repo, "config", "user.name", "Pat Person")
	gitIn(t, repo, "config", "user.email", "pat@example.com")
	writeFile(t, repo, "a.txt", "one\ntwo\n")
	writeFile(t, repo, "b.txt", "bee\n")
	writeFile(t, repo, "check.sh", "! grep -q '<<<<<<<' a.txt\n")
	writeFile(t, repo, ".redpact/settings.json", `{"tests": {"check": {"mode": "in-process", "command": "sh check.sh"}}}`)
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "first")
	gitIn(t, repo, "worktree", "add", "-q", "-b", "feat", feat)
	writeFile(t, feat, "a.txt", "one\nTWO\n")
	gitIn(t, feat, "commit", "-q", "-am", "feat")
	writeFile(t, repo, "a.txt", "one\n2\n")
	gitIn(t, repo, "commit", "-q", "-am", "main")
	return repo, feat
}

// brokenTogetherRepo makes a repository whose main and feat each pass
// their check and merge without a conflict, yet fail it together: main
// renames a name and its caller, feat adds a caller of the old name.
func brokenTogetherRepo(t *testing.T) (repo, feat string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo, feat = filepath.Join(root, "repo"), filepath.Join(root, "feat")
	gitIn(t, root, "init", "-q", "-b", "main", repo)
	gitIn(t, repo, "config", "user.name", "Pat Person")
	gitIn(t, repo, "config", "user.email", "pat@example.com")
	writeFile(t, repo, "name.txt", "old\n")
	writeFile(t, repo, "caller1.txt", "old\n")
	writeFile(t, repo, "check.sh", "for f in caller*.txt; do grep -qx \"$(cat name.txt)\" \"$f\" || exit 1; done\n")
	writeFile(t, repo, ".redpact/settings.json", `{"tests": {"check": {"mode": "in-process", "command": "sh check.sh"}}}`)
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "first")
	gitIn(t, repo, "worktree", "add", "-q", "-b", "feat", feat)
	writeFile(t, feat, "caller2.txt", "old\n")
	gitIn(t, feat, "add", "-A")
	gitIn(t, feat, "commit", "-q", "-m", "feat")
	writeFile(t, repo, "name.txt", "new\n")
	writeFile(t, repo, "caller1.txt", "new\n")
	gitIn(t, repo, "commit", "-q", "-am", "main")
	return repo, feat
}

type deliveryView struct {
	State, How, Into, Head, Commit, RunID, Reason, Detail, AgentID string
	Conflicts                                                      []string
	Version                                                        int
}

type deliveredReport struct {
	State          string
	Version        int
	Delivery       deliveryView
	Summary        struct{ Stale bool }
	Resolutions    []struct{ Commit string }
	ChangeRequests []struct {
		Body, By string
		Open     bool
	}
}

// delivered waits until the checkout's delivery is no longer in progress.
func delivered(t *testing.T, info api.Info, id string) deliveredReport {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for {
		var r deliveredReport
		get(t, info, "/api/v1/reports/"+id, &r)
		if r.State != "merging" {
			return r
		}
		if time.Now().After(deadline) {
			t.Fatalf("the delivery did not end: %+v", r)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

type apiError struct {
	Error struct{ Code, Message string }
}

// TestRuntimeDelivery delivers reviewed work through a real runtime, real
// Git and the real stores. Only the claude CLI is a stand-in.
func TestRuntimeDelivery(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a runtime and Git")
	}
	// Symlinks resolved, so the merge worktree's path matches what the
	// agent's pwd reports.
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	claude := newFakeClaude(t)
	// The secret must not reach the agent.
	env := gitEnv("REDPACT_HOME="+home, "REDPACT_NO_RUNTIME=", claude.path(), "REDPACT_E2E_TOKEN=do-not-leak")
	info := serve(t, home, env)

	// conflicted leaves feat tested, reported, asked to merge and stopped on
	// the conflict with main.
	conflicted := func(t *testing.T) (repo, feat, id string) {
		t.Helper()
		repo, feat = conflictingRepo(t)
		// The verdict is not ready, since feat conflicts with main; a
		// person may merge it all the same.
		redpact(t, feat, env, "test")
		if r := redpact(t, feat, env, "result", "--summary", "<p>what and why</p>"); r.code != 0 {
			t.Fatalf("result exited %d\n%s\n%s", r.code, r.stdout, r.stderr)
		}
		id = evidence.CheckoutID(feat)

		var refused apiError
		if code := call(t, info, "POST", "/api/v1/checkouts/"+id+":deliver", `{"version": 2, "how": "merge", "into": "main"}`, &refused); code != 409 || refused.Error.Code != "version_mismatch" {
			t.Fatalf("delivery of an unknown version = %d %+v, want 409 version_mismatch", code, refused)
		}
		if code := call(t, info, "POST", "/api/v1/checkouts/"+id+":fix", `{}`, &refused); code != 409 || refused.Error.Code != "no_conflict" {
			t.Fatalf("fix before a conflict = %d %+v, want 409 no_conflict", code, refused)
		}
		var queued deliveryView
		if code := call(t, info, "POST", "/api/v1/checkouts/"+id+":deliver", `{"version": 1, "how": "merge", "into": "main", "autoResolve": false}`, &queued); code != 202 || queued.State != "queued" || queued.Into != "main" || queued.Head != gitIn(t, feat, "rev-parse", "HEAD") {
			t.Fatalf("delivery = %d %+v, want 202 and queued", code, queued)
		}
		r := delivered(t, info, id)
		if r.State != "merge_failed" || r.Delivery.State != "conflict" || r.Delivery.Reason != "conflict" || len(r.Delivery.Conflicts) != 1 || r.Delivery.Conflicts[0] != "a.txt" {
			t.Fatalf("report = %+v, want a conflict in a.txt", r)
		}
		if len(r.ChangeRequests) != 1 || !r.ChangeRequests[0].Open || r.ChangeRequests[0].By != "redpact" || !strings.Contains(r.ChangeRequests[0].Body, "a.txt") {
			t.Fatalf("change requests = %+v, want Redpact's open one naming a.txt", r.ChangeRequests)
		}
		return repo, feat, id
	}
	fix := func(t *testing.T, id string) deliveredReport {
		t.Helper()
		var queued deliveryView
		if code := call(t, info, "POST", "/api/v1/checkouts/"+id+":fix", `{}`, &queued); code != 202 || queued.State != "queued" {
			t.Fatalf("fix = %d %+v, want 202 and queued", code, queued)
		}
		return delivered(t, info, id)
	}
	const resolve = "printf 'one\\nTWO and 2\\n' > a.txt\n"
	mergeWorktree := func(repo string) string {
		// Outside the data folder, which the merge agent may not read.
		return filepath.Join(home+"-merge", evidence.RepoID(repo))
	}

	t.Run("the agent resolves the conflict", func(t *testing.T) {
		repo, feat, id := conflicted(t)
		claude.plan(t, resolve)
		r := fix(t, id)
		d := r.Delivery
		if r.State != "merged" || d.State != "merged" || d.AgentID == "" || len(d.Conflicts) != 1 || d.Conflicts[0] != "a.txt" {
			t.Fatalf("report = %+v, want merged, with the agent and the resolved path", r)
		}
		if r.ChangeRequests[0].Open {
			t.Fatal("Redpact's change request is still open after the merge")
		}
		// main is checked out in repo, so its files moved with it.
		if head := gitIn(t, repo, "rev-parse", "HEAD"); head != d.Commit {
			t.Fatalf("main is at %s, want the merge commit %s", head, d.Commit)
		}
		if data, _ := os.ReadFile(filepath.Join(repo, "a.txt")); string(data) != "one\nTWO and 2\n" {
			t.Fatalf("a.txt on main = %q, want the resolution", data)
		}
		if got := gitIn(t, repo, "log", "-1", "--format=%an <%ae>|%cn|%P|%s"); got != "Pat Person <pat@example.com>|Pat Person|"+gitIn(t, repo, "rev-parse", "HEAD^1")+" "+gitIn(t, feat, "rev-parse", "HEAD")+"|Merge branch 'feat' into main" {
			t.Fatalf("merge commit = %s, want the user's own merge of feat", got)
		}

		// The agent worked for this checkout as its merge agent, in the
		// merge worktree, with the Git folder to read only and the data
		// folder hidden.
		rec, err := store.New(home).LoadAgent(d.AgentID)
		if err != nil || rec.Checkout != id || rec.Role != evidence.RoleMerge {
			t.Fatalf("agent record = %+v, %v; want the checkout's merge agent", rec, err)
		}
		start := claude.last(t)
		denyWrite, denyRead := start.settings(t)
		if start.dir != mergeWorktree(repo) || !slices.Contains(denyWrite, filepath.Join(repo, ".git")) || !slices.Contains(denyRead, home) || !strings.Contains(start.prompt, "a.txt") {
			t.Fatalf("agent started in %s with deny write %q, deny read %q and prompt %q", start.dir, denyWrite, denyRead, start.prompt)
		}
		if slices.ContainsFunc(start.env, func(kv string) bool { return strings.HasPrefix(kv, "REDPACT_E2E_TOKEN=") }) {
			t.Fatal("a secret reached the agent")
		}

		// The code the agent wrote was tested in the merge worktree; that
		// run is not the checkout's own.
		if d.RunID == "" {
			t.Fatal("the delivery names no run on the merged code")
		}
		var checkout struct {
			LastRunID string
			Delivery  *deliveryView
		}
		get(t, info, "/api/v1/checkouts/"+id, &checkout)
		if checkout.LastRunID == "" || checkout.LastRunID == d.RunID {
			t.Fatalf("checkout's last run = %q, want its own, not the merge run %s", checkout.LastRunID, d.RunID)
		}
		if checkout.Delivery == nil || checkout.Delivery.State != "merged" {
			t.Fatalf("checkout delivery = %+v, want merged", checkout.Delivery)
		}

		// Merged work is not delivered twice.
		var refused apiError
		if code := call(t, info, "POST", "/api/v1/checkouts/"+id+":deliver", `{"version": 1, "how": "merge", "into": "main"}`, &refused); code != 409 || refused.Error.Code != "not_reviewable" {
			t.Fatalf("second delivery = %d %+v, want 409 not_reviewable", code, refused)
		}
	})

	t.Run("the agent leaves markers, then a retry lands", func(t *testing.T) {
		repo, _, id := conflicted(t)
		before := gitIn(t, repo, "rev-parse", "main")
		claude.plan(t, "")
		r := fix(t, id)
		if r.State != "merge_failed" || r.Delivery.State != "failed" || r.Delivery.Reason != "agent_failed" || !strings.Contains(r.Delivery.Detail, "a.txt") {
			t.Fatalf("report = %+v, want failed: agent_failed naming a.txt", r)
		}
		if got := gitIn(t, repo, "rev-parse", "main"); got != before {
			t.Fatalf("main moved to %s after a failed merge", got)
		}
		if status := gitIn(t, mergeWorktree(repo), "status", "--porcelain"); status != "" {
			t.Fatalf("the merge worktree was left dirty:\n%s", status)
		}

		// The failure stands for the same code, so a person may ask again.
		claude.plan(t, resolve)
		var queued deliveryView
		if code := call(t, info, "POST", "/api/v1/checkouts/"+id+":deliver", `{"version": 1, "how": "merge", "into": "main", "autoResolve": true}`, &queued); code != 202 || queued.State != "queued" || queued.Reason != "" {
			t.Fatalf("retry = %d %+v, want 202 and queued", code, queued)
		}
		if r := delivered(t, info, id); r.State != "merged" || gitIn(t, repo, "rev-parse", "main") != r.Delivery.Commit {
			t.Fatalf("report = %+v, want merged with main at the merge commit", r)
		}
	})

	t.Run("a clean merge that breaks a test is tested, refused, then fixed", func(t *testing.T) {
		repo, feat := brokenTogetherRepo(t)
		if r := redpact(t, feat, env, "test", "--full"); r.code != 0 {
			t.Fatalf("feat's own test exited %d\n%s", r.code, r.stderr)
		}
		if r := redpact(t, feat, env, "result", "--summary", "<p>add a caller</p>"); r.code != 0 {
			t.Fatalf("result exited %d\n%s", r.code, r.stderr)
		}
		id := evidence.CheckoutID(feat)
		before := gitIn(t, repo, "rev-parse", "main")
		if code := call(t, info, "POST", "/api/v1/checkouts/"+id+":deliver", `{"version": 1, "how": "merge", "into": "main", "autoResolve": false}`, nil); code != 202 {
			t.Fatalf("delivery = %d", code)
		}
		r := delivered(t, info, id)
		if r.State != "merge_failed" || r.Delivery.Reason != "tests_failed" || r.Delivery.RunID == "" || !strings.Contains(r.Delivery.Detail, "check") {
			t.Fatalf("report = %+v, want failed: tests_failed naming check", r)
		}
		if len(r.ChangeRequests) != 1 || !r.ChangeRequests[0].Open || r.ChangeRequests[0].By != "redpact" || !strings.Contains(r.ChangeRequests[0].Body, "check") {
			t.Fatalf("change requests = %+v, want Redpact's naming check", r.ChangeRequests)
		}
		if got := gitIn(t, repo, "rev-parse", "main"); got != before {
			t.Fatalf("main moved to %s although the merged code fails", got)
		}

		// The merge agent fixes the call the other side's rename broke.
		claude.plan(t, "echo new > caller2.txt\n")
		r = fix(t, id)
		if r.State != "merged" || r.Delivery.AgentID == "" || !strings.Contains(r.Delivery.Detail, "caller2.txt") {
			t.Fatalf("report = %+v, want merged with the agent's change named", r)
		}
		if data, _ := os.ReadFile(filepath.Join(repo, "caller2.txt")); string(data) != "new\n" {
			t.Fatalf("caller2.txt on main = %q, want the agent's fix", data)
		}
		if prompt := claude.last(t).prompt; !strings.Contains(prompt, "sh check.sh") {
			t.Fatalf("agent prompt = %q, want the broken test's command", prompt)
		}
	})

	t.Run("a resolution is read before it lands", func(t *testing.T) {
		repo, feat := conflictingRepo(t)
		// Only the branch asks for the review, as a project adopting it would.
		writeFile(t, feat, ".redpact/settings.json", `{"tests": {"check": {"mode": "in-process", "command": "sh check.sh"}}, "delivery": {"conflicts": "review"}}`)
		gitIn(t, feat, "commit", "-q", "-am", "review conflicts")
		redpact(t, feat, env, "test")
		if r := redpact(t, feat, env, "result", "--summary", "<p>what and why</p>"); r.code != 0 {
			t.Fatalf("result exited %d\n%s", r.code, r.stderr)
		}
		id, repoID := evidence.CheckoutID(feat), evidence.RepoID(repo)
		main, work := gitIn(t, repo, "rev-parse", "main"), gitIn(t, feat, "rev-parse", "HEAD")
		deliver := func() deliveredReport {
			t.Helper()
			if code := call(t, info, "POST", "/api/v1/checkouts/"+id+":deliver", `{"version": 1, "how": "merge", "into": "main"}`, nil); code != 202 {
				t.Fatalf("delivery = %d, want 202", code)
			}
			return delivered(t, info, id)
		}

		claude.plan(t, resolve)
		r := deliver()
		merge := gitIn(t, feat, "rev-parse", "HEAD")
		if r.State != "review" || r.Delivery.State != "resolved" || r.Delivery.Commit != merge || r.Summary.Stale {
			t.Fatalf("report = %+v, want it in review, still covered by its summary, with the merge at %s", r, merge)
		}
		if got := gitIn(t, feat, "log", "-1", "--format=%P|%s"); got != work+" "+main+"|Merge branch 'main' into feat" {
			t.Fatalf("feat's head = %s, want main merged into the work", got)
		}
		if data, _ := os.ReadFile(filepath.Join(feat, "a.txt")); string(data) != "one\nTWO and 2\n" || gitIn(t, feat, "status", "--porcelain") != "" {
			t.Fatalf("a.txt in the worktree = %q, want the resolution, committed", data)
		}
		if got := gitIn(t, repo, "rev-parse", "main"); got != main {
			t.Fatalf("main moved to %s before anyone read the resolution", got)
		}
		if start := claude.last(t); !strings.Contains(start.prompt, "redpact-merge:resolve-conflicts") {
			t.Fatalf("prompt = %q, want the skill named", start.prompt)
		} else if i := slices.Index(start.args, "--plugin-dir"); i < 0 {
			t.Fatalf("args = %q, want the merge skills loaded", start.args)
		} else if _, err := os.Stat(filepath.Join(start.args[i+1], "skills", "resolve-conflicts", "SKILL.md")); err != nil {
			t.Fatalf("the agent's plugin lacks the skill: %v", err)
		}

		var changes struct {
			Files []struct {
				Path     string
				Old, New []string
			}
		}
		if len(r.Resolutions) != 1 || r.Resolutions[0].Commit != merge {
			t.Fatalf("resolutions = %+v, want the merge", r.Resolutions)
		}
		get(t, info, "/api/v1/repos/"+repoID+"/commits/"+merge+"/resolution", &changes)
		if len(changes.Files) != 1 || changes.Files[0].Path != "a.txt" || len(changes.Files[0].Old) < 5 || len(changes.Files[0].New) != 2 {
			t.Fatalf("resolution = %+v, want a.txt from the conflict to its two lines", changes)
		}

		// Asking again lands what was read, without another agent.
		claude.plan(t, "echo again > a.txt\n")
		if r := deliver(); r.State != "merged" || r.Delivery.Head != merge {
			t.Fatalf("report = %+v, want the read merge landed", r)
		}
		if data, _ := os.ReadFile(filepath.Join(repo, "a.txt")); string(data) != "one\nTWO and 2\n" {
			t.Fatalf("a.txt on main = %q, want what was read", data)
		}
	})

	t.Run("the agent touches another file", func(t *testing.T) {
		repo, _, id := conflicted(t)
		before := gitIn(t, repo, "rev-parse", "main")
		claude.plan(t, resolve+"echo wasp > b.txt\n")
		r := fix(t, id)
		if r.State != "merge_failed" || r.Delivery.Reason != "agent_overreach" || !strings.Contains(r.Delivery.Detail, "b.txt") {
			t.Fatalf("report = %+v, want failed: agent_overreach naming b.txt", r)
		}
		if got := gitIn(t, repo, "rev-parse", "main"); got != before {
			t.Fatalf("main moved to %s after a refused merge", got)
		}
		if data, _ := os.ReadFile(filepath.Join(repo, "b.txt")); string(data) != "bee\n" {
			t.Fatalf("b.txt on main = %q, want it untouched", data)
		}
	})
}

// TestPullRequestAfterABranchSwitch asks for a pull request of work that was
// tested on one branch and committed on another. Only the branch the work is
// on now may move on origin. gh is a stand-in and origin a local folder.
func TestPullRequestAfterABranchSwitch(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a runtime and Git")
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fake := t.TempDir()
	writeFile(t, fake, "gh", `#!/bin/sh
case "$1 $2" in
"auth status") ;;
"pr list") echo '[]' ;;
"pr create")
	echo "$*" > '`+fake+`/created'
	echo https://github.com/fake/fake/pull/1
	;;
"pr view") echo '{"state": "OPEN", "mergeCommit": null}' ;;
*) exit 1 ;;
esac
`)
	if err := os.Chmod(filepath.Join(fake, "gh"), 0o755); err != nil {
		t.Fatal(err)
	}
	env := gitEnv("REDPACT_HOME="+home, "REDPACT_NO_RUNTIME=", "GH_TOKEN", "GITHUB_TOKEN",
		"PATH="+fake+string(os.PathListSeparator)+os.Getenv("PATH"))
	info := serve(t, home, env)

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Redpact opens pull requests only for an origin that names github.com.
	origin, repo := filepath.Join(root, "github.com", "origin.git"), filepath.Join(root, "repo")
	gitIn(t, root, "init", "-q", "--bare", "-b", "main", origin)
	gitIn(t, root, "init", "-q", "-b", "main", repo)
	gitIn(t, repo, "config", "user.name", "Pat Person")
	gitIn(t, repo, "config", "user.email", "pat@example.com")
	writeFile(t, repo, "a.txt", "one\n")
	writeFile(t, repo, ".redpact/settings.json", `{"tests": {"check": {"mode": "in-process", "command": "true"}}}`)
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "first")
	gitIn(t, repo, "remote", "add", "origin", origin)
	gitIn(t, repo, "branch", "develop")
	gitIn(t, repo, "push", "-q", "origin", "main", "develop")
	before := gitIn(t, repo, "rev-parse", "main")

	writeFile(t, repo, "a.txt", "two\n")
	if r := redpact(t, repo, env, "test", "--full"); r.code != 0 {
		t.Fatalf("test exited %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	// The run's end is noted after the command returns; switching before
	// that would let the note read the new branch.
	id := evidence.CheckoutID(repo)
	deadline := time.Now().Add(10 * time.Second)
	for noted := false; !noted; {
		var c struct{ Verdict *struct{ State string } }
		get(t, info, "/api/v1/checkouts/"+id, &c)
		if noted = c.Verdict != nil; !noted && time.Now().After(deadline) {
			t.Fatal("the run's end was never noted")
		}
		time.Sleep(20 * time.Millisecond)
	}
	gitIn(t, repo, "switch", "-q", "-c", "new-work")
	gitIn(t, repo, "commit", "-q", "-am", "new work")
	if r := redpact(t, repo, env, "result", "--summary", "<p>what and why</p>"); r.code != 0 {
		t.Fatalf("result exited %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}

	ask, err := json.Marshal(map[string]any{"version": 1, "how": "pr", "into": "develop", "remote": origin})
	if err != nil {
		t.Fatal(err)
	}
	if code := call(t, info, "POST", "/api/v1/checkouts/"+id+":deliver", string(ask), nil); code != 202 {
		t.Fatalf("delivery = %d, want 202", code)
	}
	if r := delivered(t, info, id); r.State != "pr_open" {
		t.Fatalf("report = %+v, want an open pull request", r)
	}
	want := "develop " + before + "\nmain " + before + "\nnew-work " + gitIn(t, repo, "rev-parse", "HEAD")
	if got := gitIn(t, origin, "for-each-ref", "--format=%(refname:short) %(objectname)"); got != want {
		t.Errorf("origin's branches =\n%s\nwant only new-work to be new:\n%s", got, want)
	}
	if created, _ := os.ReadFile(filepath.Join(fake, "created")); !strings.Contains(string(created), "--base develop --head new-work ") {
		t.Errorf("gh %s\nwant a pull request of new-work into develop", created)
	}
}

// TestMergeWithoutAReport merges a worktree made by hand in a repository
// Redpact knows: nothing ran in it and nobody submitted a report.
func TestMergeWithoutAReport(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a runtime and Git")
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	env := gitEnv("REDPACT_HOME="+home, "REDPACT_NO_RUNTIME=")
	info := serve(t, home, env)

	tests := []struct {
		name, content string
		wantState     string
		wantReason    string
	}{
		{name: "its tests pass", content: "fine\n", wantState: "merged"},
		{name: "its tests fail", content: "broken\n", wantState: "failed", wantReason: "tests_failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			repo, hand := filepath.Join(root, "repo"), filepath.Join(root, "hand")
			gitIn(t, root, "init", "-q", "-b", "main", repo)
			gitIn(t, repo, "config", "user.name", "Pat Person")
			gitIn(t, repo, "config", "user.email", "pat@example.com")
			writeFile(t, repo, "a.txt", "one\n")
			writeFile(t, repo, ".redpact/settings.json", `{"tests": {"check": {"mode": "in-process", "command": "! grep -q broken a.txt"}}}`)
			gitIn(t, repo, "add", "-A")
			gitIn(t, repo, "commit", "-q", "-m", "first")
			if r := redpact(t, repo, env, "test"); r.code != 0 {
				t.Fatalf("test exited %d\n%s\n%s", r.code, r.stdout, r.stderr)
			}
			before := gitIn(t, repo, "rev-parse", "main")
			gitIn(t, repo, "worktree", "add", "-q", "-b", "hand", hand)
			writeFile(t, hand, "a.txt", tt.content)
			gitIn(t, hand, "commit", "-q", "-am", "by hand")

			id := evidence.CheckoutID(hand)
			var queued deliveryView
			if code := call(t, info, "POST", "/api/v1/checkouts/"+id+":deliver", `{"version": 0, "head": "`+gitIn(t, hand, "rev-parse", "HEAD")+`", "how": "merge", "into": "main"}`, &queued); code != 202 || queued.State != "queued" {
				t.Fatalf("delivery = %d %+v, want 202 and queued", code, queued)
			}
			delivered(t, info, id)

			// The web reads it from the checkout, since there is no report.
			var c struct {
				Report   any
				Delivery deliveryView
			}
			get(t, info, "/api/v1/checkouts/"+id, &c)
			if c.Report != nil || c.Delivery.State != tt.wantState || c.Delivery.Reason != tt.wantReason || c.Delivery.RunID == "" {
				t.Fatalf("checkout = %+v, want no report and a tested delivery that is %s %s", c, tt.wantState, tt.wantReason)
			}
			want := before
			if tt.wantState == "merged" {
				want = c.Delivery.Commit
			}
			if head := gitIn(t, repo, "rev-parse", "main"); head != want {
				t.Fatalf("main is at %s, want %s", head, want)
			}
		})
	}
}
