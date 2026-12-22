package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// deliveryRepo builds a repository whose commits carry the user's identity
// from its own config, with main and two feature worktrees:
//
//	main:  first -- second (edits a.txt)
//	clean: first -- c1 (adds new.txt)
//	clash: first -- x1 (edits a.txt and b.txt another way)
//
// and b.txt edited on main in "second" too, so clash conflicts in both.
func deliveryRepo(t *testing.T) (repo, clean, clash, merge string) {
	t.Helper()
	// The repository's config is the identity, as on a user's machine. A
	// commit hook running these tests exports its own author, which would
	// win over the config.
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	for _, name := range []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_AUTHOR_DATE", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL", "GIT_COMMITTER_DATE"} {
		// Setenv restores the variable after the test; Unsetenv removes it
		// for now.
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo = filepath.Join(root, "repo")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "init", "-q", "-b", "main")
	gitRun(t, repo, "config", "user.name", "Pat Person")
	gitRun(t, repo, "config", "user.email", "pat@example.com")
	write(t, repo, "a.txt", "one\ntwo\n")
	write(t, repo, "b.txt", "bee\n")
	write(t, repo, ".gitignore", "cache/\n")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "-m", "first")

	clean = filepath.Join(root, "clean")
	gitRun(t, repo, "worktree", "add", "-q", "-b", "clean", clean)
	write(t, clean, "new.txt", "fresh\n")
	gitRun(t, clean, "add", "-A")
	gitRun(t, clean, "commit", "-q", "-m", "c1")

	clash = filepath.Join(root, "clash")
	gitRun(t, repo, "worktree", "add", "-q", "-b", "clash", clash)
	write(t, clash, "a.txt", "one\nTWO\n")
	write(t, clash, "b.txt", "wasp\n")
	gitRun(t, clash, "add", "-A")
	gitRun(t, clash, "commit", "-q", "-m", "x1")

	write(t, repo, "a.txt", "one\n2\n")
	write(t, repo, "b.txt", "bumblebee\n")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "-m", "second")
	return repo, clean, clash, filepath.Join(root, "state", "merge", "r1")
}

func TestMergeWorktreeAndCleanMerge(t *testing.T) {
	repo, clean, _, merge := deliveryRepo(t)
	ctx := context.Background()
	main := head(t, repo)

	if err := (CLI{}).MergeWorktree(ctx, repo, merge, main); err != nil {
		t.Fatalf("MergeWorktree (new): %v", err)
	}
	if got := head(t, merge); got != main {
		t.Fatalf("merge worktree at %s, want main's %s", got, main)
	}
	if branch := strings.TrimSpace(gitOut(t, merge, "branch", "--show-current")); branch != "" {
		t.Fatalf("merge worktree is on branch %q, want detached", branch)
	}

	// A merge left half-done, edits and untracked files go; ignored files
	// stay.
	if _, err := (CLI{}).Merge(ctx, repo, merge, head(t, clean)); err != nil {
		t.Fatalf("Merge: %v", err)
	}
	write(t, merge, "junk.txt", "j")
	write(t, merge, "cache/build", "kept")
	if err := (CLI{}).MergeWorktree(ctx, repo, merge, main); err != nil {
		t.Fatalf("MergeWorktree (reset): %v", err)
	}
	if status := gitOut(t, merge, "status", "--porcelain"); status != "" {
		t.Fatalf("after a reset the merge worktree has changes:\n%s", status)
	}
	mergeHead := strings.TrimSpace(gitOut(t, merge, "rev-parse", "--path-format=absolute", "--git-path", "MERGE_HEAD"))
	if _, err := os.Stat(mergeHead); err == nil {
		t.Fatal("a merge is still in progress")
	}
	if data, err := os.ReadFile(filepath.Join(merge, "cache", "build")); err != nil || string(data) != "kept" {
		t.Fatalf("ignored file = %q, %v; want it kept", data, err)
	}

	// CleanMerge drops a half-done merge and leaves the commit.
	if _, err := (CLI{}).Merge(ctx, repo, merge, head(t, clean)); err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if err := (CLI{}).CleanMerge(ctx, repo, merge); err != nil {
		t.Fatalf("CleanMerge: %v", err)
	}
	if status := gitOut(t, merge, "status", "--porcelain"); status != "" || head(t, merge) != main {
		t.Fatalf("after CleanMerge: head %s, status:\n%s", head(t, merge), status)
	}
	// A merge worktree that was never made needs no cleaning.
	if err := (CLI{}).CleanMerge(ctx, repo, filepath.Join(filepath.Dir(merge), "none")); err != nil {
		t.Fatalf("CleanMerge of nothing: %v", err)
	}
}

