package e2e_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/config"
)

func TestVersion(t *testing.T) {
	// A dev build names itself by a hash of its binary.
	r := redpact(t, t.TempDir(), environ(), "version")
	if r.code != 0 || !regexp.MustCompile(`^dev\+[0-9a-f]{12}\n$`).MatchString(r.stdout) {
		t.Fatalf("version = %d, %q; want 0 and dev+<hash>", r.code, r.stdout)
	}
}

func TestUpdateRefusesASourceBuild(t *testing.T) {
	// A dev build never reaches the network: its checkout decides what it runs.
	r := redpact(t, t.TempDir(), environ("REDPACT_HOME="+t.TempDir()), "update")
	if r.code != 3 || !strings.Contains(r.stderr, "built from source") {
		t.Fatalf("update = %d, %q; want 3 and a source-build message", r.code, r.stderr)
	}
}

// TestContextWithoutRuntime prints the facts an agent checks first the way
// it does from its sandbox, and checks the binary writes no skill: the
// person installs the skill apart from Redpact.
func TestContextWithoutRuntime(t *testing.T) {
	home := t.TempDir()
	parent := t.TempDir()
	writeFile(t, parent, "hidden", "")
	r := redpact(t, t.TempDir(), environ("HOME="+home, "REDPACT_HOME="+filepath.Join(parent, "hidden"), "REDPACT_NO_RUNTIME="), "context")
	var out struct {
		OK       bool
		Contract int
		Report   struct{ Format string }
	}
	if err := json.Unmarshal([]byte(r.stdout), &out); r.code != 0 || err != nil || !out.OK || out.Contract != api.Contract || out.Report.Format != "html" {
		t.Fatalf("context = %d, %q (stderr %q); want 0 and the contract", r.code, r.stdout, r.stderr)
	}
	entries, err := os.ReadDir(home)
	if err != nil || len(entries) != 0 {
		t.Fatalf("home = %v, %v; want nothing written", entries, err)
	}
}

// TestSetupScanWithoutRuntime runs `redpact setup scan` the way a setup
// agent does: its sandbox cannot read the data folder or reach the runtime,
// so the scan, which only reads the worktree, must run in its own process.
func TestSetupScanWithoutRuntime(t *testing.T) {
	dir := fixture(t, "go-basic")
	// A file where the data folder should be stands in for one the sandbox
	// hides: no runtime can be found or started there.
	parent := t.TempDir()
	writeFile(t, parent, "hidden", "")
	r := redpact(t, dir, gitEnv("REDPACT_HOME="+filepath.Join(parent, "hidden"), "REDPACT_NO_RUNTIME="), "setup", "scan")
	var out struct {
		OK         bool `json:"ok"`
		Candidates []struct {
			Command string `json:"command"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &out); err != nil || r.code != 0 || !out.OK || len(out.Candidates) == 0 {
		t.Fatalf("setup scan = %d, %s (stderr %q); want 0 and guessed commands", r.code, r.stdout, r.stderr)
	}
}

// TestSchemaWithoutRuntime prints a schema the way an agent does from its
// sandbox, where no runtime can be found or started.
func TestSchemaWithoutRuntime(t *testing.T) {
	parent := t.TempDir()
	writeFile(t, parent, "hidden", "")
	r := redpact(t, t.TempDir(), environ("REDPACT_HOME="+filepath.Join(parent, "hidden"), "REDPACT_NO_RUNTIME="), "schema", "settings")
	var out struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &out); err != nil || r.code != 0 || out.Title != "Redpact settings" {
		t.Fatalf("schema settings = %d, %s (stderr %q); want 0 and the settings schema", r.code, r.stdout, r.stderr)
	}
}

// TestFixtureSettings keeps every fixture's settings valid, including those
// whose end-to-end tests skip for a missing tool.
func TestFixtureSettings(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join(fixtures, "*", ".redpact", "settings.json"))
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

// localEnv runs `redpact test` in its own process, recording in home.
func localEnv(home string) []string {
	return environ("REDPACT_HOME="+home, "REDPACT_NO_RUNTIME=1")
}

// TestGoFixture runs the binary against a Go project in a fresh git
// repository, the way an agent would from its worktree.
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
			dir := fixture(t, "go-basic")
			for name, content := range tt.files {
				writeFile(t, dir, name, content)
			}

			r := redpact(t, filepath.Join(dir, "calc"), localEnv(home), "test")
			if r.code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d\nstdout:\n%s\nstderr:\n%s", r.code, tt.wantCode, r.stdout, r.stderr)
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
			if err := json.Unmarshal([]byte(r.stdout), &out); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%s", err, r.stdout)
			}
			if len(out.Tests) != 1 || out.Tests[0].Result != tt.wantResult || out.Verdict.State != tt.wantVerdict {
				t.Fatalf("output = %s, want result %s and verdict %s", r.stdout, tt.wantResult, tt.wantVerdict)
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
			if !strings.Contains(string(log), tt.wantFailure) || !strings.Contains(r.stderr, tt.wantFailure) {
				t.Fatalf("log = %q, stderr = %q; want both to show %q", log, r.stderr, tt.wantFailure)
			}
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
	modules, err := filepath.Abs(filepath.Join(fixtures, "ts-vitest", "web", "node_modules"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(modules, ".bin", "vitest")); err != nil {
		t.Skip("testdata/fixtures/ts-vitest/web/node_modules is missing; run npm install there to run this test")
	}
	tests := []struct {
		name        string
		files       map[string]string
		wantCode    int
		wantResult  string
		wantVerdict string
		wantFailure string // text the log must show
	}{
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
			for name, content := range tt.files {
				writeFile(t, dir, name, content)
			}

			r := redpact(t, dir, localEnv(t.TempDir()), "test")
			if r.code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d\nstdout:\n%s\nstderr:\n%s", r.code, tt.wantCode, r.stdout, r.stderr)
			}
			var out struct {
				Verdict struct{ State string }
				Tests   []struct{ Result string }
			}
			if err := json.Unmarshal([]byte(r.stdout), &out); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%s", err, r.stdout)
			}
			if len(out.Tests) != 1 || out.Tests[0].Result != tt.wantResult || out.Verdict.State != tt.wantVerdict {
				t.Fatalf("output = %s, want result %s and verdict %s\nstderr:\n%s", r.stdout, tt.wantResult, tt.wantVerdict, r.stderr)
			}
			if !strings.Contains(r.stderr, tt.wantFailure) {
				t.Fatalf("stderr = %q, want the log to show %q", r.stderr, tt.wantFailure)
			}
		})
	}
}
