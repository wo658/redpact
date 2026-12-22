package runner

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/store"
)

// TestSessionServicesRestart stops a real service the way the sweeper does
// and starts it again, wired the way the binary wires it.
func TestSessionServicesRestart(t *testing.T) {
	const img = "redis:7-alpine"
	if testing.Short() {
		t.Skip("needs Docker")
	}
	if exec.Command("docker", "image", "inspect", img).Run() != nil {
		t.Skipf("Docker is not running or has no %s", img)
	}
	ctx := context.Background()
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	root, err := git.CLI{}.Root(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	st := store.New(t.TempDir())
	home, checkout := evidence.RepoID(st.Dir), evidence.CheckoutID(root)
	engine := docker.Docker{PublishIP: "127.0.0.1"}
	t.Cleanup(func() {
		left, _ := engine.Containers(ctx, map[string]string{docker.LabelHome: home})
		for _, c := range left {
			_ = engine.Remove(ctx, c.ID)
		}
	})
	services := &Services{
		Lists: fakeLists{"demo": fmt.Sprintf(`{"name": "demo", "repos": {"app": %q}, "services": {
			"redis": {"provider": "container", "image": %q, "ports": [6379], "ready": "redis-cli ping | grep PONG"}}}`, root, img)},
		Git: git.CLI{}, Files: store.FS{}, Compose: docker.Reader{}, Containers: engine, Network: PortChecker{}, Locks: store.FS{},
		Labels: map[string]string{docker.LabelHome: home}, PortHost: "127.0.0.1",
	}
	sessions := SessionServices{Engine: engine, Home: home, PortHost: "127.0.0.1", Services: services, Uses: st.Uses(), TryLock: st.TryLockSession}

	_, stop, err := services.Start(ctx, ServiceRequest{Root: root, Uses: []string{"redis"}, Env: []string{}, Keep: true})
	if err != nil {
		t.Fatal(err)
	}
	stop()
	found, err := engine.Containers(ctx, map[string]string{docker.LabelHome: home})
	if err != nil || len(found) != 1 {
		t.Fatalf("containers = %v, %v; want one", found, err)
	}
	id := found[0].ID
	if code, err := engine.Exec(ctx, id, []string{"redis-cli", "set", "kept", "yes"}); code != 0 || err != nil {
		t.Fatalf("write data: %d, %v", code, err)
	}
	if err := engine.StopContainer(ctx, id); err != nil {
		t.Fatal(err)
	}
	got, err := sessions.List(ctx, root)
	if err != nil || len(got.Running) != 0 || !slices.Equal(got.Stopped, []string{"redis"}) {
		t.Fatalf("after the stop: %+v, %v", got, err)
	}

	unlock, err := st.LockSession(checkout)
	if err != nil {
		t.Fatal(err)
	}
	var refused *SessionError
	if _, err := sessions.Start(ctx, root); !errors.As(err, &refused) || refused.Code != SessionBusy {
		t.Fatalf("while a run holds the session: %v, want busy", err)
	}
	unlock()

	before := time.Now().Add(-time.Second)
	got, err = sessions.Start(ctx, root)
	if err != nil || len(got.Stopped) != 0 || len(got.Running["redis"]) != 1 {
		t.Fatalf("Start = %+v, %v", got, err)
	}
	now, err := sessions.List(ctx, root)
	if err != nil || !maps.Equal(now.Running["redis"], got.Running["redis"]) {
		t.Fatalf("Start answered %v, docker publishes %v (%v)", got.Running, now.Running, err)
	}
	if code, err := engine.Exec(ctx, id, []string{"sh", "-c", "redis-cli get kept | grep yes"}); code != 0 || err != nil {
		t.Fatalf("the data is gone: %d, %v", code, err)
	}
	if at, ok, err := st.Uses().LastUsed(checkout); !ok || err != nil || at.Before(before) {
		t.Fatalf("last use = %v, %v, %v; want the start", at, ok, err)
	}
	if release, free, err := st.TryLockSession(checkout); !free || err != nil {
		t.Fatalf("the session lock is still held: %v", err)
	} else {
		release()
	}
}
