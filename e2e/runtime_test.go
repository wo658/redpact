package e2e_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/store"
)

// runtimeEnv makes `redpact test` reach the runtime of home instead of
// running in its own process.
func runtimeEnv(home string, set ...string) []string {
	return environ(append([]string{"REDPACT_HOME=" + home, "REDPACT_NO_RUNTIME="}, set...)...)
}

// TestRuntime runs `redpact test` against a served runtime, the way an
// agent's CLI talks to the user's runtime.
func TestRuntime(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test in a fixture project")
	}
	home := t.TempDir()
	// The secret must not reach the test command; the fixture's test prints
	// what it sees.
	env := runtimeEnv(home, "REDPACT_E2E_TOKEN=do-not-leak")
	info := serve(t, home, env)

	dir := fixture(t, "go-basic")
	writeFile(t, dir, "calc/env_test.go", "package calc\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestEnv(t *testing.T) {\n\tif os.Getenv(\"REDPACT_E2E_TOKEN\") != \"\" {\n\t\tt.Fatal(\"a secret reached the test\")\n\t}\n}\n")
	// A commit gives the API some history to read.
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "fixture")
	calc := filepath.Join(dir, "calc")
	// Only a full run can be ready.
	r := redpact(t, calc, env, "test", "--full")
	if r.code != 0 {
		t.Fatalf("exit code = %d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
	}
	var out struct {
		ID, Link string
		Verdict  struct{ State string }
	}
	if err := json.Unmarshal([]byte(r.stdout), &out); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, r.stdout)
	}
	if out.Verdict.State != "ready" || out.Link != "http://"+info.Addr+"/#/runs/"+out.ID {
		t.Fatalf("output = %s, want a ready verdict and a link", r.stdout)
	}
	if !strings.Contains(r.stderr, "redpact: unit: passed") {
		t.Fatalf("stderr = %q, want the progress streamed from the runtime", r.stderr)
	}

	// The web and agents read the same run from the API.
	var got struct {
		ID    string
		Tests []struct{ Name, Result string }
	}
	get(t, info, "/api/v1/runs/"+out.ID, &got)
	if got.ID != out.ID || len(got.Tests) != 1 || got.Tests[0].Name != "unit" || got.Tests[0].Result != "passed" {
		t.Fatalf("API run = %+v, want the run with its passed test", got)
	}
	var checkouts []struct{ ID, LastRunID string }
	get(t, info, "/api/v1/checkouts", &checkouts)
	if len(checkouts) != 1 || checkouts[0].LastRunID != out.ID {
		t.Fatalf("checkouts = %+v, want one with the run", checkouts)
	}

	// The repository's history is readable through its repo ID.
	var repos []struct{ ID, Base string }
	get(t, info, "/api/v1/repos", &repos)
	if len(repos) != 1 || repos[0].Base == "" {
		t.Fatalf("repos = %+v, want one with a base", repos)
	}
	var graph struct {
		Commits  []struct{ SHA, Message string }
		Branches []struct{ Name, CheckoutID string }
	}
	get(t, info, "/api/v1/repos/"+repos[0].ID+"/graph", &graph)
	if len(graph.Commits) != 1 || graph.Commits[0].Message != "fixture" || len(graph.Branches) != 1 || graph.Branches[0].CheckoutID != checkouts[0].ID {
		t.Fatalf("graph = %+v, want the fixture commit on the checkout's branch", graph)
	}
	type change struct {
		Path, Status string
		New          []string
	}
	var changes struct{ Files []change }
	get(t, info, "/api/v1/repos/"+repos[0].ID+"/commits/"+graph.Commits[0].SHA+"/changes", &changes)
	if !slices.ContainsFunc(changes.Files, func(f change) bool {
		return f.Path == "calc/env_test.go" && f.Status == "added" && len(f.New) > 0
	}) {
		t.Fatalf("changes = %+v, want calc/env_test.go added with its lines", changes)
	}

	reportFlow(t, info, env, calc, checkouts[0].ID)
}

