package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRoot(t *testing.T) {
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	sub := filepath.Join(repo, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := CLI{}.Root(context.Background(), sub)
	if err != nil {
		t.Fatalf("Root: %v", err)
	}
	want, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("Root = %q, want %q", got, want)
	}
}

func TestRootOutsideRepository(t *testing.T) {
	if _, err := (CLI{}).Root(context.Background(), t.TempDir()); err == nil {
		t.Fatal("want an error outside a git repository")
	}
}

func TestSource(t *testing.T) {
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q")
	write(t, repo, "a.txt", "one\n")
	write(t, repo, ".gitignore", "ignored.txt\n")

	ctx := context.Background()
	state := func() (string, string) {
		t.Helper()
		got, err := CLI{}.Source(ctx, repo)
		if err != nil {
			t.Fatalf("Source: %v", err)
		}
		return got.Commit, got.Changes
	}

	// Before the first commit every file is untracked.
	commit, unborn := state()
	if commit != "" || unborn == "" {
		t.Fatalf("unborn repository: commit %q, changes %q; want no commit and some changes", commit, unborn)
	}

	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "first")
	head := strings.TrimSpace(gitOut(t, repo, "rev-parse", "HEAD"))
	commit, clean := state()
	if commit != head || clean != "" {
		t.Fatalf("clean worktree: commit %q, changes %q; want %q and no changes", commit, clean, head)
	}

	// Ignored files do not count.
	write(t, repo, "ignored.txt", "x")
	if _, changes := state(); changes != "" {
		t.Fatalf("changes = %q after writing an ignored file, want none", changes)
	}

	steps := []struct {
		name string
		edit func()
	}{
		{"untracked file", func() { write(t, repo, "new.txt", "n") }},
		{"untracked file content", func() { write(t, repo, "new.txt", "m") }},
		{"modified tracked file", func() { write(t, repo, "a.txt", "two\n") }},
		{"deleted tracked file", func() { os.Remove(filepath.Join(repo, ".gitignore")) }},
	}
	seen := map[string]string{"": "clean"}
	for _, step := range steps {
		step.edit()
		_, changes := state()
		if prev, dup := seen[changes]; dup {
			t.Fatalf("%s: changes %q equal those of %s", step.name, changes, prev)
		}
		seen[changes] = step.name
		if _, again := state(); again != changes {
			t.Fatalf("%s: changes not stable: %q then %q", step.name, changes, again)
		}
	}
}

func TestCheckout(t *testing.T) {
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q", "-b", "main")
	write(t, repo, "a.txt", "one\n")
	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "first")
	wt := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-q", "-b", "feature", wt)

	mainPath, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{repo, wt} {
		gotRepo, _, err := CLI{}.Checkout(context.Background(), dir)
		if err != nil {
			t.Fatalf("Checkout(%s): %v", dir, err)
		}
		if gotRepo != mainPath {
			t.Fatalf("repo of %s = %q, want %q", dir, gotRepo, mainPath)
		}
		if gotRepo, err := (CLI{}).Repo(context.Background(), dir); err != nil || gotRepo != mainPath {
			t.Fatalf("Repo(%s) = %q, %v; want %q", dir, gotRepo, err, mainPath)
		}
	}
	if _, err := (CLI{}).Repo(context.Background(), t.TempDir()); err == nil {
		t.Fatal("Repo outside a repository: no error")
	}
	if _, branch, _ := (CLI{}).Checkout(context.Background(), wt); branch != "feature" {
		t.Fatalf("branch = %q, want feature", branch)
	}
	gitRun(t, wt, "checkout", "-q", "--detach")
	if _, branch, _ := (CLI{}).Checkout(context.Background(), wt); branch != "" {
		t.Fatalf("detached branch = %q, want empty", branch)
	}
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	gitOut(t, dir, args...)
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRootReportsGitThatCannotRun(t *testing.T) {
	placeholder := t.TempDir()
	script := "#!/bin/sh\necho 'xcrun: error: invalid active developer path (/Library/Developer/CommandLineTools)' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(placeholder, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		path string
	}{
		{name: "not on PATH", path: t.TempDir()},
		{name: "macOS placeholder", path: placeholder},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PATH", tt.path)
			_, err := CLI{}.Root(context.Background(), t.TempDir())
			var coded interface{ ErrorCode() string }
			if !errors.As(err, &coded) || coded.ErrorCode() != "git_missing" {
				t.Fatalf("Root error = %v, want code git_missing", err)
			}
		})
	}
}