func TestMergeCommitAndLand(t *testing.T) {
	repo, clean, _, merge := deliveryRepo(t)
	ctx := context.Background()
	main, branch := head(t, repo), head(t, clean)
	if err := (CLI{}).MergeWorktree(ctx, repo, merge, main); err != nil {
		t.Fatal(err)
	}
	conflicts, err := CLI{}.Merge(ctx, repo, merge, branch)
	if err != nil || len(conflicts) != 0 {
		t.Fatalf("Merge = %v, %v; want a clean merge", conflicts, err)
	}
	// Nothing is committed yet.
	if got := head(t, merge); got != main {
		t.Fatalf("the merge was committed: head %s", got)
	}
	// A hook an agent could not have planted anyway must not run.
	hooks := strings.TrimSpace(gitOut(t, repo, "rev-parse", "--path-format=absolute", "--git-path", "hooks"))
	write(t, hooks, "pre-commit", "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(filepath.Join(hooks, "pre-commit"), 0o755); err != nil {
		t.Fatal(err)
	}
	commit, err := CLI{}.CommitMerge(ctx, repo, merge, "Merge branch 'clean' into main")
	if err != nil {
		t.Fatalf("CommitMerge: %v", err)
	}
	if got := strings.TrimSpace(gitOut(t, repo, "log", "-1", "--format=%P|%an|%ae|%s", commit)); got != main+" "+branch+"|Pat Person|pat@example.com|Merge branch 'clean' into main" {
		t.Fatalf("merge commit = %q", got)
	}

	// The reference moves only from the value that was read.
	gitRun(t, repo, "branch", "release", main)
	if err := (CLI{}).UpdateRef(ctx, repo, "release", commit, branch); err == nil {
		t.Fatal("UpdateRef with a wrong old value moved the branch")
	}
	if err := (CLI{}).UpdateRef(ctx, repo, "release", commit, main); err != nil {
		t.Fatalf("UpdateRef: %v", err)
	}
	if got := strings.TrimSpace(gitOut(t, repo, "rev-parse", "release")); got != commit {
		t.Fatalf("release = %s, want the merge commit", got)
	}

	// main is checked out in the repository's own worktree.
	if got, err := (CLI{}).BranchWorktree(ctx, repo, "main"); err != nil || got != repo {
		t.Fatalf("BranchWorktree(main) = %q, %v; want %q", got, err, repo)
	}
	if got, err := (CLI{}).BranchWorktree(ctx, repo, "release"); err != nil || got != "" {
		t.Fatalf("BranchWorktree(release) = %q, %v; want none", got, err)
	}
	if dirty, err := (CLI{}).Dirty(ctx, repo); err != nil || dirty {
		t.Fatalf("Dirty = %v, %v; want clean", dirty, err)
	}
	// An untracked file is not a change that a merge could lose.
	write(t, repo, "notes.txt", "n")
	if dirty, err := (CLI{}).Dirty(ctx, repo); err != nil || dirty {
		t.Fatalf("Dirty with an untracked file = %v, %v; want clean", dirty, err)
	}
	write(t, repo, "b.txt", "edited\n")
	if dirty, err := (CLI{}).Dirty(ctx, repo); err != nil || !dirty {
		t.Fatalf("Dirty with an edit = %v, %v; want dirty", dirty, err)
	}
	gitRun(t, repo, "checkout", "-q", "--", "b.txt")
	if err := (CLI{}).FastForward(ctx, repo, commit); err != nil {
		t.Fatalf("FastForward: %v", err)
	}
	if got := head(t, repo); got != commit {
		t.Fatalf("main = %s, want the merge commit", got)
	}
	if _, err := os.Stat(filepath.Join(repo, "new.txt")); err != nil {
		t.Fatalf("main's worktree lacks the merged file: %v", err)
	}
	// A commit that is not ahead of the branch cannot be fast-forwarded to.
	gitRun(t, clean, "commit", "-q", "--no-verify", "--allow-empty", "-m", "c2")
	if err := (CLI{}).FastForward(ctx, repo, head(t, clean)); err == nil {
		t.Fatal("FastForward to a diverged commit succeeded")
	}

	for _, tt := range []struct {
		commit, of string
		want       bool
	}{{branch, commit, true}, {commit, branch, false}, {commit, commit, true}} {
		if got, err := (CLI{}).IsAncestor(ctx, repo, tt.commit, tt.of); err != nil || got != tt.want {
			t.Errorf("IsAncestor(%s, %s) = %v, %v; want %v", tt.commit[:7], tt.of[:7], got, err, tt.want)
		}
	}
	if dir, err := (CLI{}).CommonDir(ctx, merge); err != nil || dir != filepath.Join(repo, ".git") {
		t.Fatalf("CommonDir = %q, %v; want the repository's .git", dir, err)
	}
}