// reportFlow walks a checkout's work report through its states against a
// real runtime. dir is in the checkout's worktree, whose default tests
// passed once.
func reportFlow(t *testing.T, info api.Info, env []string, dir, checkoutID string) {
	t.Helper()
	type view struct {
		OK      bool
		ID      string
		State   string
		Version int
		Summary *struct {
			Text   string
			Format string
			Stale  bool
		}
		Facts struct {
			Head    string
			Verdict *struct{ State string }
			RunID   string
		}
		ChangeRequests []struct {
			ID   int
			Body string
			Open bool
		}
		Next           struct{ Command, Guide string }
		ReportSettings *struct{ Format string }
		Link           string
		Error          struct{ Code string }
	}
	resultIn := func(dir string, wantExit int, args ...string) view {
		t.Helper()
		r := redpact(t, dir, env, append([]string{"result"}, args...)...)
		var out view
		if err := json.Unmarshal([]byte(r.stdout), &out); err != nil {
			t.Fatalf("result %v: stdout is not JSON: %v\n%s", args, err, r.stdout)
		}
		if r.code != wantExit {
			t.Fatalf("result %v: exit code = %d, want %d\n%s\n%s", args, r.code, wantExit, r.stdout, r.stderr)
		}
		return out
	}
	result := func(wantExit int, args ...string) view {
		t.Helper()
		return resultIn(dir, wantExit, args...)
	}

	// Before any summary the report is a draft made of facts alone.
	draft := result(0)
	if !draft.OK || draft.ID != checkoutID || draft.State != "draft" || draft.Version != 0 || draft.Summary != nil {
		t.Fatalf("first result = %+v, want a draft at version 0", draft)
	}
	if draft.Facts.Verdict == nil || draft.Facts.Verdict.State != "ready" || draft.Facts.RunID == "" || draft.Facts.Head == "" {
		t.Fatalf("facts = %+v, want the ready verdict of the run", draft.Facts)
	}
	if draft.Next.Command != "redpact result --summary-file <file>" || draft.ReportSettings == nil || draft.ReportSettings.Format != "html" || draft.Link != "http://"+info.Addr+"/#/reports/"+checkoutID {
		t.Fatalf("next %+v, reportSettings %+v, link %q", draft.Next, draft.ReportSettings, draft.Link)
	}
	if empty := result(2, "--summary", "  "); empty.Error.Code != "invalid_request" {
		t.Fatalf("empty summary: %+v, want invalid_request", empty)
	}

	// Without report settings reports are HTML.
	if markdown := result(2, "--summary", "Added the env test."); markdown.Error.Code != "invalid_request" || markdown.Next.Guide != "Error codes" || markdown.ReportSettings == nil || markdown.ReportSettings.Format != "html" {
		t.Fatalf("markdown summary: %+v, want invalid_request asking for HTML", markdown)
	}
	submitted := result(0, "--summary", "<p>Added the env test, because secrets must not reach tests.</p>")
	if submitted.State != "review" || submitted.Version != 1 || submitted.Summary == nil || submitted.Summary.Format != "html" || submitted.Summary.Stale || submitted.Next.Command != "" || submitted.Next.Guide != "Work report" {
		t.Fatalf("after the summary: %+v", submitted)
	}
	var checkout struct {
		Report *struct{ ID, State, SubmittedAt string }
	}
	get(t, info, "/api/v1/checkouts/"+checkoutID, &checkout)
	if checkout.Report == nil || checkout.Report.ID != checkoutID || checkout.Report.State != "review" || checkout.Report.SubmittedAt == "" {
		t.Fatalf("checkout report = %+v, want the report in review", checkout.Report)
	}
	// The commit the run tested carries the run's verdict.
	var repos []struct{ ID string }
	get(t, info, "/api/v1/repos", &repos)
	var graph struct {
		Commits []struct{ Verdict *string }
	}
	get(t, info, "/api/v1/repos/"+repos[0].ID+"/graph", &graph)
	if len(graph.Commits) != 1 || graph.Commits[0].Verdict == nil || *graph.Commits[0].Verdict != "ready" {
		t.Fatalf("graph commits = %+v, want the tested commit ready", graph.Commits)
	}

	// An edit not committed leaves the summary standing: only commits are
	// merged.
	writeFile(t, dir, "notes.txt", "an edit after the summary\n")
	if after := result(0); after.State != "review" || after.Summary.Stale {
		t.Fatalf("after an edit not committed: %+v, want it still in review", after)
	}
	// A report covers committed work only.
	if dirty := result(2, "--summary", "<p>With notes.</p>"); dirty.Error.Code != "uncommitted" || dirty.Next.Guide != "Error codes" {
		t.Fatalf("summary on changes not committed: %+v, want uncommitted", dirty)
	}
	// A commit after the summary leaves it in review, marked stale.
	gitIn(t, dir, "add", "notes.txt")
	gitIn(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "notes")
	if after := result(0); after.State != "review" || !after.Summary.Stale {
		t.Fatalf("after a commit: %+v, want review with a stale summary", after)
	}
	var got view
	if status := call(t, info, "POST", "/api/v1/reports/"+checkoutID+"/changeRequests", `{"body": "Explain the env test."}`, &got); status != 200 || got.State != "draft" || len(got.ChangeRequests) != 1 || !got.ChangeRequests[0].Open {
		t.Fatalf("change request: status %d, %+v", status, got)
	}

	// The agent finds the request in status, which asks the runtime.
	r := redpact(t, dir, env, "status")
	if r.code != 0 {
		t.Fatalf("status: exit code %d\n%s", r.code, r.stdout)
	}
	var status struct {
		Report *struct {
			State          string
			Version        int
			ChangeRequests []string
		}
		Next struct{ Command, Guide string }
	}
	if err := json.Unmarshal([]byte(r.stdout), &status); err != nil {
		t.Fatal(err)
	}
	if status.Report == nil || status.Report.State != "draft" || status.Report.Version != 1 || len(status.Report.ChangeRequests) != 1 || status.Report.ChangeRequests[0] != "Explain the env test." {
		t.Fatalf("status report = %+v", status.Report)
	}
	if status.Next.Command != "redpact test --full" {
		t.Fatalf("status next = %+v, want a full run for the change request", status.Next)
	}
	// A new summary closes it.
	if again := result(0, "--summary", "<p>Explained.</p>"); again.State != "review" || again.Version != 2 || again.ChangeRequests[0].Open {
		t.Fatalf("after the second summary: %+v", again)
	}

	// A worktree without a run has no report.
	other := t.TempDir()
	gitIn(t, other, "init", "-q")
	if untested := resultIn(other, 2); untested.OK || untested.Error.Code != "not_tested" || untested.Next.Guide != "Error codes" {
		t.Fatalf("result without a run = %+v, want not_tested", untested)
	}
}

