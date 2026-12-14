package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// historyRepo builds a repository with main and a feature worktree:
//
//	main:    first -- second (edits a.txt, adds bin.dat)
//	feature: first -- f1 (adds new.txt, deletes b.txt)
func historyRepo(t *testing.T) (repo, wt string, sha map[string]string) {
	t.Helper()
	repo = t.TempDir()
	gitRun(t, repo, "init", "-q", "-b", "main")
	write(t, repo, "a.txt", "one\ntwo\n")
	write(t, repo, "b.txt", "bee\n")
	write(t, repo, "dir/c.txt", "")
	commit(t, repo, "first")
	sha = map[string]string{"first": head(t, repo)}

	wt = filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-q", "-b", "feature", wt)
	write(t, wt, "new.txt", "fresh\n")
	if err := os.Remove(filepath.Join(wt, "b.txt")); err != nil {
		t.Fatal(err)
	}
	commit(t, wt, "f1")
	sha["f1"] = head(t, wt)

	write(t, repo, "a.txt", "one\n2\n")
	write(t, repo, "bin.dat", "x\x00y")
	commit(t, repo, "second\n\nbody text")
	sha["second"] = head(t, repo)
	return repo, wt, sha
}

// commits counts commits so each gets a later time and newest-first order
// does not depend on how fast the test runs.
var commits int

func commit(t *testing.T, dir, msg string) {
	t.Helper()
	commits++
	at := fmt.Sprintf("2026-12-01T10:%02d:00Z", commits%60)
	t.Setenv("GIT_AUTHOR_DATE", at)
	t.Setenv("GIT_COMMITTER_DATE", at)
	// A pre-commit hook runs with the committing user's name in the
	// environment, which beats -c user.name.
	t.Setenv("GIT_AUTHOR_NAME", "Tester")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "-c", "user.name=Tester", "-c", "user.email=t@t", "commit", "-q", "-m", msg)
}

func head(t *testing.T, dir string) string {
	t.Helper()
	return strings.TrimSpace(gitOut(t, dir, "rev-parse", "HEAD"))
}

