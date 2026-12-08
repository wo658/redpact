package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/app/launch"
	"github.com/wo658/redpact/internal/domain/agent"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/infra/daemon"
)

// scriptedAgents stands in for the agent CLI, which tests never start: it
// edits files in the merge worktree the way an agent would.
type scriptedAgents struct {
	mu      sync.Mutex
	work    func(worktree string) error
	started []launch.Request
}

func (s *scriptedAgents) script(work func(worktree string) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.work = work
}

func (s *scriptedAgents) Check(launch.Request) error { return nil }

func (s *scriptedAgents) Start(_ context.Context, req launch.Request) (agent.Record, <-chan agent.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.started = append(s.started, req)
	rec := agent.Record{ID: fmt.Sprintf("agent-%d", len(s.started)), Checkout: req.Checkout, Role: req.Spec.Role, Harness: req.Spec.Harness, State: agent.Running}
	end := rec
	end.State = agent.Exited
	if s.work != nil {
		if err := s.work(req.Spec.Worktree); err != nil {
			end.State = agent.Failed
		}
	}
	done := make(chan agent.Record, 1)
	done <- end
	close(done)
	return rec, done, nil
}

func (s *scriptedAgents) last() launch.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started[len(s.started)-1]
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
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
	if err := os.MkdirAll(filepath.Join(repo, ".redpact"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "init", "-q", "-b", "main")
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
	if err := os.MkdirAll(filepath.Join(repo, ".redpact"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "init", "-q", "-b", "main")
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
	ChangeRequests []struct {
		Body, By string
		Open     bool
	}
}

// apiCall sends JSON and decodes whatever JSON comes back.
func apiCall(t *testing.T, info daemon.Info, method, path, body string, out any) int {
	t.Helper()
	req, _ := http.NewRequest(method, "http://"+info.Addr+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+info.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("%s %s answered %d with no JSON: %s", method, path, resp.StatusCode, data)
		}
	}
	return resp.StatusCode
}

