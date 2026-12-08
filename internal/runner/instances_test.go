package runner

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

func TestInstancesTrackWhatRuns(t *testing.T) {
	f := newFixture()
	var changed []string
	f.svc.OnChange = func(project string) { changed = append(changed, project) }
	_, stop, err := f.svc.Start(context.Background(), ServiceRequest{Root: "/wt/web", Uses: []string{"api"}})
	if err != nil {
		t.Fatal(err)
	}
	got := f.svc.Instances("community")
	if len(got) != 2 {
		t.Fatalf("instances = %+v, want mysql and api", got)
	}
	mysql, api := got[0], got[1]
	if mysql.Service != "mysql" || mysql.State != "running" || mysql.Host != "localhost" || !maps.Equal(mysql.Ports, map[int]int{3306: 50000}) ||
		mysql.Worktree != "/wt/web" || mysql.CheckoutID != evidence.CheckoutID("/wt/web") || mysql.StartedAt.IsZero() {
		t.Fatalf("mysql = %+v", mysql)
	}
	if api.Service != "api" || api.State != "running" || api.Commit != "abc123" || !maps.Equal(api.Ports, map[int]int{0: 41001}) {
		t.Fatalf("api = %+v", api)
	}
	if len(f.svc.Instances("other")) != 0 {
		t.Fatal("another project has instances")
	}
	if len(changed) == 0 || changed[0] != "community" {
		t.Fatalf("changes = %v", changed)
	}
	stop()
	if got := f.svc.Instances("community"); len(got) != 0 {
		t.Fatalf("instances after stop = %+v", got)
	}
}

func TestInstancesKeepAFailureUntilTheNextStart(t *testing.T) {
	f := newFixture()
	f.containers.exits = true
	if _, _, err := f.svc.Start(context.Background(), ServiceRequest{Root: "/wt/web", Uses: []string{"mysql"}}); err == nil {
		t.Fatal("start passed")
	}
	got := f.svc.Instances("community")
	if len(got) != 1 || got[0].State != "failed" || !strings.Contains(got[0].Detail, "the container exited") {
		t.Fatalf("instances = %+v", got)
	}
	f.containers.exits = false
	_, stop, err := f.svc.Start(context.Background(), ServiceRequest{Root: "/wt/web", Uses: []string{"mysql"}})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	got = f.svc.Instances("community")
	if len(got) != 1 || got[0].State != "running" {
		t.Fatalf("instances = %+v", got)
	}
}

func TestInstancesSkipACanceledStart(t *testing.T) {
	f := newFixture()
	f.containers.readyIn = 1000
	f.svc.Now = nil
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := f.svc.Start(ctx, ServiceRequest{Root: "/wt/web", Uses: []string{"mysql"}}); err == nil {
		t.Fatal("start passed")
	}
	if got := f.svc.Instances("community"); len(got) != 0 {
		t.Fatalf("a canceled start left %+v", got)
	}
}

func TestInstancesKeepFewFailures(t *testing.T) {
	f := newFixture()
	f.containers.exits = true
	for i := range MaxFailures + 3 {
		root := fmt.Sprintf("/wt/web%d", i)
		f.files.m[root+"/.redpact/settings.json"] = `{"tests": {"e2e": {"mode": "in-process", "command": "x"}}}`
		_, _, _ = f.svc.Start(context.Background(), ServiceRequest{Root: root, Uses: []string{"mysql"}})
	}
	got := f.svc.Instances("community")
	if len(got) != MaxFailures || got[0].Worktree != "/wt/web3" {
		t.Fatalf("kept %d failures, first %q", len(got), got[0].Worktree)
	}
}

func TestInstancesMarkTheBaseBranchsWorktrees(t *testing.T) {
	f := newFixture()
	f.svc.BaseDir = "/wt"
	_, stop, err := f.svc.Start(context.Background(), ServiceRequest{Root: "/wt/web", Uses: []string{"mysql"}})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	got := f.svc.Instances("community")
	if len(got) != 1 || !got[0].Base {
		t.Fatalf("instances = %+v", got)
	}
}