func TestMergeConflictAndResolution(t *testing.T) {
	repo, _, clash, merge := deliveryRepo(t)
	ctx := context.Background()
	main, branch := head(t, repo), head(t, clash)
	if err := (CLI{}).MergeWorktree(ctx, repo, merge, main); err != nil {
		t.Fatal(err)
	}
	conflicts, err := CLI{}.Merge(ctx, repo, merge, branch)
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if want := []string{"a.txt", "b.txt"}; !reflect.DeepEqual(conflicts, want) {
		t.Fatalf("conflicts = %v, want %v", conflicts, want)
	}
	if got, err := (CLI{}).Unmerged(ctx, repo, merge); err != nil || !reflect.DeepEqual(got, conflicts) {
		t.Fatalf("Unmerged = %v, %v; want %v", got, err, conflicts)
	}
	// Before anyone edits, only the conflicted files differ from the merge.
	if got, err := (CLI{}).Touched(ctx, repo, merge); err != nil || !reflect.DeepEqual(got, conflicts) {
		t.Fatalf("Touched = %v, %v; want %v", got, err, conflicts)
	}
	if got, err := (CLI{}).Markers(ctx, repo, merge, conflicts); err != nil || !reflect.DeepEqual(got, conflicts) {
		t.Fatalf("Markers = %v, %v; want both files", got, err)
	}

	// An agent resolves one file, edits a file that did not conflict and
	// adds another.
	write(t, merge, "a.txt", "one\nTWO and 2\n")
	write(t, merge, ".gitignore", "cache/\nmore/\n")
	write(t, merge, "extra.txt", "x")
	if got, err := (CLI{}).Markers(ctx, repo, merge, conflicts); err != nil || !reflect.DeepEqual(got, []string{"b.txt"}) {
		t.Fatalf("Markers = %v, %v; want b.txt", got, err)
	}
	if got, err := (CLI{}).Touched(ctx, repo, merge); err != nil || !reflect.DeepEqual(got, []string{".gitignore", "a.txt", "b.txt", "extra.txt"}) {
		t.Fatalf("Touched = %v, %v", got, err)
	}

	// Staging the conflicted files alone leaves the others out of the merge.
	write(t, merge, "b.txt", "wasp and bumblebee\n")
	if err := (CLI{}).Stage(ctx, repo, merge, conflicts); err != nil {
		t.Fatalf("Stage: %v", err)
	}
	if got, err := (CLI{}).Unmerged(ctx, repo, merge); err != nil || len(got) != 0 {
		t.Fatalf("Unmerged after staging = %v, %v; want none", got, err)
	}
	commit, err := CLI{}.CommitMerge(ctx, repo, merge, "Merge branch 'clash' into main")
	if err != nil {
		t.Fatalf("CommitMerge: %v", err)
	}
	if got := gitOut(t, repo, "show", commit+":b.txt"); got != "wasp and bumblebee\n" {
		t.Fatalf("b.txt in the merge commit = %q", got)
	}
	if got := gitOut(t, repo, "show", commit+":.gitignore"); got != "cache/\n" {
		t.Fatalf(".gitignore in the merge commit = %q, want it untouched", got)
	}
	if got := gitOut(t, repo, "ls-tree", "--name-only", commit); strings.Contains(got, "extra.txt") {
		t.Fatalf("the merge commit holds the file that was not staged:\n%s", got)
	}

	// A conflicted file the agent deleted is staged as a deletion.
	if err := (CLI{}).MergeWorktree(ctx, repo, merge, main); err != nil {
		t.Fatal(err)
	}
	if _, err := (CLI{}).Merge(ctx, repo, merge, branch); err != nil {
		t.Fatal(err)
	}
	write(t, merge, "a.txt", "resolved\n")
	if err := os.Remove(filepath.Join(merge, "b.txt")); err != nil {
		t.Fatal(err)
	}
	if got, err := (CLI{}).Markers(ctx, repo, merge, conflicts); err != nil || len(got) != 0 {
		t.Fatalf("Markers = %v, %v; want none", got, err)
	}
	if err := (CLI{}).Stage(ctx, repo, merge, conflicts); err != nil {
		t.Fatalf("Stage with a deleted file: %v", err)
	}
	if got, err := (CLI{}).Unmerged(ctx, repo, merge); err != nil || len(got) != 0 {
		t.Fatalf("Unmerged = %v, %v; want none", got, err)
	}
}