func TestBase(t *testing.T) {
	repo, _, _ := historyRepo(t)
	ctx := context.Background()
	if got, err := (CLI{}).Base(ctx, repo); err != nil || got != "main" {
		t.Fatalf("Base = %q, %v; want main", got, err)
	}
	// origin/HEAD wins over main.
	gitRun(t, repo, "update-ref", "refs/remotes/origin/feature", "HEAD")
	gitRun(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/feature")
	if got, err := (CLI{}).Base(ctx, repo); err != nil || got != "feature" {
		t.Fatalf("Base with origin/HEAD = %q, %v; want feature", got, err)
	}
}

// A person picks the base branch per repository; the choice wins over
// what Base would infer and clearing it brings the inferred one back.
func TestChosenBase(t *testing.T) {
	repo, wt, _ := historyRepo(t)
	ctx := context.Background()
	c := CLI{}
	if got, err := c.ChosenBase(ctx, repo); err != nil || got != "" {
		t.Fatalf("ChosenBase before a choice = %q, %v; want none", got, err)
	}
	if err := c.SetBase(ctx, wt, "feature"); err != nil {
		t.Fatalf("SetBase: %v", err)
	}
	for _, dir := range []string{repo, wt} {
		if got, err := c.Base(ctx, dir); err != nil || got != "feature" {
			t.Fatalf("Base in %s = %q, %v; want the chosen feature", dir, got, err)
		}
	}
	if got, err := c.ChosenBase(ctx, repo); err != nil || got != "feature" {
		t.Fatalf("ChosenBase = %q, %v; want feature", got, err)
	}
	for range 2 {
		if err := c.SetBase(ctx, repo, ""); err != nil {
			t.Fatalf("clearing SetBase: %v", err)
		}
	}
	if got, err := c.Base(ctx, repo); err != nil || got != "main" {
		t.Fatalf("Base after clearing = %q, %v; want main", got, err)
	}
}

func TestBranches(t *testing.T) {
	repo, _, _ := historyRepo(t)
	gitRun(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	gitRun(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	want := []string{"feature", "main", "origin/main"}
	if got, err := (CLI{}).Branches(context.Background(), repo); err != nil || !slices.Equal(got, want) {
		t.Fatalf("Branches = %q, %v; want %q", got, err, want)
	}
	if got, err := newTracked().Branches(context.Background(), repo); err != nil || !slices.Equal(got, want) {
		t.Fatalf("Tracked Branches = %q, %v; want %q", got, err, want)
	}
}

func TestBaseUnborn(t *testing.T) {
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q", "-b", "trunk")
	if got, err := (CLI{}).Base(context.Background(), repo); err != nil || got != "trunk" {
		t.Fatalf("Base = %q, %v; want the current branch", got, err)
	}
}

func TestGraph(t *testing.T) {
	repo, _, sha := historyRepo(t)
	ctx := context.Background()
	commits, branches, truncated, err := CLI{}.Graph(ctx, repo, 10)
	if err != nil {
		t.Fatalf("Graph: %v", err)
	}
	if truncated || len(commits) != 3 {
		t.Fatalf("commits = %+v, truncated %v; want 3 whole", commits, truncated)
	}
	if commits[0].SHA != sha["second"] || commits[0].Message != "second" || commits[0].Author != "Tester" || commits[0].At.IsZero() {
		t.Fatalf("newest = %+v, want second with subject, author and time", commits[0])
	}
	last := commits[2]
	if last.SHA != sha["first"] || len(last.Parents) != 0 {
		t.Fatalf("oldest = %+v, want first without parents", last)
	}
	if !slices.Equal(commits[0].Parents, []string{sha["first"]}) {
		t.Fatalf("parents of second = %v", commits[0].Parents)
	}
	names := map[string]string{}
	for _, b := range branches {
		names[b.Name] = b.SHA
	}
	if names["main"] != sha["second"] || names["feature"] != sha["f1"] || len(names) != 2 {
		t.Fatalf("branches = %+v", branches)
	}

	_, _, truncated, _ = CLI{}.Graph(ctx, repo, 2)
	if !truncated {
		t.Fatal("want truncated at 2 commits")
	}
}

func TestGraphUnborn(t *testing.T) {
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q")
	commits, branches, _, err := CLI{}.Graph(context.Background(), repo, 10)
	if err != nil || len(commits) != 0 || len(branches) != 0 {
		t.Fatalf("Graph = %v, %v, %v; want empty", commits, branches, err)
	}
}

func TestHasCommit(t *testing.T) {
	repo, _, sha := historyRepo(t)
	ctx := context.Background()
	tree := strings.TrimSpace(gitOut(t, repo, "rev-parse", "HEAD^{tree}"))
	tests := []struct {
		sha  string
		want bool
	}{
		{sha["first"], true},
		{sha["f1"], true},
		{tree, false},
		{strings.Repeat("0", 40), false},
	}
	for _, tt := range tests {
		got, err := CLI{}.HasCommit(ctx, repo, tt.sha)
		if err != nil || got != tt.want {
			t.Errorf("HasCommit(%s) = %v, %v; want %v", tt.sha, got, err, tt.want)
		}
	}
}

func TestCommitChanges(t *testing.T) {
	repo, _, sha := historyRepo(t)
	ctx := context.Background()
	tests := []struct {
		name      string
		sha       string
		limit     int
		want      []FileChange
		truncated bool
	}{
		{"root commit", sha["first"], 10, []FileChange{
			{Path: "a.txt", Status: StatusAdded, New: []string{"one", "two"}},
			{Path: "b.txt", Status: StatusAdded, New: []string{"bee"}},
			{Path: "dir/c.txt", Status: StatusAdded, New: []string{}},
		}, false},
		{"edit and binary", sha["second"], 10, []FileChange{
			{Path: "a.txt", Status: StatusModified, Old: []string{"one", "two"}, New: []string{"one", "2"}},
			{Path: "bin.dat", Status: StatusAdded},
		}, false},
		{"add and delete", sha["f1"], 10, []FileChange{
			{Path: "b.txt", Status: StatusDeleted, Old: []string{"bee"}},
			{Path: "new.txt", Status: StatusAdded, New: []string{"fresh"}},
		}, false},
		{"capped", sha["first"], 2, []FileChange{
			{Path: "a.txt", Status: StatusAdded, New: []string{"one", "two"}},
			{Path: "b.txt", Status: StatusAdded, New: []string{"bee"}},
		}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CLI{}.CommitChanges(ctx, repo, tt.sha, tt.limit)
			if err != nil {
				t.Fatalf("CommitChanges: %v", err)
			}
			assertChanges(t, got, tt.want, tt.truncated)
		})
	}
}

func TestBranchChanges(t *testing.T) {
	repo, wt, _ := historyRepo(t)
	ctx := context.Background()
	// Not committed: not the branch's work yet.
	write(t, wt, "draft.txt", "wip\n")
	// The base moved on after the branch left it: its "second" commit is
	// not the branch's work either.
	got, err := CLI{}.BranchChanges(ctx, wt, "main", 10)
	if err != nil {
		t.Fatalf("BranchChanges: %v", err)
	}
	assertChanges(t, got, []FileChange{
		{Path: "b.txt", Status: StatusDeleted, Old: []string{"bee"}},
		{Path: "new.txt", Status: StatusAdded, New: []string{"fresh"}},
	}, false)
	got, _ = CLI{}.BranchChanges(ctx, wt, "main", 1)
	assertChanges(t, got, []FileChange{
		{Path: "b.txt", Status: StatusDeleted, Old: []string{"bee"}},
	}, true)
	// The base branch itself has nothing of its own.
	got, err = CLI{}.BranchChanges(ctx, repo, "main", 10)
	if err != nil || len(got.Files) != 0 {
		t.Fatalf("BranchChanges(main) = %+v, %v; want none", got, err)
	}
}

func assertChanges(t *testing.T, got Changes, want []FileChange, truncated bool) {
	t.Helper()
	if got.Truncated != truncated || len(got.Files) != len(want) {
		t.Fatalf("changes = %+v, want %+v truncated %v", got, want, truncated)
	}
	for i, w := range want {
		g := got.Files[i]
		if g.Path != w.Path || g.Status != w.Status || !sameLines(g.Old, w.Old) || !sameLines(g.New, w.New) {
			t.Fatalf("file %d = %+v, want %+v", i, g, w)
		}
	}
}

// sameLines tells nil (missing or binary) from an empty file.
func sameLines(a, b []string) bool {
	return (a == nil) == (b == nil) && slices.Equal(a, b)
}

func TestTree(t *testing.T) {
	repo, _, sha := historyRepo(t)
	ctx := context.Background()
	got, err := CLI{}.Tree(ctx, repo, sha["second"], 10)
	if err != nil {
		t.Fatalf("Tree: %v", err)
	}
	if want := []string{"a.txt", "b.txt", "bin.dat", "dir/c.txt"}; !slices.Equal(got.Paths, want) || got.Truncated {
		t.Fatalf("Tree = %+v, want %v", got, want)
	}
	got, _ = CLI{}.Tree(ctx, repo, sha["second"], 3)
	if len(got.Paths) != 3 || !got.Truncated {
		t.Fatalf("capped Tree = %+v", got)
	}
}

func TestFile(t *testing.T) {
	repo, _, sha := historyRepo(t)
	ctx := context.Background()
	tests := []struct {
		name  string
		sha   string
		path  string
		lines []string
		found bool
	}{
		{"text", sha["second"], "a.txt", []string{"one", "2"}, true},
		{"older version", sha["first"], "a.txt", []string{"one", "two"}, true},
		{"nested", sha["first"], "dir/c.txt", []string{}, true},
		{"binary", sha["second"], "bin.dat", nil, true},
		{"missing", sha["first"], "bin.dat", nil, false},
		{"directory", sha["first"], "dir", nil, false},
		{"glob is literal", sha["first"], "*.txt", nil, false},
		{"option-like", sha["first"], "--help", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines, found, err := CLI{}.File(ctx, repo, tt.sha, tt.path)
			if err != nil {
				t.Fatalf("File: %v", err)
			}
			if found != tt.found || !sameLines(lines, tt.lines) {
				t.Fatalf("File = %q, %v; want %q, %v", lines, found, tt.lines, tt.found)
			}
		})
	}
}

func TestLogAndDivergence(t *testing.T) {
	_, wt, sha := historyRepo(t)
	ctx := context.Background()
	commits, err := CLI{}.Log(ctx, wt, "main", 10)
	if err != nil {
		t.Fatalf("Log: %v", err)
	}
	if len(commits) != 1 || commits[0].SHA != sha["f1"] || commits[0].Message != "f1" {
		t.Fatalf("Log = %+v, want f1 only", commits)
	}
	ahead, behind, err := CLI{}.Divergence(ctx, wt, "main")
	if err != nil || ahead != 1 || behind != 1 {
		t.Fatalf("Divergence = %d, %d, %v; want 1, 1", ahead, behind, err)
	}
	fork, err := CLI{}.MergeBase(ctx, wt, "main")
	if err != nil || fork.SHA != sha["first"] || fork.At.IsZero() {
		t.Fatalf("MergeBase = %+v, %v; want first", fork, err)
	}
}

func TestWorkingChanges(t *testing.T) {
	_, wt, _ := historyRepo(t)
	ctx := context.Background()
	write(t, wt, "a.txt", "one\nthree\n")
	write(t, wt, ".gitignore", "*.log\n")
	write(t, wt, "skip.log", "ignored\n")
	write(t, wt, "untracked/u.txt", "u\n")
	if err := os.Remove(filepath.Join(wt, "new.txt")); err != nil {
		t.Fatal(err)
	}
	write(t, wt, "staged.txt", "s\n")
	gitRun(t, wt, "add", "staged.txt")

	got, err := CLI{}.WorkingChanges(ctx, wt, 10)
	if err != nil {
		t.Fatalf("WorkingChanges: %v", err)
	}
	assertChanges(t, got, []FileChange{
		{Path: ".gitignore", Status: StatusAdded, New: []string{"*.log"}},
		{Path: "a.txt", Status: StatusModified, Old: []string{"one", "two"}, New: []string{"one", "three"}},
		{Path: "new.txt", Status: StatusDeleted, Old: []string{"fresh"}},
		{Path: "staged.txt", Status: StatusAdded, New: []string{"s"}},
		{Path: "untracked/u.txt", Status: StatusAdded, New: []string{"u"}},
	}, false)

	got, _ = CLI{}.WorkingChanges(ctx, wt, 2)
	if len(got.Files) != 2 || !got.Truncated {
		t.Fatalf("capped = %+v", got)
	}
}

// Working changes are dated by the newest changed file still in the
// worktree; a deletion alone has no date.
func TestWorkingChangesChangedAt(t *testing.T) {
	_, wt, _ := historyRepo(t)
	ctx := context.Background()
	if err := os.Remove(filepath.Join(wt, "new.txt")); err != nil {
		t.Fatal(err)
	}
	got, err := CLI{}.WorkingChanges(ctx, wt, 10)
	if err != nil || len(got.Files) != 1 || !got.ChangedAt.IsZero() {
		t.Fatalf("deletion only = %+v, %v; want one file and no date", got, err)
	}
	write(t, wt, "a.txt", "one\nthree\n")
	write(t, wt, "u.txt", "u\n")
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	newest := old.Add(time.Hour)
	if err := errors.Join(os.Chtimes(filepath.Join(wt, "a.txt"), old, old), os.Chtimes(filepath.Join(wt, "u.txt"), newest, newest)); err != nil {
		t.Fatal(err)
	}
	got, err = CLI{}.WorkingChanges(ctx, wt, 10)
	if err != nil || !got.ChangedAt.Equal(newest) {
		t.Fatalf("ChangedAt = %v, %v; want %v", got.ChangedAt, err, newest)
	}
}

func TestWorkingTreeAndFile(t *testing.T) {
	_, wt, _ := historyRepo(t)
	ctx := context.Background()
	before, err := CLI{}.WorkingTree(ctx, wt, 100)
	if err != nil || !slices.Contains(before.Paths, "new.txt") || !slices.Contains(before.Paths, "a.txt") {
		t.Fatalf("clean tree = %+v, %v", before, err)
	}
	write(t, wt, "a.txt", "one\nthree\n")
	write(t, wt, ".gitignore", "*.log\n")
	write(t, wt, "skip.log", "ignored\n")
	write(t, wt, "untracked/u.txt", "u\n")
	if err := os.Remove(filepath.Join(wt, "new.txt")); err != nil {
		t.Fatal(err)
	}

	tree, err := CLI{}.WorkingTree(ctx, wt, 100)
	if err != nil {
		t.Fatalf("WorkingTree: %v", err)
	}
	want := slices.DeleteFunc(slices.Clone(before.Paths), func(p string) bool { return p == "new.txt" })
	want = append(want, ".gitignore", "untracked/u.txt")
	slices.Sort(want)
	if !slices.Equal(tree.Paths, want) || tree.Truncated {
		t.Fatalf("tree = %+v, want %v", tree, want)
	}
	if capped, _ := (CLI{}).WorkingTree(ctx, wt, 1); len(capped.Paths) != 1 || !capped.Truncated {
		t.Fatalf("capped = %+v", capped)
	}

	tests := []struct {
		path  string
		lines []string
		found bool
	}{
		{"a.txt", []string{"one", "three"}, true},
		{"untracked/u.txt", []string{"u"}, true},
		{"new.txt", nil, false},
		{"skip.log", nil, false},
		{"untracked", nil, false},
		{"nope.txt", nil, false},
	}
	for _, tt := range tests {
		lines, found, err := CLI{}.WorkingFile(ctx, wt, tt.path)
		if err != nil || found != tt.found || !slices.Equal(lines, tt.lines) {
			t.Errorf("WorkingFile(%s) = %v, %v, %v; want %v, %v", tt.path, lines, found, err, tt.lines, tt.found)
		}
	}
	if _, _, err := (CLI{}).WorkingFile(ctx, wt, "../x"); err == nil {
		t.Error("WorkingFile(../x) succeeded, want an error")
	}
}

func TestWorkingChangesDoesNotFollowSymlinks(t *testing.T) {
	_, wt, _ := historyRepo(t)
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(wt, "link.txt")); err != nil {
		t.Fatal(err)
	}
	got, err := CLI{}.WorkingChanges(context.Background(), wt, 10)
	if err != nil {
		t.Fatalf("WorkingChanges: %v", err)
	}
	if len(got.Files) != 1 || got.Files[0].Path != "link.txt" || slices.Contains(got.Files[0].New, "secret") {
		t.Fatalf("changes = %+v, want the link target, not the file it points at", got)
	}
}

