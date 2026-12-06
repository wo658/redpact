package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// remoteRepo is deliveryRepo with a bare origin that has main, and the
// clean branch's first subject on top of main.
func remoteRepo(t *testing.T) (repo, clean, origin string) {
	t.Helper()
	repo, clean, _, _ = deliveryRepo(t)
	origin = filepath.Join(filepath.Dir(repo), "origin.git")
	gitRun(t, filepath.Dir(repo), "init", "-q", "--bare", "-b", "main", origin)
	gitRun(t, repo, "remote", "add", "origin", origin)
	gitRun(t, repo, "push", "-q", "origin", "main")
	return repo, clean, origin
}

func TestFetch(t *testing.T) {
	repo, _, origin := remoteRepo(t)
	ctx := context.Background()
	want := revOf(t, repo, "rev-parse", "main")
	got, err := CLI{}.Fetch(ctx, repo, "main")
	if err != nil || got != want {
		t.Fatalf("Fetch main = %q, %v; want %q", got, err, want)
	}
	if got := revOf(t, repo, "rev-parse", "refs/remotes/origin/main"); got != want {
		t.Fatalf("origin/main = %q, want %q", got, want)
	}
	missing, err := CLI{}.Fetch(ctx, repo, "nothing-here")
	if err != nil || missing != "" {
		t.Fatalf("Fetch of a missing branch = %q, %v; want \"\"", missing, err)
	}
	if err := os.RemoveAll(origin); err != nil {
		t.Fatal(err)
	}
	if _, err := (CLI{}).Fetch(ctx, repo, "main"); err == nil {
		t.Fatal("Fetch from an origin that is gone succeeded")
	}
}

func TestPush(t *testing.T) {
	repo, clean, origin := remoteRepo(t)
	ctx := context.Background()
	c1 := revOf(t, clean, "rev-parse", "HEAD")
	if err := (CLI{}).Push(ctx, repo, c1, "clean"); err != nil {
		t.Fatalf("Push: %v", err)
	}
	if got := revOf(t, origin, "rev-parse", "refs/heads/clean"); got != c1 {
		t.Fatalf("origin clean = %q, want %q", got, c1)
	}
	// Never forced: a commit that is not ahead of origin's is refused.
	first := revOf(t, repo, "rev-list", "--max-parents=0", "main")
	if err := (CLI{}).Push(ctx, repo, first, "clean"); err == nil {
		t.Fatal("a push that rewinds the branch succeeded")
	}
	if got := revOf(t, origin, "rev-parse", "refs/heads/clean"); got != c1 {
		t.Fatalf("origin clean = %q after a refused push, want %q", got, c1)
	}
}

func TestFirstSubject(t *testing.T) {
	repo, clean, _ := remoteRepo(t)
	write(t, clean, "more.txt", "more\n")
	gitRun(t, clean, "add", "-A")
	gitRun(t, clean, "commit", "-q", "-m", "c2")
	got, err := CLI{}.FirstSubject(context.Background(), repo, revOf(t, repo, "rev-parse", "main"), revOf(t, clean, "rev-parse", "HEAD"))
	if err != nil || got != "c1" {
		t.Fatalf("FirstSubject = %q, %v; want c1", got, err)
	}
	none, err := CLI{}.FirstSubject(context.Background(), repo, revOf(t, repo, "rev-parse", "main"), revOf(t, repo, "rev-parse", "main"))
	if err != nil || none != "" {
		t.Fatalf("FirstSubject with nothing new = %q, %v; want \"\"", none, err)
	}
}

// revOf is a commit git names, without the line end.
func revOf(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return strings.TrimSpace(gitOut(t, dir, args...))
}
