package container

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// testImage returns a small image with sh and tar that is already on this
// machine; tests never pull one.
func testImage(t *testing.T) string {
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

func dockerOut(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestWorkspace(t *testing.T) {
	img := testImage(t)
	ctx := context.Background()
	id := dockerOut(t, "run", "-d", "--rm", "--entrypoint", "sleep", img, "300")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", id).Run() })
	dockerOut(t, "exec", id, "mkdir", "-p", "/workspace/build")
	dockerOut(t, "exec", id, "sh", "-c", "echo out > /workspace/build/out.class && echo old > /workspace/old.kt")

	w := Workspace{ID: id, Dir: "/workspace"}
	if got, err := w.Marker(ctx); err != nil || got != "" {
		t.Fatalf("Marker on a new volume = %q, %v; want empty", got, err)
	}

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "src", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "deep", "a b.kt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "gradlew"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("gradlew", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	// A path that vanished since the tree was taken is skipped.
	if err := w.Copy(ctx, root, []string{"src/deep/a b.kt", "gradlew", "link", "missing.kt"}); err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if err := w.Delete(ctx, []string{"old.kt", "never-there.kt"}); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := w.SetMarker(ctx, "abc123"); err != nil {
		t.Fatalf("SetMarker: %v", err)
	}

	if got := dockerOut(t, "exec", id, "cat", "/workspace/src/deep/a b.kt"); got != "hello" {
		t.Errorf("copied file = %q, want hello", got)
	}
	if got := dockerOut(t, "exec", id, "sh", "-c", "test -x /workspace/gradlew && echo x"); got != "x" {
		t.Errorf("gradlew lost its execute bit")
	}
	if got := dockerOut(t, "exec", id, "readlink", "/workspace/link"); got != "gradlew" {
		t.Errorf("link points at %q, want gradlew", got)
	}
	if got := dockerOut(t, "exec", id, "sh", "-c", "ls /workspace/old.kt 2>/dev/null || echo gone"); got != "gone" {
		t.Errorf("old.kt still there")
	}
	if got := dockerOut(t, "exec", id, "cat", "/workspace/build/out.class"); got != "out" {
		t.Errorf("build output = %q, want it kept", got)
	}
	if got, err := w.Marker(ctx); err != nil || got != "abc123" {
		t.Fatalf("Marker = %q, %v; want abc123", got, err)
	}
}

func TestWorkspaceCopyReplacesAFolderWithAFile(t *testing.T) {
	img := testImage(t)
	ctx := context.Background()
	id := dockerOut(t, "run", "-d", "--rm", "--entrypoint", "sleep", img, "300")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", id).Run() })
	// x was a folder; its tracked file went, its build output stayed.
	dockerOut(t, "exec", id, "sh", "-c", "mkdir -p /workspace/x/build && echo o > /workspace/x/build/out")
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "x"), []byte("now a file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := Workspace{ID: id, Dir: "/workspace"}
	if err := w.Copy(ctx, root, []string{"x"}); err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if got := dockerOut(t, "exec", id, "cat", "/workspace/x"); got != "now a file" {
		t.Fatalf("x = %q", got)
	}
}

func TestWorkspaceCopyReplacesAFileWithAFolder(t *testing.T) {
	img := testImage(t)
	ctx := context.Background()
	id := dockerOut(t, "run", "-d", "--rm", "--entrypoint", "sleep", img, "300")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", id).Run() })
	// x is a file in the volume, a test's output say, and a folder on the host.
	dockerOut(t, "exec", id, "sh", "-c", "mkdir -p /workspace && echo o > /workspace/x")
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "x", "a"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := Workspace{ID: id, Dir: "/workspace"}
	if err := w.Copy(ctx, root, []string{"x/a"}); err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if got := dockerOut(t, "exec", id, "cat", "/workspace/x/a"); got != "a" {
		t.Fatalf("x/a = %q", got)
	}
}