// delivered waits until the checkout's delivery is no longer in progress.
func delivered(t *testing.T, info daemon.Info, id string) deliveredReport {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for {
		var r deliveredReport
		if code := apiCall(t, info, "GET", "/api/reports/"+id, "", &r); code != 200 {
			t.Fatalf("GET report = %d", code)
		}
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
// Git and the real stores. Only the merge agent is a
// stand-in.
func TestRuntimeDelivery(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a runtime and Git")
	}
	home := t.TempDir()
	t.Setenv("REDPACT_HOME", home)
	t.Setenv(noRuntimeEnv, "")
	// The repository's config is the identity. A commit hook running this
	// test exports its own author, which would win over the config.
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	for _, name := range []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_AUTHOR_DATE", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL", "GIT_COMMITTER_DATE"} {
		// Setenv restores the variable after the test; Unsetenv removes it
		// for now.
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}

	agents := &scriptedAgents{}
	mergeAgents = agents
	served := make(chan int, 1)
	var serveErr bytes.Buffer
	go func() { served <- run([]string{"serve"}, io.Discard, &serveErr) }()
	info := waitForRuntime(t, home)
	t.Cleanup(func() {
		shutdown(t, info)
		select {
		case code := <-served:
			if code != 0 {
				t.Errorf("serve exited %d: %s", code, serveErr.String())
			}
		case <-time.After(10 * time.Second):
			t.Error("serve did not stop")
		}
		mergeAgents = nil
	})

	// conflicted leaves feat tested, reported, asked to merge and stopped on
	// the conflict with main.
	conflicted := func(t *testing.T) (repo, feat, id string) {
		t.Helper()
		repo, feat = conflictingRepo(t)
		t.Chdir(feat)
		var stdout, stderr bytes.Buffer
		// The verdict is not ready, since feat conflicts with main; a
		// person may merge it all the same.
		run([]string{"test"}, &stdout, &stderr)
		stdout.Reset()
		if code := run([]string{"result", "--summary", "<p>what and why</p>"}, &stdout, &stderr); code != 0 {
			t.Fatalf("result exited %d\n%s\n%s", code, stdout.String(), stderr.String())
		}
		id = evidence.CheckoutID(feat)

		var refused apiError
		if code := apiCall(t, info, "POST", "/api/checkouts/"+id+"/delivery", `{"version": 2, "how": "merge", "into": "main"}`, &refused); code != 409 || refused.Error.Code != "version_mismatch" {
			t.Fatalf("delivery of an unknown version = %d %+v, want 409 version_mismatch", code, refused)
		}
		if code := apiCall(t, info, "POST", "/api/checkouts/"+id+"/fix", `{}`, &refused); code != 409 || refused.Error.Code != "no_conflict" {
			t.Fatalf("fix before a conflict = %d %+v, want 409 no_conflict", code, refused)
		}
		var queued deliveryView
		if code := apiCall(t, info, "POST", "/api/checkouts/"+id+"/delivery", `{"version": 1, "how": "merge", "into": "main", "autoResolve": false}`, &queued); code != 202 || queued.State != "queued" || queued.Into != "main" || queued.Head != gitIn(t, feat, "rev-parse", "HEAD") {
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
		if code := apiCall(t, info, "POST", "/api/checkouts/"+id+"/fix", `{}`, &queued); code != 202 || queued.State != "queued" {
			t.Fatalf("fix = %d %+v, want 202 and queued", code, queued)
		}
		return delivered(t, info, id)
	}
	resolve := func(worktree string) error {
		return os.WriteFile(filepath.Join(worktree, "a.txt"), []byte("one\nTWO and 2\n"), 0o644)
	}
	mergeWorktree := func(repo string) string {
		// Outside the data folder, which the merge agent may not read.
		return filepath.Join(home+"-merge", evidence.RepoID(repo))
	}

	t.Run("the agent resolves the conflict", func(t *testing.T) {
		repo, feat, id := conflicted(t)
		agents.script(resolve)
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

		// The agent worked in the merge worktree, with the Git folder to
		// read only.
		req := agents.last()
		if req.Checkout != id || req.Spec.Role != agent.Merge || req.Spec.Worktree != mergeWorktree(repo) || req.Spec.GitDir != filepath.Join(repo, ".git") || !strings.Contains(req.Prompt, "a.txt") {
			t.Fatalf("agent request = %+v", req)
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
		apiGet(t, info, "/api/checkouts/"+id, &checkout)
		if checkout.LastRunID == "" || checkout.LastRunID == d.RunID {
			t.Fatalf("checkout's last run = %q, want its own, not the merge run %s", checkout.LastRunID, d.RunID)
		}
		if checkout.Delivery == nil || checkout.Delivery.State != "merged" {
			t.Fatalf("checkout delivery = %+v, want merged", checkout.Delivery)
		}

		// Merged work is not delivered twice.
		var refused apiError
		if code := apiCall(t, info, "POST", "/api/checkouts/"+id+"/delivery", `{"version": 1, "how": "merge", "into": "main"}`, &refused); code != 409 || refused.Error.Code != "not_reviewable" {
			t.Fatalf("second delivery = %d %+v, want 409 not_reviewable", code, refused)
		}
	})

	t.Run("the agent leaves markers, then a retry lands", func(t *testing.T) {
		repo, _, id := conflicted(t)
		before := gitIn(t, repo, "rev-parse", "main")
		agents.script(nil)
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
		agents.script(resolve)
		var queued deliveryView
		if code := apiCall(t, info, "POST", "/api/checkouts/"+id+"/delivery", `{"version": 1, "how": "merge", "into": "main", "autoResolve": true}`, &queued); code != 202 || queued.State != "queued" || queued.Reason != "" {
			t.Fatalf("retry = %d %+v, want 202 and queued", code, queued)
		}
		if r := delivered(t, info, id); r.State != "merged" || gitIn(t, repo, "rev-parse", "main") != r.Delivery.Commit {
			t.Fatalf("report = %+v, want merged with main at the merge commit", r)
		}
	})

	t.Run("a clean merge that breaks a test is tested, refused, then fixed", func(t *testing.T) {
		repo, feat := brokenTogetherRepo(t)
		t.Chdir(feat)
		var stdout, stderr bytes.Buffer
		if code := run([]string{"test", "--full"}, &stdout, &stderr); code != 0 {
			t.Fatalf("feat's own test exited %d\n%s", code, stderr.String())
		}
		if code := run([]string{"result", "--summary", "<p>add a caller</p>"}, &stdout, &stderr); code != 0 {
			t.Fatalf("result exited %d\n%s", code, stderr.String())
		}
		id := evidence.CheckoutID(feat)
		before := gitIn(t, repo, "rev-parse", "main")
		if code := apiCall(t, info, "POST", "/api/checkouts/"+id+"/delivery", `{"version": 1, "how": "merge", "into": "main", "autoResolve": false}`, nil); code != 202 {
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
		agents.script(func(worktree string) error {
			return os.WriteFile(filepath.Join(worktree, "caller2.txt"), []byte("new\n"), 0o644)
		})
		r = fix(t, id)
		if r.State != "merged" || r.Delivery.AgentID == "" || !strings.Contains(r.Delivery.Detail, "caller2.txt") {
			t.Fatalf("report = %+v, want merged with the agent's change named", r)
		}
		if data, _ := os.ReadFile(filepath.Join(repo, "caller2.txt")); string(data) != "new\n" {
			t.Fatalf("caller2.txt on main = %q, want the agent's fix", data)
		}
		if !strings.Contains(agents.last().Prompt, "sh check.sh") {
			t.Fatalf("agent prompt = %q, want the broken test's command", agents.last().Prompt)
		}
	})

	t.Run("the agent touches another file", func(t *testing.T) {
		repo, _, id := conflicted(t)
		before := gitIn(t, repo, "rev-parse", "main")
		agents.script(func(worktree string) error {
			if err := resolve(worktree); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(worktree, "b.txt"), []byte("wasp\n"), 0o644)
		})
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