func TestRootOutsideAWorktreeIsNotGitMissing(t *testing.T) {
	_, err := CLI{}.Root(context.Background(), t.TempDir())
	var coded interface{ ErrorCode() string }
	if err == nil || errors.As(err, &coded) {
		t.Fatalf("Root error = %v, want an uncoded error", err)
	}
}

// The tree names the worktree's content whether or not it is committed, and
// reading it leaves the repository as it was.
func TestSourceTree(t *testing.T) {
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q")
	ctx := context.Background()
	tree := func() string {
		t.Helper()
		got, err := CLI{}.Source(ctx, repo)
		if err != nil {
			t.Fatalf("Source: %v", err)
		}
		return got.Tree
	}
	commit := func(msg string) {
		t.Helper()
		gitRun(t, repo, "add", "-A")
		gitRun(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", msg)
	}
	headTree := func() string {
		t.Helper()
		return strings.TrimSpace(gitOut(t, repo, "rev-parse", "HEAD^{tree}"))
	}

	write(t, repo, "a.txt", "one\n")
	write(t, repo, ".gitignore", "ignored.txt\n")
	unborn := tree()
	if unborn == "" {
		t.Fatal("no tree before the first commit")
	}
	commit("first")
	if got := tree(); got != headTree() || got != unborn {
		t.Fatalf("clean tree = %q, want the commit's tree %q, the same as before the commit (%q)", got, headTree(), unborn)
	}

	write(t, repo, "ignored.txt", "x")
	if got := tree(); got != headTree() {
		t.Fatalf("tree = %q after writing an ignored file, want %q", got, headTree())
	}

	write(t, repo, "a.txt", "two\n")
	write(t, repo, "sub/new.txt", "n\n")
	if err := os.Remove(filepath.Join(repo, ".gitignore")); err != nil {
		t.Fatal(err)
	}
	write(t, repo, ".gitignore", "ignored.txt\n")
	before := gitOut(t, repo, "status", "--porcelain")
	objects := gitOut(t, repo, "count-objects", "-v")
	dirty := tree()
	if dirty == headTree() || dirty == "" {
		t.Fatalf("dirty tree = %q, want another tree than the commit's", dirty)
	}
	if got := tree(); got != dirty {
		t.Fatalf("tree not stable: %q then %q", dirty, got)
	}
	if after := gitOut(t, repo, "status", "--porcelain"); after != before {
		t.Fatalf("status changed:\n%s\nwas\n%s", after, before)
	}
	if after := gitOut(t, repo, "count-objects", "-v"); after != objects {
		t.Fatalf("objects were written to the repository:\n%s\nwas\n%s", after, objects)
	}

	// Committing the changes as they are keeps the tree.
	commit("second")
	if got := headTree(); got != dirty {
		t.Fatalf("committed tree = %q, want the tree read before the commit %q", got, dirty)
	}
	if got := tree(); got != dirty {
		t.Fatalf("tree after the commit = %q, want %q", got, dirty)
	}
}

func TestSourceTreeInLinkedWorktree(t *testing.T) {
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q", "-b", "main")
	write(t, repo, "a.txt", "one\n")
	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "first")
	wt := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-q", "-b", "feature", wt)
	write(t, wt, "b.txt", "two\n")

	got, err := CLI{}.Source(context.Background(), wt)
	if err != nil {
		t.Fatalf("Source: %v", err)
	}
	gitRun(t, wt, "add", "-A")
	gitRun(t, wt, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "second")
	if want := strings.TrimSpace(gitOut(t, wt, "rev-parse", "HEAD^{tree}")); got.Tree != want {
		t.Fatalf("tree = %q, want %q", got.Tree, want)
	}
}

