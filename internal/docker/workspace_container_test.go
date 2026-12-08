package docker

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStaticPrefix(t *testing.T) {
	tests := []struct{ glob, want string }{
		{"build/test-results/**/*.xml", "build/test-results"},
		{"build/test-results/test/TEST-a.xml", "build/test-results/test/TEST-a.xml"},
		{"*.xml", ""},
		{"reports/[ab]/x.json", "reports"},
	}
	for _, tt := range tests {
		if got := staticPrefix(tt.glob); got != tt.want {
			t.Errorf("staticPrefix(%q) = %q, want %q", tt.glob, got, tt.want)
		}
	}
}

func TestWorkspaceContainer(t *testing.T) {
	img := testImage(t)
	ctx := context.Background()
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	tag := hex.EncodeToString(b)
	net, vol := "redpact-test-"+tag, "redpact-test-"+tag+"-ws"
	t.Cleanup(func() {
		_ = exec.Command("docker", "network", "rm", net).Run()
		_ = exec.Command("docker", "volume", "rm", "-f", vol).Run()
	})
	e := Docker{}
	labels := map[string]string{"redpact.home": "test-" + tag}
	for range 2 {
		if err := e.EnsureNetwork(ctx, net, labels); err != nil {
			t.Fatalf("EnsureNetwork: %v", err)
		}
		if err := e.EnsureVolume(ctx, vol, labels); err != nil {
			t.Fatalf("EnsureVolume: %v", err)
		}
	}
	id, err := e.StartIdle(ctx, IdleSpec{Image: img, Network: net, Volumes: map[string]string{vol: "/workspace"}, Labels: labels})
	if id != "" {
		t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", id).Run() })
	}
	if err != nil {
		t.Fatalf("StartIdle: %v", err)
	}
	if got := dockerOut(t, "inspect", "-f", `{{index .Config.Labels "redpact.home"}}`, id); got != "test-"+tag {
		t.Fatalf("label = %q", got)
	}

	var out bytes.Buffer
	code, err := e.ExecShell(ctx, id, "/workspace", []string{"GREETING=hello world", "MULTI=a\nb"},
		`mkdir -p sub/build/results/x && echo "$GREETING" > sub/build/results/x/r.xml && printf %s "$MULTI" | wc -l && echo out && echo err >&2 && exit 3`, &out)
	if err != nil || code != 3 {
		t.Fatalf("Exec = %d, %v; output %q", code, err, out.String())
	}
	if s := out.String(); !strings.Contains(s, "out") || !strings.Contains(s, "err") || !strings.Contains(s, "1") {
		t.Fatalf("output = %q", s)
	}
	if code, err := e.ExecShell(ctx, id, "/workspace/sub", nil, `test "$(pwd)" = /workspace/sub`, &out); err != nil || code != 0 {
		t.Fatalf("Exec in a folder = %d, %v", code, err)
	}

	into := t.TempDir()
	start := time.Now().Add(-time.Minute)
	if err := e.CopyOut(ctx, id, "/workspace/sub", "build/results/**/*.xml", into); err != nil {
		t.Fatalf("CopyOut: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(into, "build", "results", "x", "r.xml"))
	if err != nil || strings.TrimSpace(string(data)) != "hello world" {
		t.Fatalf("copied result = %q, %v", data, err)
	}
	if info, _ := os.Stat(filepath.Join(into, "build", "results", "x", "r.xml")); info.ModTime().Before(start) {
		t.Fatalf("copied file time %v: want the time it was written", info.ModTime())
	}
	// A glob without a leading folder finds files at any depth.
	deep := t.TempDir()
	if err := e.CopyOut(ctx, id, "/workspace/sub", "**/x/*.xml", deep); err != nil {
		t.Fatalf("CopyOut of **: %v", err)
	}
	if _, err := os.Stat(filepath.Join(deep, "build", "results", "x", "r.xml")); err != nil {
		t.Fatalf("CopyOut of **/x/*.xml did not copy build/results/x/r.xml: %v", err)
	}
	if err := e.CopyOut(ctx, id, "/workspace/sub", "**/none/*.xml", t.TempDir()); err != nil {
		t.Fatalf("CopyOut of an unmatched **: %v", err)
	}
	if err := e.CopyOut(ctx, id, "/workspace/sub", "missing/*.xml", t.TempDir()); err != nil {
		t.Fatalf("CopyOut of nothing: %v; want no error, the reader reports no files", err)
	}

	if err := e.Restart(ctx, id); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	if code, err := e.ExecShell(ctx, id, "/workspace", nil, "true", &out); err != nil || code != 0 {
		t.Fatalf("Exec after restart = %d, %v", code, err)
	}
	if err := e.Remove(ctx, id); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if err := e.RemoveVolume(ctx, vol); err != nil {
		t.Fatalf("RemoveVolume: %v", err)
	}
	if err := e.RemoveVolume(ctx, vol); err != nil {
		t.Fatalf("RemoveVolume of a missing volume: %v", err)
	}
}

func TestExecShellFailures(t *testing.T) {
	img := testImage(t)
	ctx := context.Background()
	e := Docker{}
	id, err := e.StartIdle(ctx, IdleSpec{Image: img})
	if id != "" {
		t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", id).Run() })
	}
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	// Values meant for the test never reach the docker client itself.
	code, err := e.ExecShell(ctx, id, "/", []string{"DOCKER_HOST=tcp://127.0.0.1:1", "HOME=/nowhere", "Q=it's \"quoted\" $HOME"}, `test "$Q" = "it's \"quoted\" \$HOME" && test "$HOME" = /nowhere`, &out)
	if err != nil || code != 0 {
		t.Fatalf("Exec with DOCKER_HOST and quotes = %d, %v\n%s", code, err, out.String())
	}
	// Names sh cannot set still reach the command's shell, as docker exec -e
	// passed them; whether that shell hands them on is its own (dash drops
	// them, ash and bash keep them).
	code, err = e.ExecShell(ctx, id, "/", []string{"spring.profiles.active=it", "my-var=x y"}, `tr '\000' '\n' < /proc/$$/environ | grep -qx 'spring.profiles.active=it' && tr '\000' '\n' < /proc/$$/environ | grep -qx 'my-var=x y'`, &out)
	if err != nil || code != 0 {
		t.Fatalf("Exec with dotted names = %d, %v\n%s", code, err, out.String())
	}
	// A backslash in a result file's name is a name, not an escape (GNU tar).
	dockerOut(t, "exec", id, "sh", "-c", `mkdir -p /r/a && printf x > '/r/a/b\tc.xml'`)
	into := t.TempDir()
	if err := e.CopyOut(ctx, id, "/r", "**/*.xml", into); err != nil {
		t.Fatalf("CopyOut of a name with a backslash: %v", err)
	}
	if _, err := os.Stat(filepath.Join(into, "a", `b\tc.xml`)); err != nil {
		t.Fatalf("copied file: %v", err)
	}
	if _, err := e.ExecShell(ctx, id, "/no/such/folder", nil, "true", &out); err == nil || !strings.Contains(err.Error(), "/no/such/folder") {
		t.Fatalf("Exec in a missing folder: err = %v; want an error naming it, not a test exit code", err)
	}
	dockerOut(t, "kill", id)
	if code, err := e.ExecShell(ctx, id, "/", nil, "true", &out); err == nil {
		t.Fatalf("Exec in a stopped container = %d, nil; want an error, not a test failure", code)
	}
}

func TestNamedWorkspaceContainer(t *testing.T) {
	img := testImage(t)
	ctx := context.Background()
	e := Docker{}
	name := "redpact-test-" + randomName()[len("redpact-"):]
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	if _, found, err := e.Find(ctx, name); err != nil || found {
		t.Fatalf("Find before = %v, %v; want not found", found, err)
	}
	id, err := e.StartIdle(ctx, IdleSpec{Name: name, Image: img, Labels: map[string]string{"redpact.spec": "s1"}})
	if err != nil || id == "" {
		t.Fatalf("StartIdle = %q, %v; want a container ID", id, err)
	}
	f, found, err := e.Find(ctx, name)
	if err != nil || !found || !f.Running || f.Spec != "s1" || f.ID == "" {
		t.Fatalf("Find = %+v, %v, %v", f, found, err)
	}
	dockerOut(t, "stop", "-t", "1", name)
	if f, _, _ := e.Find(ctx, name); f.Running {
		t.Fatal("Find after stop: Running = true")
	}
	if err := e.StartContainer(ctx, f.ID); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if f, _, _ := e.Find(ctx, name); !f.Running {
		t.Fatal("Find after Start: Running = false")
	}
}

func TestServiceSessionKeepsStateAndReplacesChangedSpec(t *testing.T) {
	image := testImage(t)
	ctx := context.Background()
	home := randomName()
	labels := map[string]string{"redpact.home": home, "redpact.checkout": "c", "redpact.worktree": "/wt", "redpact.kind": "service", "redpact.keep": "session", "redpact.service": "db", "redpact.spec": "one"}
	spec := Spec{Image: image, Command: []string{"sh", "-c", idle}, Labels: labels}
	d := Docker{}
	start := func() Started {
		t.Helper()
		c, err := d.Start(ctx, spec)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = d.Remove(context.Background(), c.ID) })
		return c
	}
	first := start()
	dockerOut(t, "exec", first.ID, "sh", "-c", "echo persisted > /tmp/session")
	dockerOut(t, "stop", "-t", "1", first.ID)
	reused := start()
	if !reused.Reused || reused.ID != first.ID || dockerOut(t, "exec", reused.ID, "cat", "/tmp/session") != "persisted" {
		t.Fatalf("lost stopped service state: first=%+v next=%+v", first, reused)
	}
	labels["redpact.spec"] = "two"
	fresh := start()
	if fresh.ID == first.ID || fresh.Reused {
		t.Fatalf("old specification still running: %+v", fresh)
	}
	dockerOut(t, "exec", fresh.ID, "test", "!", "-e", "/tmp/session")
}
