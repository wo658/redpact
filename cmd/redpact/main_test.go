package main

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/infra/daemon"
	"github.com/wo658/redpact/internal/infra/store"
)

func TestVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	// A dev build names itself by a hash of its binary.
	if code := run([]string{"version"}, &stdout, &stderr); code != 0 || !regexp.MustCompile(`^dev\+[0-9a-f]{12}\n$`).MatchString(stdout.String()) {
		t.Fatalf("run(version) = %d, %q; want 0 and dev+<hash>", code, stdout.String())
	}
}

func TestGuide(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"guide"}, &stdout, &stderr); code != 0 || !strings.HasPrefix(stdout.String(), "# Redpact\n") {
		t.Fatalf("run(guide) = %d, %q; want 0 and the guide", code, stdout.String())
	}
}

func TestStatus(t *testing.T) {
	tests := []struct {
		name     string
		settings string // empty: keep the fixture's settings
		remove   bool
		wantCode int
		wantNext string
	}{
		{name: "valid settings", wantCode: 0, wantNext: "Run `redpact test` to run the tests your changes touch."},
		{name: "invalid settings", settings: `{"tests": {}}`, wantCode: 2},
		{name: "no settings", remove: true, wantCode: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := fixture(t, "go-basic")
			path := filepath.Join(dir, ".redpact", "settings.json")
			if tt.settings != "" {
				if err := os.WriteFile(path, []byte(tt.settings), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if tt.remove {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(filepath.Join(dir, "calc"))
			var stdout, stderr bytes.Buffer
			code := run([]string{"status"}, &stdout, &stderr)
			var out struct {
				OK       bool
				Worktree string
				Settings struct{ Tests []string }
				Next     string
			}
			if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
			}
			if code != tt.wantCode || out.OK != (tt.wantCode == 0) || out.Worktree == "" {
				t.Fatalf("exit code = %d, output %s; want exit %d", code, stdout.String(), tt.wantCode)
			}
			if tt.wantNext != "" && (out.Next != tt.wantNext || len(out.Settings.Tests) != 1) {
				t.Fatalf("output = %s, want next %q and the unit test", stdout.String(), tt.wantNext)
			}
		})
	}
}

func TestSkillsInstall(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".claude", "skills", "redpact", "SKILL.md")
	for _, want := range []string{"created", "unchanged"} {
		var stdout, stderr bytes.Buffer
		code := run([]string{"skills", "install"}, &stdout, &stderr)
		var out struct{ Path, Action string }
		if err := json.Unmarshal(stdout.Bytes(), &out); err != nil || code != 0 || out.Path != path || out.Action != want {
			t.Fatalf("install = %d, %s; want 0, %s at %s", code, stdout.String(), want, path)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "redpact guide") {
		t.Fatalf("skill = %q, %v; want the connector", data, err)
	}

	if err := os.WriteFile(path, []byte("my own skill\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"skills", "install"}, &stdout, &stderr); code != 2 || !strings.Contains(stdout.String(), "skill_conflict") {
		t.Fatalf("install over a foreign file = %d, %s; want 2 and skill_conflict", code, stdout.String())
	}
}

// TestGoFixture runs the real binary wiring against a Go project in a fresh
// git repository, the way an agent would from its worktree.
func TestGoFixture(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test in a fixture project")
	}
	tests := []struct {
		name        string
		files       map[string]string
		wantCode    int
		wantResult  string
		wantVerdict string
		wantFailure string
	}{
		{
			name:        "passing tests",
			wantCode:    0,
			wantResult:  "passed",
			wantVerdict: "ready",
		},
		{
			name: "a failing test",
			files: map[string]string{
				"calc/broken_test.go": "package calc\n\nimport \"testing\"\n\nfunc TestBroken(t *testing.T) {\n\tt.Fatal(\"broken on purpose\")\n}\n",
			},
			wantCode:    1,
			wantResult:  "failed",
			wantVerdict: "unverified",
			wantFailure: "TestBroken",
		},
		{
			name: "code that does not compile",
			files: map[string]string{
				"calc/bad.go": "package calc\n\nfunc Bad() int { return \"x\" }\n",
			},
			wantCode:    1,
			wantResult:  "failed",
			wantVerdict: "unverified",
			wantFailure: "cannot use \"x\"",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("REDPACT_HOME", home)
			t.Setenv(noRuntimeEnv, "1")
			dir := fixture(t, "go-basic")
			for name, content := range tt.files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(filepath.Join(dir, "calc"))

			var stdout, stderr bytes.Buffer
			code := run([]string{"test"}, &stdout, &stderr)
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d\nstdout:\n%s\nstderr:\n%s", code, tt.wantCode, stdout.String(), stderr.String())
			}
			var out struct {
				ID         string
				CheckoutID string
				StartedAt  string
				Source     struct {
					Start, End *struct{ Commit, Changes string }
				}
				Verdict struct{ State string }
				Tests   []struct {
					Result     string
					DurationMs *int64
				}
			}
			if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
			}
			if len(out.Tests) != 1 || out.Tests[0].Result != tt.wantResult || out.Verdict.State != tt.wantVerdict {
				t.Fatalf("output = %s, want result %s and verdict %s", stdout.String(), tt.wantResult, tt.wantVerdict)
			}
			if !regexp.MustCompile(`^\d{8}-\d{6}-[0-9a-f]{6}$`).MatchString(out.ID) || len(out.CheckoutID) != 12 || out.StartedAt == "" {
				t.Fatalf("id %q, checkoutId %q, startedAt %q; want them set", out.ID, out.CheckoutID, out.StartedAt)
			}
			if out.Source.Start == nil || out.Source.End == nil || *out.Source.Start != *out.Source.End {
				t.Fatalf("source = %+v, want equal start and end states", out.Source)
			}
			if out.Tests[0].DurationMs == nil {
				t.Fatalf("test = %+v, want a duration", out.Tests[0])
			}

			// The run is recorded in the data folder.
			runDir := filepath.Join(home, "runs", out.ID)
			if _, err := os.Stat(filepath.Join(runDir, "run.json")); err != nil {
				t.Fatalf("run record: %v", err)
			}
			// The log is how people and agents learn what failed.
			log, err := os.ReadFile(filepath.Join(runDir, "logs", "unit.log"))
			if err != nil {
				t.Fatalf("unit log: %v", err)
			}
			if !strings.Contains(string(log), tt.wantFailure) || !strings.Contains(stderr.String(), tt.wantFailure) {
				t.Fatalf("log = %q, stderr = %q; want both to show %q", log, stderr.String(), tt.wantFailure)
			}
		})
	}
}