func TestWorktrees(t *testing.T) {
	repo, wt, _ := historyRepo(t)
	ctx := context.Background()
	detached := filepath.Join(t.TempDir(), "detached")
	gitRun(t, repo, "worktree", "add", "-q", "--detach", detached)
	gone := filepath.Join(t.TempDir(), "gone")
	gitRun(t, repo, "worktree", "add", "-q", "-b", "gone", gone)
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	real := func(p string) string {
		t.Helper()
		r, err := filepath.EvalSymlinks(p)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	want := []Worktree{{Path: real(repo), Branch: "main"}, {Path: real(wt), Branch: "feature"}, {Path: real(detached)}}
	// Asked from a linked worktree, the answer is the same.
	for _, dir := range []string{repo, wt} {
		got, err := CLI{}.Worktrees(ctx, dir)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("Worktrees(%s) = %+v, %v\nwant %+v", dir, got, err, want)
		}
	}
}

func TestCommitChangeCounts(t *testing.T) {
	repo, _, sha := historyRepo(t)
	for _, tt := range []struct {
		name  string
		limit int
		total DiffStat
		stats []FileStat
	}{
		{"first", 1, DiffStat{Changed: 3, Insertions: 3}, []FileStat{{Path: "a.txt", Insertions: 2}}},
		{"second", 2, DiffStat{Changed: 2, Insertions: 1, Deletions: 1}, []FileStat{{Path: "a.txt", Insertions: 1, Deletions: 1}, {Path: "bin.dat"}}},
		{"f1", 2, DiffStat{Changed: 2, Insertions: 1, Deletions: 1}, []FileStat{{Path: "b.txt", Deletions: 1}, {Path: "new.txt", Insertions: 1}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			changes, err := CLI{}.CommitChanges(t.Context(), repo, sha[tt.name], tt.limit)
			if err != nil {
				t.Fatal(err)
			}
			if changes.Total == nil || *changes.Total != tt.total || !slices.Equal(changes.Stats, tt.stats) {
				t.Fatalf("counts = %+v and %+v, want %+v and %+v", changes.Total, changes.Stats, tt.total, tt.stats)
			}
		})
	}
}
