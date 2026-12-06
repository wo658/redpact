package git

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/domain/board"
	"github.com/wo658/redpact/internal/domain/report"
)

func TestConflicts(t *testing.T) {
	repo, wt, sha := historyRepo(t)
	ctx := context.Background()
	conflicts := func() []string {
		t.Helper()
		got, err := CLI{}.Conflicts(ctx, wt, sha["second"], "HEAD")
		if err != nil {
			t.Fatalf("Conflicts: %v", err)
		}
		return got
	}

	// main edited a.txt; feature only added and deleted other files.
	if got := conflicts(); len(got) != 0 {
		t.Fatalf("conflicts = %v, want none", got)
	}
	// Only committed changes take part.
	write(t, wt, "a.txt", "one\nTWO\n")
	if got := conflicts(); len(got) != 0 {
		t.Fatalf("conflicts with an uncommitted edit = %v, want none", got)
	}
	write(t, wt, "dir/c.txt", "mine\n")
	commit(t, wt, "f2")
	write(t, repo, "dir/c.txt", "theirs\n")
	commit(t, repo, "third")
	base := head(t, repo)

	// The objects are listed by ID: a count would also change when a
	// commit's background maintenance packs them.
	objects := gitOut(t, repo, "cat-file", "--batch-all-objects", "--batch-check")
	got, err := CLI{}.Conflicts(ctx, wt, base, "HEAD")
	if err != nil {
		t.Fatalf("Conflicts: %v", err)
	}
	if want := []string{"a.txt", "dir/c.txt"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("conflicts = %v, want %v", got, want)
	}
	// The merged tree and blobs with conflict markers went elsewhere.
	if after := gitOut(t, repo, "cat-file", "--batch-all-objects", "--batch-check"); after != objects {
		t.Fatalf("objects were written to the repository:\n%s\nwas\n%s", after, objects)
	}
	if status := gitOut(t, wt, "status", "--porcelain"); status != "" {
		t.Fatalf("the worktree changed:\n%s", status)
	}

	if _, err := (CLI{}).Conflicts(ctx, wt, strings.Repeat("0", 40), "HEAD"); err == nil {
		t.Fatal("want an error for a commit that does not exist")
	}
}

func TestTrees(t *testing.T) {
	repo, _, sha := historyRepo(t)
	ctx := context.Background()
	tree := func(rev string) string {
		return strings.TrimSpace(gitOut(t, repo, "rev-parse", rev+"^{tree}"))
	}

	got, err := CLI{}.Trees(ctx, repo, []string{sha["second"], sha["first"], sha["f1"]})
	if err != nil {
		t.Fatalf("Trees: %v", err)
	}
	want := map[string]string{sha["first"]: tree(sha["first"]), sha["second"]: tree(sha["second"]), sha["f1"]: tree(sha["f1"])}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Trees = %v, want %v", got, want)
	}
	if got, err := (CLI{}).Trees(ctx, repo, nil); err != nil || len(got) != 0 {
		t.Fatalf("Trees of nothing = %v, %v", got, err)
	}
	if _, err := (CLI{}).Trees(ctx, repo, []string{"--all"}); err == nil {
		t.Fatal("want an error for something that is not a full commit ID")
	}
}

func TestDiffStat(t *testing.T) {
	_, wt, _ := historyRepo(t)
	ctx := context.Background()

	// Committed on feature: new.txt added (1 line), b.txt deleted (1 line).
	// main's own later commit must not count: the comparison starts at the
	// merge base.
	got, err := CLI{}.DiffStat(ctx, wt, "main")
	if err != nil {
		t.Fatalf("DiffStat: %v", err)
	}
	if want := (report.Files{Changed: 2, Insertions: 1, Deletions: 1}); got != want {
		t.Fatalf("DiffStat = %+v, want %+v", got, want)
	}

	// Uncommitted work counts too: an edit, a staged file, an untracked file
	// and a binary one, but nothing ignored.
	write(t, wt, ".gitignore", "ignored.txt\n")
	commit(t, wt, "ignore")
	write(t, wt, "a.txt", "one\ntwo\nthree\n")
	write(t, wt, "staged.txt", "s\n")
	gitRun(t, wt, "add", "staged.txt")
	write(t, wt, "sub/untracked.txt", "u1\nu2\n")
	write(t, wt, "blob.bin", "x\x00y")
	write(t, wt, "ignored.txt", "no\n")
	got, err = CLI{}.DiffStat(ctx, wt, "main")
	if err != nil {
		t.Fatalf("DiffStat: %v", err)
	}
	// .gitignore +1, new.txt +1, b.txt -1, a.txt +1, staged.txt +1,
	// untracked.txt +2, blob.bin counted without lines.
	if want := (report.Files{Changed: 7, Insertions: 6, Deletions: 1}); got != want {
		t.Fatalf("DiffStat with uncommitted work = %+v, want %+v", got, want)
	}
}

func TestBranchFiles(t *testing.T) {
	_, wt, _ := historyRepo(t)
	ctx := context.Background()
	// Changes not committed are not the branch's: a report covers commits.
	write(t, wt, "a.txt", "one\ntwo\nthree\n")
	write(t, wt, "untracked.txt", "u\n")

	got, err := CLI{}.BranchFiles(ctx, wt, "main", 10)
	if err != nil {
		t.Fatalf("BranchFiles: %v", err)
	}
	want := []board.ChangedFile{{Path: "b.txt", Deletions: 1}, {Path: "new.txt", Insertions: 1}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("BranchFiles = %+v, want %+v", got, want)
	}
	if got, _ := (CLI{}).BranchFiles(ctx, wt, "main", 1); len(got) != 1 {
		t.Fatalf("BranchFiles with limit 1 = %+v, want one file", got)
	}
}