// TestRuntime runs `redpact test` against a runtime served by this process,
// the way an agent's CLI talks to the user's runtime.
func TestRuntime(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test in a fixture project")
	}
	home := t.TempDir()
	t.Setenv("REDPACT_HOME", home)
	t.Setenv(noRuntimeEnv, "")
	// The secret must not reach the test command; the fixture's test prints
	// what it sees.
	t.Setenv("REDPACT_E2E_TOKEN", "do-not-leak")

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
		if _, err := os.Stat(filepath.Join(home, "runtime.json")); !os.IsNotExist(err) {
			t.Errorf("runtime.json left behind: %v", err)
		}
	})

	dir := fixture(t, "go-basic")
	writeFile(t, dir, "calc/env_test.go", "package calc\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestEnv(t *testing.T) {\n\tif os.Getenv(\"REDPACT_E2E_TOKEN\") != \"\" {\n\t\tt.Fatal(\"a secret reached the test\")\n\t}\n}\n")
	// A commit gives the API some history to read.
	for _, args := range [][]string{{"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "fixture"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	t.Chdir(filepath.Join(dir, "calc"))
	var stdout, stderr bytes.Buffer
	// Only a full run can be ready (decision 0016).
	if code := run([]string{"test", "--full"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	var out struct {
		ID, Link string
		Verdict  struct{ State string }
	}
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
	}
	if out.Verdict.State != "ready" || out.Link != "http://"+info.Addr+"/#/runs/"+out.ID {
		t.Fatalf("output = %s, want a ready verdict and a link", stdout.String())
	}
	if !strings.Contains(stderr.String(), "redpact: unit: passed") {
		t.Fatalf("stderr = %q, want the progress streamed from the runtime", stderr.String())
	}

	// The web and agents read the same run from the API.
	var got struct {
		ID    string
		Tests []struct{ Name, Result string }
	}
	apiGet(t, info, "/api/runs/"+out.ID, &got)
	if got.ID != out.ID || len(got.Tests) != 1 || got.Tests[0].Name != "unit" || got.Tests[0].Result != "passed" {
		t.Fatalf("API run = %+v, want the run with its passed test", got)
	}
	var checkouts []struct{ ID, LastRunID string }
	apiGet(t, info, "/api/checkouts", &checkouts)
	if len(checkouts) != 1 || checkouts[0].LastRunID != out.ID {
		t.Fatalf("checkouts = %+v, want one with the run", checkouts)
	}

	// The repository's history is readable through its repo ID.
	var repos []struct{ ID, Base string }
	apiGet(t, info, "/api/repos", &repos)
	if len(repos) != 1 || repos[0].Base == "" {
		t.Fatalf("repos = %+v, want one with a base", repos)
	}
	var graph struct {
		Commits  []struct{ SHA, Message string }
		Branches []struct{ Name, CheckoutID string }
	}
	apiGet(t, info, "/api/repos/"+repos[0].ID+"/graph", &graph)
	if len(graph.Commits) != 1 || graph.Commits[0].Message != "fixture" || len(graph.Branches) != 1 || graph.Branches[0].CheckoutID != checkouts[0].ID {
		t.Fatalf("graph = %+v, want the fixture commit on the checkout's branch", graph)
	}
	type change struct {
		Path, Status string
		New          []string
	}
	var changes struct{ Files []change }
	apiGet(t, info, "/api/repos/"+repos[0].ID+"/commits/"+graph.Commits[0].SHA+"/changes", &changes)
	if !slices.ContainsFunc(changes.Files, func(f change) bool {
		return f.Path == "calc/env_test.go" && f.Status == "added" && len(f.New) > 0
	}) {
		t.Fatalf("changes = %+v, want calc/env_test.go added with its lines", changes)
	}

	reportFlow(t, info, checkouts[0].ID)
}

// TestRuntimeRecoversAbandonedRuns leaves a run that a crashed runtime never
// finished and checks that the next runtime closes it.
func TestRuntimeRecoversAbandonedRuns(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REDPACT_HOME", home)
	const id = "20261201-100000-abcdef"
	stale := evidence.Run{
		Info:  evidence.Info{ID: id, CheckoutID: "0123456789ab", Worktree: t.TempDir(), Status: evidence.Running},
		Tests: []evidence.Test{{Name: "unit", Status: evidence.Running}},
	}
	if err := store.New(home).SaveRun(stale); err != nil {
		t.Fatal(err)
	}

	served := make(chan int, 1)
	go func() { served <- run([]string{"serve"}, io.Discard, io.Discard) }()
	info := waitForRuntime(t, home)
	t.Cleanup(func() {
		shutdown(t, info)
		select {
		case <-served:
		case <-time.After(10 * time.Second):
			t.Error("serve did not stop")
		}
	})

	var got struct {
		Status   string
		Warnings []string
		Tests    []struct{ Status, Detail string }
	}
	apiGet(t, info, "/api/runs/"+id, &got)
	if got.Status != "canceled" || len(got.Tests) != 1 || got.Tests[0].Status != "canceled" || got.Tests[0].Detail != evidence.AbandonedDetail {
		t.Fatalf("run = %+v, want it and its test canceled", got)
	}
	if !slices.Contains(got.Warnings, evidence.AbandonedWarning) {
		t.Fatalf("warnings = %q, want the abandoned warning", got.Warnings)
	}
	// The run list comes from the index, which must see the recovered record.
	var list []struct{ ID, Status string }
	apiGet(t, info, "/api/runs", &list)
	if len(list) != 1 || list[0].ID != id || list[0].Status != "canceled" {
		t.Fatalf("run list = %+v, want the recovered run canceled", list)
	}
}

// TestRebuiltBinaryReplacesRuntime runs two different dev builds one after
// the other and checks that the second replaces the first one's runtime
// instead of reusing it, since both call themselves "dev".
func TestRebuiltBinaryReplacesRuntime(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary twice and runs go test in a fixture project")
	}
	tmp := t.TempDir()
	build := func(name string, flags ...string) string {
		t.Helper()
		bin := filepath.Join(tmp, name)
		args := append([]string{"build", "-o", bin}, flags...)
		if out, err := exec.Command("go", append(args, ".")...).CombinedOutput(); err != nil {
			t.Fatalf("go build: %v\n%s", err, out)
		}
		return bin
	}
	// -trimpath changes the binary without changing the code.
	first, second := build("first"), build("second", "-trimpath")

	home := t.TempDir()
	dir := fixture(t, "go-basic")
	cleaned := map[int]bool{}
	runWith := func(bin string) daemon.Info {
		t.Helper()
		cmd := exec.Command(bin, "test")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "REDPACT_HOME="+home, noRuntimeEnv+"=")
		out, err := cmd.CombinedOutput()
		info, infoErr := daemon.ReadInfo(home)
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
			t.Fatalf("%s test: %v, runtime.json: %v\n%s", filepath.Base(bin), err, infoErr, out)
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

// TestSpawnedRuntime builds the binary and lets `redpact test` start its own
// runtime in the background.
func TestSpawnedRuntime(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary and runs go test in a fixture project")
	}
	bin := filepath.Join(t.TempDir(), "redpact")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	home := t.TempDir()
	dir := fixture(t, "go-basic")
	cmd := exec.Command(bin, "test")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "REDPACT_HOME="+home, noRuntimeEnv+"=")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()

	info, infoErr := daemon.ReadInfo(home)
	if infoErr == nil {
		t.Cleanup(func() { stopProcess(t, info) })
	}
	if err != nil {
		t.Fatalf("redpact test: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}
	if infoErr != nil {
		t.Fatalf("no runtime.json after the run: %v", infoErr)
	}
	if !strings.Contains(stdout.String(), `"link": "http://`+info.Addr) {
		t.Fatalf("stdout = %s, want a link to the spawned runtime", stdout.String())
	}
}

func waitForRuntime(t *testing.T, home string) daemon.Info {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if info, err := daemon.ReadInfo(home); err == nil {
			return info
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the runtime did not start")
	return daemon.Info{}
}

func apiGet(t *testing.T, info daemon.Info, path string, out any) {
	t.Helper()
	req, _ := http.NewRequest("GET", "http://"+info.Addr+path, nil)
	req.Header.Set("Authorization", "Bearer "+info.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("GET %s: %s", path, resp.Status)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		t.Fatal(err)
	}
}

func shutdown(t *testing.T, info daemon.Info) {
	t.Helper()
	req, _ := http.NewRequest("POST", "http://"+info.Addr+"/api/shutdown", nil)
	req.Header.Set("Authorization", "Bearer "+info.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Errorf("shutdown: %v", err)
		return
	}
	resp.Body.Close()
}

// stopProcess shuts a spawned runtime down and waits until its process is
// gone, killing it if it lingers.
func stopProcess(t *testing.T, info daemon.Info) {
	t.Helper()
	shutdown(t, info)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if syscall.Kill(info.PID, 0) != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = syscall.Kill(info.PID, syscall.SIGKILL)
	t.Errorf("runtime %d did not stop after shutdown", info.PID)
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestFixtureSettings keeps every fixture's settings valid, including those
// whose end-to-end tests skip for a missing tool.
func TestFixtureSettings(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "testdata", "fixtures", "*", ".redpact", "settings.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no fixture settings found: %v", err)
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, warnings, err := config.Parse(data); err != nil || len(warnings) > 0 {
			t.Errorf("%s: err = %v, warnings = %v", path, err, warnings)
		}
	}
}

// fixtureCase is one run of `redpact test` against a fixture project.
type fixtureCase struct {
	name        string
	files       map[string]string
	wantCode    int
	wantResult  string
	wantVerdict string
	wantFailure string // text the log must show
}

// runFixture writes the case's extra files into dir, runs `redpact test`
// from workdir (relative to dir) and checks the output.
func runFixture(t *testing.T, dir, workdir string, tt fixtureCase) {
	t.Helper()
	t.Setenv("REDPACT_HOME", t.TempDir())
	t.Setenv(noRuntimeEnv, "1")
	for name, content := range tt.files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(filepath.Join(dir, workdir))

	var stdout, stderr bytes.Buffer
	code := run([]string{"test"}, &stdout, &stderr)
	if code != tt.wantCode {
		t.Fatalf("exit code = %d, want %d\nstdout:\n%s\nstderr:\n%s", code, tt.wantCode, stdout.String(), stderr.String())
	}
	var out struct {
		Verdict struct{ State string }
		Tests   []struct{ Result string }
	}
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
	}
	if len(out.Tests) != 1 || out.Tests[0].Result != tt.wantResult || out.Verdict.State != tt.wantVerdict {
		t.Fatalf("output = %s, want result %s and verdict %s\nstderr:\n%s", stdout.String(), tt.wantResult, tt.wantVerdict, stderr.String())
	}
	if !strings.Contains(stderr.String(), tt.wantFailure) {
		t.Fatalf("stderr = %q, want the log to show %q", stderr.String(), tt.wantFailure)
	}
}

// TestKotlinGradleFixture runs Gradle in a Kotlin project. It needs gradle
// and a Java runtime on PATH.
func TestKotlinGradleFixture(t *testing.T) {
	if testing.Short() {
		t.Skip("runs gradle in a fixture project")
	}
	if _, err := exec.LookPath("gradle"); err != nil {
		t.Skip("gradle is not on PATH; install Gradle and a JDK to run this test")
	}
	if err := exec.Command("java", "-version").Run(); err != nil {
		t.Skip("no Java runtime found; install a JDK to run this test")
	}
	tests := []fixtureCase{
		{name: "passing tests", wantCode: 0, wantResult: "passed", wantVerdict: "ready"},
		{
			name: "a failing test",
			files: map[string]string{
				"src/test/kotlin/com/example/calc/BrokenTest.kt": "package com.example.calc\n\nimport kotlin.test.Test\nimport kotlin.test.fail\n\nclass BrokenTest {\n    @Test\n    fun brokenOnPurpose() {\n        fail(\"broken on purpose\")\n    }\n}\n",
			},
			wantCode: 1, wantResult: "failed", wantVerdict: "unverified", wantFailure: "brokenOnPurpose",
		},
		{
			name: "code that does not compile",
			files: map[string]string{
				"src/main/kotlin/com/example/calc/Bad.kt": "package com.example.calc\n\nfun bad(): Int = \"x\"\n",
			},
			wantCode: 1, wantResult: "failed", wantVerdict: "unverified", wantFailure: "Bad.kt",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runFixture(t, fixture(t, "kotlin-gradle"), filepath.Join("src", "main"), tt)
		})
	}
}