// TestRuntimeRecoversAbandonedRuns leaves a run that a crashed runtime never
// finished and checks that the next runtime closes it.
func TestRuntimeRecoversAbandonedRuns(t *testing.T) {
	home := t.TempDir()
	const id = "20261201-100000-abcdef"
	stale := evidence.Run{
		Info:  evidence.Info{ID: id, CheckoutID: "0123456789ab", Worktree: t.TempDir(), Status: evidence.StatusRunning},
		Tests: []evidence.Test{{Name: "unit", Status: evidence.StatusRunning}},
	}
	if err := store.New(home).SaveRun(stale); err != nil {
		t.Fatal(err)
	}
	info := serve(t, home, runtimeEnv(home))

	var got struct {
		Status   string
		Warnings []string
		Tests    []struct{ Status, Detail string }
	}
	get(t, info, "/api/v1/runs/"+id, &got)
	if got.Status != "canceled" || len(got.Tests) != 1 || got.Tests[0].Status != "canceled" || got.Tests[0].Detail != evidence.AbandonedDetail {
		t.Fatalf("run = %+v, want it and its test canceled", got)
	}
	if !slices.Contains(got.Warnings, evidence.AbandonedWarning) {
		t.Fatalf("warnings = %q, want the abandoned warning", got.Warnings)
	}
}

