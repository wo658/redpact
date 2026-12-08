package git

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

func TestWorktreeTree(t *testing.T) {
	ctx := context.Background()
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q")
	gitRun(t, repo, "config", "user.email", "t@example.com")
	gitRun(t, repo, "config", "user.name", "t")
	write(t, repo, ".gitignore", "build/\n")
	write(t, repo, "a.kt", "a\n")
	write(t, repo, "old.kt", "old\n")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "-m", "first")
	// The user's staged change must survive.
	write(t, repo, "staged.kt", "s\n")
	gitRun(t, repo, "add", "staged.kt")
	indexBefore := gitOut(t, repo, "diff", "--cached", "--name-only")

	first, err := CLI{}.WorktreeTree(ctx, repo, "refs/redpact/synced/test")
	if err != nil {
		t.Fatalf("WorktreeTree: %v", err)
	}
	files, err := CLI{}.TreeFiles(ctx, repo, first)
	if err != nil {
		t.Fatalf("TreeFiles: %v", err)
	}
	if want := []string{".gitignore", "a.kt", "old.kt", "staged.kt"}; !slices.Equal(files, want) {
		t.Fatalf("TreeFiles = %q, want %q", files, want)
	}

	// Untracked files count, ignored ones do not, and nothing reaches the
	// user's index.
	write(t, repo, "a.kt", "a2\n")
	write(t, repo, "new.kt", "n\n")
	write(t, repo, "build/out.class", "x")
	if err := os.Remove(filepath.Join(repo, "old.kt")); err != nil {
		t.Fatal(err)
	}
	second, err := CLI{}.WorktreeTree(ctx, repo, "refs/redpact/synced/test")
	if err != nil {
		t.Fatalf("WorktreeTree: %v", err)
	}
	changes, err := CLI{}.DiffTrees(ctx, repo, first, second)
	if err != nil {
		t.Fatalf("DiffTrees: %v", err)
	}
	want := []evidence.TreeChange{{Status: evidence.ChangeModified, Path: "a.kt"}, {Status: evidence.ChangeAdded, Path: "new.kt"}, {Status: evidence.ChangeDeleted, Path: "old.kt"}}
	if !slices.Equal(changes, want) {
		t.Fatalf("DiffTrees = %v, want %v", changes, want)
	}
	if got := gitOut(t, repo, "diff", "--cached", "--name-only"); got != indexBefore {
		t.Fatalf("the user's index changed: staged %q, want %q", got, indexBefore)
	}

	// The ref keeps the tree for the next run.
	if got := gitOut(t, repo, "rev-parse", "refs/redpact/synced/test"); got != second+"\n" {
		t.Fatalf("ref = %q, want %q", got, second)
	}
	if !(CLI{}).HasTree(ctx, repo, first) {
		t.Error("HasTree(first) = false, want true")
	}
	if (CLI{}).HasTree(ctx, repo, "0123456789abcdef0123456789abcdef01234567") {
		t.Error("HasTree(unknown) = true, want false")
	}
}

func TestWorktreeTreeBeforeFirstCommit(t *testing.T) {
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q")
	write(t, repo, "a.kt", "a\n")
	tree, err := CLI{}.WorktreeTree(context.Background(), repo, "refs/redpact/synced/test")
	if err != nil {
		t.Fatalf("WorktreeTree: %v", err)
	}
	files, err := CLI{}.TreeFiles(context.Background(), repo, tree)
	if err != nil {
		t.Fatalf("TreeFiles: %v", err)
	}
	if !slices.Equal(files, []string{"a.kt"}) {
		t.Fatalf("TreeFiles = %q, want [a.kt]", files)
	}
}

func TestWorktreeTreeSkipsANestedRepositoryWithoutCommits(t *testing.T) {
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q")
	write(t, repo, "a.kt", "a\n")
	sub := filepath.Join(repo, "scratch")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, sub, "init", "-q")
	write(t, sub, "x.txt", "x\n")
	tree, err := CLI{}.WorktreeTree(context.Background(), repo, "refs/redpact/synced/test")
	if err != nil {
		t.Fatalf("WorktreeTree: %v; a nested repository must not stop every run", err)
	}
	files, err := CLI{}.TreeFiles(context.Background(), repo, tree)
	if err != nil || !slices.Equal(files, []string{"a.kt"}) {
		t.Fatalf("TreeFiles = %q, %v; want [a.kt]", files, err)
	}
}

func TestWorktreeTreeFailsOnAFileItCannotRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q")
	gitRun(t, repo, "config", "user.email", "t@example.com")
	gitRun(t, repo, "config", "user.name", "t")
	write(t, repo, "b.kt", "b\n")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "-m", "first")
	// The tree would otherwise hold the committed b.kt, and the run would
	// test code that is no longer there.
	write(t, repo, "b.kt", "b2\n")
	b := filepath.Join(repo, "b.kt")
	if err := os.Chmod(b, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(b, 0o644) })
	_, err := CLI{}.WorktreeTree(context.Background(), repo, "refs/redpact/synced/test")
	if err == nil || !strings.Contains(err.Error(), "b.kt") {
		t.Fatalf("WorktreeTree err = %v; want one naming b.kt", err)
	}
}