// TestVitestFixture runs vitest in the subfolder that `dir` names. It needs
// the fixture's dependencies: run npm install in
// testdata/fixtures/ts-vitest/web first.
func TestVitestFixture(t *testing.T) {
	if testing.Short() {
		t.Skip("runs vitest in a fixture project")
	}
	modules, err := filepath.Abs(filepath.Join("..", "..", "testdata", "fixtures", "ts-vitest", "web", "node_modules"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(modules, ".bin", "vitest")); err != nil {
		t.Skip("testdata/fixtures/ts-vitest/web/node_modules is missing; run npm install there to run this test")
	}
	tests := []fixtureCase{
		{name: "passing tests", wantCode: 0, wantResult: "passed", wantVerdict: "ready"},
		{
			name: "a failing test",
			files: map[string]string{
				"web/src/broken.test.ts": "import { expect, it } from \"vitest\";\n\nit(\"broken on purpose\", () => {\n  expect(1).toBe(2);\n});\n",
			},
			wantCode: 1, wantResult: "failed", wantVerdict: "unverified", wantFailure: "broken on purpose",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := fixture(t, "ts-vitest")
			// Copying node_modules would be slow and its .bin links cannot be
			// copied, so the test links the installed folder instead.
			if err := os.Symlink(modules, filepath.Join(dir, "web", "node_modules")); err != nil {
				t.Fatal(err)
			}
			runFixture(t, dir, ".", tt)
		})
	}
}

// fixture copies a fixture project into a new git repository, leaving out
// installed node_modules.
func fixture(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join("..", "..", "testdata", "fixtures", name)
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		switch {
		case d.IsDir() && d.Name() == "node_modules":
			return filepath.SkipDir
		case d.IsDir():
			return os.MkdirAll(filepath.Join(dir, rel), 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, rel), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	return dir
}