// TestRebuiltBinaryReplacesRuntime runs two different dev builds one after
// the other and checks that the second replaces the first one's runtime
// instead of reusing it, since both call themselves "dev".
func TestRebuiltBinaryReplacesRuntime(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary again and runs go test in a fixture project")
	}
	first := binary(t)
	// -trimpath changes the binary without changing the code.
	second := filepath.Join(t.TempDir(), "redpact")
	if err := goBuild(second, "-trimpath"); err != nil {
		t.Fatal(err)
	}

	home := t.TempDir()
	dir := fixture(t, "go-basic")
	cleaned := map[int]bool{}
	runWith := func(bin string) api.Info {
		t.Helper()
		cmd := exec.Command(bin, "test")
		cmd.Dir, cmd.Env = dir, runtimeEnv(home)
		out, err := cmd.CombinedOutput()
		info, infoErr := api.ReadInfo(home)
		if infoErr == nil && !cleaned[info.PID] {
			cleaned[info.PID] = true
			t.Cleanup(func() {
				// The first runtime is already gone once it was replaced.
				if syscall.Kill(info.PID, 0) == nil {
					stopProcess(t, info)
				}
			})
		}
		if err != nil || infoErr != nil {
			t.Fatalf("%s test: %v, runtime.json: %v\n%s", bin, err, infoErr, out)
		}
		return info
	}

	old := runWith(first)
	replaced := runWith(second)
	if replaced.Version == old.Version || replaced.PID == old.PID {
		t.Fatalf("second build reused runtime %s (pid %d), want a new one", old.Version, old.PID)
	}
	deadline := time.Now().Add(10 * time.Second)
	for syscall.Kill(old.PID, 0) == nil {
		if time.Now().After(deadline) {
			t.Fatalf("old runtime pid %d still running", old.PID)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestSpawnedRuntime lets `redpact test` start its own runtime in the
// background.
func TestSpawnedRuntime(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test in a fixture project")
	}
	home := t.TempDir()
	dir := fixture(t, "go-basic")
	r := redpact(t, dir, runtimeEnv(home), "test")

	info, infoErr := api.ReadInfo(home)
	if infoErr == nil {
		t.Cleanup(func() { stopProcess(t, info) })
	}
	if r.code != 0 {
		t.Fatalf("redpact test: exit %d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
	}
	if infoErr != nil {
		t.Fatalf("no runtime.json after the run: %v", infoErr)
	}
	if !strings.Contains(r.stdout, `"link": "http://`+info.Addr) {
		t.Fatalf("stdout = %s, want a link to the spawned runtime", r.stdout)
	}
}

// TestSetupInANewRepository checks and writes settings through the runtime
// in a repository with no commit yet, where setup usually starts: the CLI
// finds the worktree's checkout first, so the runtime must take one that
// has no history.
func TestSetupInANewRepository(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test in a fixture project")
	}
	home := t.TempDir()
	env := gitEnv("REDPACT_HOME="+home, "REDPACT_NO_RUNTIME=")
	serve(t, home, env)
	dir := fixture(t, "go-basic")
	if err := os.Remove(filepath.Join(dir, ".redpact", "settings.json")); err != nil {
		t.Fatal(err)
	}
	proposal := filepath.Join(t.TempDir(), "proposal.json")
	writeFile(t, filepath.Dir(proposal), "proposal.json", `{"workspace": null, "tests": {"unit": {"mode": "in-process", "command": "go test ./..."}}}`)
	for _, step := range []struct {
		args []string
		want string
	}{
		{args: []string{"setup", "check", proposal}, want: `"state": "passed"`},
		{args: []string{"setup", "apply", proposal}, want: `"action": "created"`},
	} {
		r := redpact(t, dir, env, step.args...)
		if r.code != 0 || !strings.Contains(r.stdout, step.want) {
			t.Fatalf("%v = %d, %s (stderr %q); want 0 and %s", step.args, r.code, r.stdout, r.stderr, step.want)
		}
	}
}