func TestMergeWorktreeMustKeepItsGitFolder(t *testing.T) {
	repo, _, clash, merge := deliveryRepo(t)
	ctx := context.Background()
	main := head(t, repo)
	if err := (CLI{}).MergeWorktree(ctx, repo, merge, main); err != nil {
		t.Fatal(err)
	}
	if _, err := (CLI{}).Merge(ctx, repo, merge, head(t, clash)); err != nil {
		t.Fatal(err)
	}

	// An agent points the worktree at a Git folder of its own making.
	other := filepath.Join(filepath.Dir(repo), "other")
	if err := os.Mkdir(other, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, other, "init", "-q")
	if err := os.WriteFile(filepath.Join(merge, ".git"), []byte("gitdir: "+filepath.Join(other, ".git")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := (CLI{}).Unmerged(ctx, repo, merge); err == nil || !strings.Contains(err.Error(), "Git folder") {
		t.Fatalf("Unmerged in a redirected worktree: %v, want a refusal", err)
	}
	if err := (CLI{}).Stage(ctx, repo, merge, []string{"a.txt"}); err == nil {
		t.Fatal("Stage ran in a redirected worktree")
	}
	if _, err := (CLI{}).CommitMerge(ctx, repo, merge, "m"); err == nil {
		t.Fatal("CommitMerge ran in a redirected worktree")
	}
	// The next delivery makes the worktree again rather than trust it.
	if err := (CLI{}).MergeWorktree(ctx, repo, merge, main); err != nil {
		t.Fatalf("MergeWorktree over a redirected worktree: %v", err)
	}
	if got := head(t, merge); got != main {
		t.Fatalf("merge worktree at %s, want %s", got, main)
	}
	if got, err := (CLI{}).Unmerged(ctx, repo, merge); err != nil || len(got) != 0 {
		t.Fatalf("Unmerged in the new worktree = %v, %v", got, err)
	}
}

func TestLocalBranch(t *testing.T) {
	repo, clean, _, _ := deliveryRepo(t)
	ctx := context.Background()
	gitRun(t, repo, "tag", "v1")

	tests := []struct {
		name, branch, want string
	}{
		{"the branch checked out", "main", head(t, repo)},
		{"a branch of another worktree", "clean", head(t, clean)},
		{"no such branch", "nope", ""},
		{"a tag is not a branch", "v1", ""},
		{"a commit is not a branch", head(t, repo), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (CLI{}).LocalBranch(ctx, repo, tt.branch)
			if err != nil {
				t.Fatalf("LocalBranch: %v", err)
			}
			if got != tt.want {
				t.Fatalf("LocalBranch(%q) = %q, want %q", tt.branch, got, tt.want)
			}
		})
	}
}

func TestWorkMerged(t *testing.T) {
	repo, wt, sha := historyRepo(t)
	c := CLI{}
	check := func(dir, delivered, into string, want bool) {
		t.Helper()
		got, err := c.WorkMerged(t.Context(), dir, delivered, into)
		if err != nil || got != want {
			t.Errorf("WorkMerged(%s, %s, %s) = %v, %v; want %v", dir, delivered, into, got, err, want)
		}
	}
	check(repo, sha["second"], "main", false)
	check(wt, "", "", false)
	check(wt, sha["first"], "main", false)
	check(wt, sha["f1"], "release", false)
	check(wt, sha["f1"], "main", true)
	gitRun(t, repo, "-c", "user.name=Tester", "-c", "user.email=t@t", "merge", "-qm", "Merge work", "feature")
	check(wt, "", "", true)
	write(t, wt, "untracked", "new work")
	check(wt, "", "", false)
	fresh := filepath.Join(t.TempDir(), "fresh")
	gitRun(t, repo, "worktree", "add", "-qb", "fresh", fresh)
	check(fresh, "", "", false)
	write(t, repo, "later", "base advanced")
	commit(t, repo, "base advances")
	gitRun(t, fresh, "merge", "--ff-only", "main")
	check(fresh, "", "", false)
	write(t, repo, "forward", "base advances again")
	commit(t, repo, "base advances again")
	gitRun(t, fresh, "rebase", "main")
	check(fresh, "", "", false)
	gitRun(t, repo, "update-ref", "refs/remotes/origin/trunk", head(t, repo))
	gitRun(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/trunk")
	if err := os.Remove(filepath.Join(wt, "untracked")); err != nil {
		t.Fatal(err)
	}
	check(wt, "", "", true)
}

// A resolved merge can be put on the branch itself, and what the
// resolution wrote is told apart from what either side brought.
func TestResolutionOnTheBranch(t *testing.T) {
	repo, _, clash, merge := deliveryRepo(t)
	ctx := t.Context()
	write(t, repo, "main-only.txt", "main\n")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "-m", "third")
	main, branch := head(t, repo), head(t, clash)
	if err := (CLI{}).MergeWorktree(ctx, repo, merge, main); err != nil {
		t.Fatal(err)
	}
	conflicts, err := CLI{}.Merge(ctx, repo, merge, branch)
	if err != nil {
		t.Fatal(err)
	}
	write(t, merge, "a.txt", "one\nTWO and 2\n")
	write(t, merge, "b.txt", "wasp and bumblebee\n")
	if err := (CLI{}).Stage(ctx, repo, merge, conflicts); err != nil {
		t.Fatal(err)
	}
	commit, err := CLI{}.CommitOnto(ctx, repo, merge, branch, main, "Merge branch 'main' into clash")
	if err != nil {
		t.Fatalf("CommitOnto: %v", err)
	}
	if got, want := strings.TrimSpace(gitOut(t, repo, "log", "-1", "--format=%an|%P|%s", commit)), "Pat Person|"+branch+" "+main+"|Merge branch 'main' into clash"; got != want {
		t.Fatalf("commit = %s, want %s", got, want)
	}
	if err := (CLI{}).FastForward(ctx, clash, commit); err != nil {
		t.Fatalf("the branch does not move forward to it: %v", err)
	}

	objects := gitOut(t, repo, "count-objects")
	got, err := CLI{}.ResolutionChanges(ctx, repo, commit, 10)
	if err != nil {
		t.Fatalf("ResolutionChanges: %v", err)
	}
	// main-only.txt came in without a conflict, so nobody resolved it.
	if len(got.Files) != 2 || got.Files[0].Path != "a.txt" || got.Files[1].Path != "b.txt" {
		t.Fatalf("files = %+v, want a.txt and b.txt alone", got.Files)
	}
	a := got.Files[0]
	if !slices.ContainsFunc(a.Old, func(l string) bool { return strings.HasPrefix(l, "<<<<<<<") }) || !reflect.DeepEqual(a.New, []string{"one", "TWO and 2"}) {
		t.Fatalf("a.txt = %q -> %q, want the conflict and its resolution", a.Old, a.New)
	}
	if after := gitOut(t, repo, "count-objects"); after != objects {
		t.Fatalf("reading it left objects in the repository: %s, then %s", objects, after)
	}
	if _, err := (CLI{}).ResolutionChanges(ctx, repo, main, 10); !errors.Is(err, ErrNotMerge) {
		t.Fatalf("ResolutionChanges of a plain commit = %v, want ErrNotMerge", err)
	}
}