func TestResolve(t *testing.T) {
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q", "-b", "main")
	write(t, repo, "a.txt", "one\n")
	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "first")
	ctx := context.Background()
	head := strings.TrimSpace(gitOut(t, repo, "rev-parse", "HEAD"))
	if got, err := (CLI{}).Resolve(ctx, repo, "main^{commit}"); err != nil || got != head {
		t.Fatalf("Resolve(main) = %q, %v; want %q", got, err, head)
	}
	if got, err := (CLI{}).Resolve(ctx, repo, "nothing^{commit}"); err != nil || got != "" {
		t.Fatalf("Resolve(nothing) = %q, %v; want empty and no error", got, err)
	}
}

func TestDetached(t *testing.T) {
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q", "-b", "main")
	write(t, repo, "a.txt", "one\n")
	write(t, repo, ".gitignore", "cache/\n")
	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "first")
	first := strings.TrimSpace(gitOut(t, repo, "rev-parse", "HEAD"))
	write(t, repo, "a.txt", "two\n")
	gitRun(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-am", "second")
	second := strings.TrimSpace(gitOut(t, repo, "rev-parse", "HEAD"))

	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "state", "base", "r1")
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(path, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	if err := (CLI{}).Detached(ctx, repo, path, first); err != nil {
		t.Fatalf("Detached (new): %v", err)
	}
	if got := read("a.txt"); got != "one\n" {
		t.Fatalf("a.txt = %q, want the first commit's", got)
	}
	if branch := strings.TrimSpace(gitOut(t, repo, "branch", "--show-current")); branch != "main" {
		t.Fatalf("the repository's own checkout moved to %q", branch)
	}

	// Moving discards edits and untracked files but keeps ignored ones.
	write(t, path, "a.txt", "edited\n")
	write(t, path, "junk.txt", "j")
	write(t, path, "cache/build", "kept")
	if err := (CLI{}).Detached(ctx, repo, path, second); err != nil {
		t.Fatalf("Detached (move): %v", err)
	}
	if got := read("a.txt"); got != "two\n" {
		t.Fatalf("a.txt = %q, want the second commit's", got)
	}
	if _, err := os.Stat(filepath.Join(path, "junk.txt")); err == nil {
		t.Fatal("an untracked file survived")
	}
	if got := read("cache/build"); got != "kept" {
		t.Fatalf("ignored file = %q, want it kept", got)
	}

	// A deleted folder is made again although the repository still lists it.
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if err := (CLI{}).Detached(ctx, repo, path, first); err != nil {
		t.Fatalf("Detached (after delete): %v", err)
	}
	if got := read("a.txt"); got != "one\n" {
		t.Fatalf("a.txt = %q after re-creating, want the first commit's", got)
	}
}

func TestRemote(t *testing.T) {
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q")
	got, err := CLI{}.Remote(context.Background(), repo)
	if err != nil || got != "" {
		t.Fatalf("without origin: Remote = %q, %v; want empty", got, err)
	}
	gitRun(t, repo, "remote", "add", "origin", "https://example.com/team/web.git")
	got, err = CLI{}.Remote(context.Background(), repo)
	if err != nil || got != "https://example.com/team/web.git" {
		t.Fatalf("Remote = %q, %v", got, err)
	}
}

func TestHead(t *testing.T) {
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q", "-b", "main")
	ctx := context.Background()
	// Before the first commit there is no HEAD to name.
	if got, err := (CLI{}).Head(ctx, repo); err == nil {
		t.Fatalf("Head before a commit = %q, want an error", got)
	}
	write(t, repo, "a.txt", "one\n")
	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "first")
	want := strings.TrimSpace(gitOut(t, repo, "rev-parse", "HEAD"))
	if got, err := (CLI{}).Head(ctx, repo); err != nil || got != want {
		t.Fatalf("Head = %q, %v; want %q", got, err, want)
	}
}
