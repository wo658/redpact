// Package e2e_test drives the built redpact binary from outside: each test
// runs it as a subprocess and talks HTTP to the runtime it serves, so no
// production code carries a hook for tests.
package e2e_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/api"
)

// bin is the binary TestMain built, or "" in -short mode.
var bin string

func TestMain(m *testing.M) {
	flag.Parse()
	os.Exit(buildAndRun(m))
}

func buildAndRun(m *testing.M) int {
	// Building takes seconds; -short skips every test that needs the binary.
	if testing.Short() {
		return m.Run()
	}
	dir, err := os.MkdirTemp("", "redpact-e2e-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	bin = filepath.Join(dir, "redpact")
	if err := goBuild(bin); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

// goBuild builds ./cmd/redpact at path; flags change the binary, not the code.
func goBuild(path string, flags ...string) error {
	args := append([]string{"build", "-o", path}, flags...)
	cmd := exec.Command("go", append(args, "./cmd/redpact")...)
	cmd.Dir = ".."
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go build: %v\n%s", err, out)
	}
	return nil
}

// binary returns the built binary, skipping the test in -short mode.
func binary(t *testing.T) string {
	t.Helper()
	if bin == "" {
		t.Skip("runs the built binary")
	}
	inputs.Do(func() { inputsErr = readInputs() })
	if inputsErr != nil {
		t.Fatal(inputsErr)
	}
	return bin
}

var (
	inputs    sync.Once
	inputsErr error
)

// readInputs opens every file the binary is built from. go test caches a
// result by the files a test opens, and this package imports little of
// what it runs, so without this a changed source could replay an old pass.
// It runs inside a test because TestMain's reads are not logged.
func readInputs() error {
	for _, name := range []string{"go.mod", "go.sum"} {
		if err := touch(filepath.Join("..", name)); err != nil {
			return err
		}
	}
	for _, root := range []string{"cmd", "internal", "skills", "web"} {
		err := filepath.WalkDir(filepath.Join("..", root), func(path string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case d.IsDir() && (d.Name() == "node_modules" || d.Name() == "dist"):
				return filepath.SkipDir
			case d.IsDir() || strings.HasSuffix(path, "_test.go"):
				return nil
			}
			return touch(path)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func touch(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	return f.Close()
}

// environ is this process's environment with each "NAME=value" in set
// replacing its name; a bare "NAME" removes it.
func environ(set ...string) []string {
	out := []string{}
	names := map[string]bool{}
	for _, kv := range set {
		name, _, _ := strings.Cut(kv, "=")
		names[name] = true
	}
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if !names[name] {
			out = append(out, kv)
		}
	}
	for _, kv := range set {
		if strings.Contains(kv, "=") {
			out = append(out, kv)
		}
	}
	return out
}

// result is how one redpact command ended.
type result struct {
	code           int
	stdout, stderr string
}

// redpact runs the binary in dir with env and waits for it.
func redpact(t *testing.T, dir string, env []string, args ...string) result {
	t.Helper()
	cmd := exec.Command(binary(t), args...)
	cmd.Dir, cmd.Env = dir, env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("redpact %v: %v", args, err)
	}
	return result{code: cmd.ProcessState.ExitCode(), stdout: stdout.String(), stderr: stderr.String()}
}

// serve starts `redpact serve` on home and returns its runtime once it
// answers. Cleanup asks it to shut down and checks it left cleanly.
func serve(t *testing.T, home string, env []string) api.Info {
	t.Helper()
	cmd := exec.Command(binary(t), "serve")
	cmd.Dir, cmd.Env = t.TempDir(), env
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = io.Discard, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	info := waitForRuntime(t, home)
	t.Cleanup(func() {
		shutdown(t, info)
		select {
		case err := <-exited:
			if err != nil {
				t.Errorf("serve: %v\n%s", err, stderr.String())
			}
		case <-time.After(10 * time.Second):
			_ = cmd.Process.Kill()
			t.Error("serve did not stop")
		}
		if _, err := os.Stat(filepath.Join(home, "runtime.json")); !os.IsNotExist(err) {
			t.Errorf("runtime.json left behind: %v", err)
		}
	})
	return info
}

func waitForRuntime(t *testing.T, home string) api.Info {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if info, err := api.ReadInfo(home); err == nil {
			return info
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the runtime did not start")
	return api.Info{}
}

// call sends body as JSON (none when empty), decodes the JSON answer into
// out when out is set, and returns the status.
func call(t *testing.T, info api.Info, method, path, body string, out any) int {
	t.Helper()
	req, err := http.NewRequest(method, "http://"+info.Addr+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+info.Token)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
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

// get reads path into out and fails unless it answers 200.
func get(t *testing.T, info api.Info, path string, out any) {
	t.Helper()
	if code := call(t, info, "GET", path, "", out); code != http.StatusOK {
		t.Fatalf("GET %s: %d", path, code)
	}
}

func shutdown(t *testing.T, info api.Info) {
	t.Helper()
	req, _ := http.NewRequest("POST", "http://"+info.Addr+"/api/v1/runtime:shutdown", nil)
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
func stopProcess(t *testing.T, info api.Info) {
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
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// gitEnv keeps the user's Git config and a commit hook's exported author
// out of the repositories tests make: their own config is the identity.
func gitEnv(set ...string) []string {
	return environ(append([]string{
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_AUTHOR_DATE",
		"GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL", "GIT_COMMITTER_DATE",
	}, set...)...)
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = dir, gitEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

// fixtures is where the fixture projects live, from this package's folder.
var fixtures = filepath.Join("..", "testdata", "fixtures")

// fixture copies a fixture project into a new git repository, leaving out
// installed node_modules.
func fixture(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(fixtures, name)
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
	gitIn(t, dir, "init", "-q")
	return dir
}
