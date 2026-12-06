package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/domain/ident"
)

// workspaceImage is a small image with sh and tar already on this machine;
// the test never pulls one.
func workspaceImage(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("needs Docker")
	}
	if exec.Command("docker", "info").Run() != nil {
		t.Skip("Docker is not running")
	}
	candidates := []string{"alpine:3", "busybox:latest", "redis:7-alpine"}
	if img := os.Getenv("REDPACT_TEST_IMAGE"); img != "" {
		candidates = []string{img}
	}
	for _, img := range candidates {
		if exec.Command("docker", "image", "inspect", img).Run() == nil {
			return img
		}
	}
	t.Skipf("none of %v is on this machine; set REDPACT_TEST_IMAGE", candidates)
	return ""
}

func TestWorkspaceRun(t *testing.T) {
	img := workspaceImage(t)
	home := t.TempDir()
	t.Setenv("REDPACT_HOME", home)
	t.Setenv(noRuntimeEnv, "1")
	label := "label=redpact.home=" + ident.Repo(home)
	t.Cleanup(func() {
		for _, kind := range [][]string{{"ps", "-aq"}, {"volume", "ls", "-q"}, {"network", "ls", "-q"}} {
			out, _ := exec.Command("docker", append(kind, "--filter", label)...).Output()
			for _, id := range strings.Fields(string(out)) {
				rm := map[string][]string{"ps": {"rm", "-f"}, "volume": {"volume", "rm", "-f"}, "network": {"network", "rm"}}[kind[0]]
				_ = exec.Command("docker", append(rm, id)...).Run()
			}
		}
	})

	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	writeRepoFile(t, repo, ".gitignore", "build/\n")
	writeRepoFile(t, repo, "greeting.txt", "hello\n")
	settings := `{
  "tests": {"unit": {"mode": "in-process",
    "command": "cat build/marker 2>/dev/null; echo run >> build/marker || { mkdir -p build && echo run >> build/marker; }; case \"$PATH\" in *homebrew*|*/Users/*) echo LEAK-$((40+2)); exit 9;; esac; grep -q hello greeting.txt"}},
  "workspace": {"image": "` + img + `"}
}`
	writeRepoFile(t, repo, ".redpact/settings.json", settings)
	t.Chdir(repo)

	runOnce := func() (int, string) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"test", "unit"}, &stdout, &stderr)
		return code, stdout.String() + stderr.String()
	}
	code, out := runOnce()
	if code != 0 || !strings.Contains(out, "workspace synced (every file)") {
		t.Fatalf("first run: exit %d\n%s", code, out)
	}

	writeRepoFile(t, repo, "greeting.txt", "bye\n")
	code, out = runOnce()
	if code != 1 {
		t.Fatalf("second run: exit %d, want 1 since greeting.txt changed\n%s", code, out)
	}
	if !strings.Contains(out, "workspace synced (changes): copied 1 file(s), deleted 0") {
		t.Fatalf("second run did not copy only the change:\n%s", out)
	}
	// build/ is ignored, so only the volume kept the first run's marker.
	if !strings.Contains(out, "run\n") {
		t.Fatalf("second run did not see the first run's build output:\n%s", out)
	}
	if strings.Contains(out, "LEAK-42") {
		t.Fatalf("the host's PATH reached the container:\n%s", out)
	}
	// The session's container stays up for review and the second run
	// used it (decision 0029).
	if strings.Contains(out, "starting the workspace container") {
		t.Fatalf("second run started a container instead of using the session's:\n%s", out)
	}
	running := func(filter string) []string {
		ps, _ := exec.Command("docker", "ps", "-q", "--filter", label, "--filter", filter).Output()
		return strings.Fields(string(ps))
	}
	if ids := running("label=redpact.keep=session"); len(ids) != 1 {
		t.Fatalf("running session containers = %q, want one", ids)
	}

	// Changing to run scope ends the previous session.
	writeRepoFile(t, repo, ".redpact/settings.json", strings.Replace(settings, `"image"`, `"keep": "run", "image"`, 1))
	if code, out = runOnce(); code != 1 {
		t.Fatalf("run with keep run: exit %d\n%s", code, out)
	}
	all, _ := exec.Command("docker", "ps", "-aq", "--filter", label, "--filter", "label=redpact.kind=workspace").Output()
	if ids := strings.Fields(string(all)); len(ids) != 0 {
		t.Fatalf("workspace containers = %q, want none after switching to run scope", ids)
	}
}

func writeRepoFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSnapshotScriptStaysInRepository(t *testing.T) {
	root := t.TempDir()
	secret := filepath.Join(t.TempDir(), "seed.sh")
	if err := os.WriteFile(secret, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(root, "seed.sh")); err != nil {
		t.Fatal(err)
	}
	if _, err := (files{}).ReadScript(root, "seed.sh"); err == nil {
		t.Fatal("read a seed outside its repository")
	}
}
