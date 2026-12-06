package git

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestChanges(t *testing.T) {
	repo, wt, sha := historyRepo(t)
	ctx := context.Background()

	// Committed on the branch: new.txt added, b.txt deleted. main's later
	// commit is not the branch's change.
	base, files, err := (CLI{}).Changes(ctx, wt)
	if err != nil {
		t.Fatalf("Changes: %v", err)
	}
	if base != sha["first"] || !reflect.DeepEqual(files, []string{"b.txt", "new.txt"}) {
		t.Fatalf("Changes = %q %v; want %q [b.txt new.txt]", base, files, sha["first"])
	}

	// Uncommitted edits, a staged rename and untracked files count; ignored
	// ones do not.
	write(t, wt, "a.txt", "edited\n")
	gitRun(t, wt, "mv", "dir/c.txt", "dir/moved.txt")
	write(t, wt, "web/src/App.tsx", "x")
	write(t, wt, ".gitignore", "build/\n")
	write(t, wt, "build/out.bin", "x")
	_, files, err = (CLI{}).Changes(ctx, wt)
	if err != nil {
		t.Fatalf("Changes: %v", err)
	}
	want := []string{".gitignore", "a.txt", "b.txt", "dir/c.txt", "dir/moved.txt", "new.txt", "web/src/App.tsx"}
	if !reflect.DeepEqual(files, want) {
		t.Fatalf("files = %v, want %v", files, want)
	}

	// On the base branch itself nothing has left the base.
	base, files, err = (CLI{}).Changes(ctx, repo)
	if err != nil || base != sha["second"] || len(files) != 0 {
		t.Fatalf("Changes on main = %q %v %v; want its head and no files", base, files, err)
	}
}

func TestChangesWithoutBase(t *testing.T) {
	ctx := context.Background()

	// No commit yet: there is no merge base.
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q", "-b", "main")
	write(t, repo, "a.txt", "x")
	base, files, err := (CLI{}).Changes(ctx, repo)
	if err != nil || base != "" || files != nil {
		t.Fatalf("Changes before the first commit = %q %v %v; want no base", base, files, err)
	}

	// A branch that shares no history with the base.
	commit(t, repo, "first")
	gitRun(t, repo, "checkout", "-q", "--orphan", "lonely")
	if err := os.Remove(filepath.Join(repo, "a.txt")); err != nil {
		t.Fatal(err)
	}
	write(t, repo, "b.txt", "y")
	commit(t, repo, "unrelated")
	base, _, err = (CLI{}).Changes(ctx, repo)
	if err != nil || base != "" {
		t.Fatalf("Changes on an unrelated branch = %q %v; want no base", base, err)
	}
}
