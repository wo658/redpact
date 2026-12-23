package runner

import (
	"context"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/checkout"
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/store"
)

// noDeps is a repository in no project.
type noDeps struct{}

func (noDeps) AppDeps(context.Context, string) (AppDeps, error) { return AppDeps{}, nil }
func (noDeps) Start(context.Context, ServiceRequest) (Started, func(), error) {
	return Started{}, func() {}, nil
}

// TestBaseAppInDocker keeps a real repository's base branch app running in
// a real container, wired the way the binary wires it, and follows its
// base branch.
func TestBaseAppInDocker(t *testing.T) {
	img := workspaceImage(t)
	if exec.Command("docker", "run", "--rm", "--entrypoint", "sh", img, "-c", "command -v httpd").Run() != nil {
		t.Skipf("%s has no httpd to serve the app with", img)
	}
	home := t.TempDir()
	id := evidence.RepoID(home)
	t.Cleanup(func() {
		out, _ := exec.Command("docker", "ps", "-aq", "--filter", "label="+docker.LabelHome+"="+id).Output()
		for _, c := range strings.Fields(string(out)) {
			_ = exec.Command("docker", "rm", "-f", c).Run()
		}
		_ = exec.Command("docker", "network", "rm", docker.Network(id)).Run()
	})

	repo := t.TempDir()
	gitRun := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	gitRun("init", "-q", "-b", "main")
	writeRepoFile(t, repo, ".redpact/settings.json", `{
  "tests": {"unit": {"mode": "in-process", "command": "true"}},
  "workspace": {"image": "`+img+`"},
  "app": {"build": "echo $GREETING > www/built.txt", "command": "exec httpd -f -p $PORT -h www", "ready": {"path": "/index.html"}}
}`)
	writeRepoFile(t, repo, "www/index.html", "base v1\n")
	gitRun("add", ".")
	gitRun("commit", "-q", "-m", "v1")

	engine := docker.Docker{PublishIP: "127.0.0.1"}
	apps := &BaseApps{
		Refs:   NewBaseline(git.CLI{}, nil, filepath.Join(home, "base")),
		Git:    git.CLI{},
		Files:  store.FS{},
		Engine: engine,
		Copy: CopyInto(git.CLI{}, func(id string) WorkspaceVolume {
			return engine.Volume(id, config.WorkspaceDir)
		}),
		Deps:     noDeps{},
		Locals:   &fakeLocals{values: map[string]string{"GREETING": "built"}},
		Wants:    store.New(home).BaseApps(),
		Ports:    store.New(home).BaseAppPorts(),
		HTTP:     PortChecker{},
		Clock:    fixedClock(time.Unix(0, 0)),
		Home:     id,
		Dir:      filepath.Join(home, "base"),
		PortHost: "127.0.0.1",
		Go:       func(run func()) { run() },
	}
	ctx := context.Background()
	got, err := apps.Start(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != checkout.BaseAppStateRunning {
		t.Fatalf("Start = %+v", got)
	}
	if body := fetch(t, got.URL+"/index.html"); body != "base v1\n" {
		t.Fatalf("index = %q", body)
	}
	if body := fetch(t, got.URL+"/built.txt"); body != "built\n" {
		t.Fatalf("the build did not run: %q", body)
	}

	writeRepoFile(t, repo, "www/index.html", "base v2\n")
	gitRun("commit", "-q", "-am", "v2")
	apps.Follow(ctx)
	moved, _ := apps.Get(ctx, repo)
	if moved.State != checkout.BaseAppStateRunning || moved.Commit == got.Commit || moved.URL != got.URL {
		t.Fatalf("after the base moved: %+v", moved)
	}
	if body := fetch(t, moved.URL+"/index.html"); body != "base v2\n" {
		t.Fatalf("index after the move = %q", body)
	}
	if left := containers(t, id); len(left) != 1 {
		t.Fatalf("containers = %v, want only the new app's", left)
	}

	if _, err := apps.Stop(ctx, repo); err != nil {
		t.Fatal(err)
	}
	if left := containers(t, id); len(left) != 0 {
		t.Fatalf("containers after stop = %v", left)
	}
}

func fetch(t *testing.T, url string) string {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return string(data)
}

func containers(t *testing.T, home string) []string {
	t.Helper()
	out, err := exec.Command("docker", "ps", "-aq", "--filter", "label="+docker.LabelHome+"="+home).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(out))
}
