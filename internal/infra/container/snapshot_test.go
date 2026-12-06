package container

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A DB key written after startup must never enter the shared base snapshot.
func TestRedisSnapshotClones(t *testing.T) {
	const image = "redis:7-alpine"
	if testing.Short() || exec.Command("docker", "image", "inspect", image).Run() != nil {
		t.Skip("requires local redis:7-alpine")
	}
	ctx := context.Background()
	d := Docker{SnapshotDir: t.TempDir()}
	seed := Snapshot{Volume: "/data", Script: []byte("redis-cli set counter 40\nredis-cli save\n"), Ready: []string{"redis-cli", "ping"}, Cache: "project/redis"}
	home := randomName()
	start := func(checkout string, seed Snapshot) Started {
		t.Helper()
		s := Spec{Image: image, Snapshot: &seed, Labels: map[string]string{"redpact.home": home, "redpact.checkout": checkout, "redpact.worktree": "/" + checkout, "redpact.kind": "service", "redpact.service": "redis", "redpact.keep": "session", "redpact.spec": "seed"}}
		c, err := d.Start(ctx, s)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = d.Remove(ctx, c.ID) })
		if err := d.seedReady(ctx, c.ID, seed.Ready); err != nil {
			t.Fatal(err)
		}
		return c
	}
	first := start("first", seed)
	if got := dockerOut(t, "exec", first.ID, "redis-cli", "incr", "counter"); got != "41" {
		t.Fatalf("first counter = %q", got)
	}
	files, err := filepath.Glob(filepath.Join(d.SnapshotDir, "project/redis/*.tar"))
	if err != nil || len(files) != 1 {
		t.Fatalf("archives = %v, %v", files, err)
	}
	info, err := os.Stat(files[0])
	if err != nil {
		t.Fatal(err)
	}
	second := start("second", seed)
	if got := dockerOut(t, "exec", second.ID, "redis-cli", "get", "counter"); got != "40" {
		t.Fatalf("clone counter = %q", got)
	}
	again, err := os.Stat(files[0])
	if err != nil || !os.SameFile(info, again) {
		t.Fatal("rebuilt a matching baseline")
	}
	// Simulate the residue of a crash before a created target was hydrated.
	dockerOut(t, "create", "--label", "redpact.home="+home, "--label", "redpact.checkout=third", "--label", "redpact.worktree=/third", "--label", "redpact.kind=service", "--label", "redpact.service=redis", "--label", "redpact.keep=session", "--label", "redpact.spec="+dockerOut(t, "inspect", "-f", `{{index .Config.Labels "redpact.spec"}}`, first.ID), image)
	third := start("third", seed)
	if got := dockerOut(t, "exec", third.ID, "redis-cli", "get", "counter"); got != "40" {
		t.Fatalf("resumed incomplete restore: %q", got)
	}
}
