package runner

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/store"
)

type fixedClock time.Time

func (c fixedClock) Now() time.Time { return time.Time(c) }

// exploreRepo is a repository with one commit, or none when empty.
func exploreRepo(t *testing.T, commit bool) string {
	t.Helper()
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	if commit {
		run("-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "first")
	}
	return repo
}

func TestExplorerRecordsASession(t *testing.T) {
	repo := exploreRepo(t, true)
	st := store.New(t.TempDir())
	at := time.Date(2026, 12, 8, 1, 2, 3, 0, time.UTC)
	e := Explorer{Store: st, Git: git.CLI{}, Clock: fixedClock(at)}
	ctx := context.Background()
	if active, err := e.Active(ctx, repo); err != nil || active {
		t.Fatalf("active = %v, %v before start", active, err)
	}
	if err := e.Start(ctx, repo, "waiting list"); err != nil {
		t.Fatal(err)
	}
	if active, err := e.Active(ctx, repo); err != nil || !active {
		t.Fatalf("active = %v, %v after start", active, err)
	}
	// A query string or fragment never reaches the record, whoever sent
	// the exchange.
	if err := e.Add(ctx, repo, evidence.Exchange{Method: "POST", Path: "/wait?token=s3cret#frag", Status: "409", Response: "already waiting"}); err != nil {
		t.Fatal(err)
	}
	if err := e.Finish(ctx, repo, "fail", "twice"); err != nil {
		t.Fatal(err)
	}
	root, err := git.CLI{}.Root(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.Explorations(evidence.CheckoutID(root))
	if err != nil || len(got) != 1 {
		t.Fatalf("explorations = %+v, %v; want one", got, err)
	}
	s := got[0]
	head, _ := git.CLI{}.Head(ctx, repo)
	if s.Title != "waiting list" || s.Commit != head || s.Started != at.Format(time.RFC3339Nano) || s.Result != "fail" || s.Note != "twice" {
		t.Fatalf("session = %+v", s)
	}
	if len(s.Requests) != 1 || s.Requests[0].Status != "409" || s.Requests[0].Method != "POST" || s.Requests[0].Path != "/wait" {
		t.Fatalf("requests = %+v", s.Requests)
	}
}

func TestExplorerRefuses(t *testing.T) {
	type step func(Explorer, string) error
	start := func(title string) step {
		return func(e Explorer, dir string) error { return e.Start(context.Background(), dir, title) }
	}
	add := func(e Explorer, dir string) error {
		return e.Add(context.Background(), dir, evidence.Exchange{Method: "GET", Path: "/"})
	}
	finish := func(result string) step {
		return func(e Explorer, dir string) error { return e.Finish(context.Background(), dir, result, "") }
	}
	for _, tc := range []struct {
		name     string
		before   []step
		do       step
		wantCode ExploreCode
		want     string
	}{
		{name: "start without a title", do: start(" "), wantCode: ExploreInvalid, want: "expected explore start <title>"},
		{name: "start twice", before: []step{start("one")}, do: start("two"), wantCode: ExploreActive, want: "finish the active exploration first"},
		{name: "a request before start", do: add, wantCode: ExploreNotActive, want: "start an exploration first"},
		{name: "a request that names no method", before: []step{start("one")}, do: func(e Explorer, dir string) error {
			return e.Add(context.Background(), dir, evidence.Exchange{Path: "/"})
		}, wantCode: ExploreInvalid, want: "a request needs a method"},
		{name: "finish before start", do: finish("observed"), wantCode: ExploreNotActive, want: "start an exploration first"},
		{name: "finish twice", before: []step{start("one"), finish("pass")}, do: finish("pass"), wantCode: ExploreNotActive, want: "start an exploration first"},
		{name: "a result that is not one", before: []step{start("one")}, do: finish("maybe"), wantCode: ExploreInvalid, want: "result must be pass, fail or observed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := exploreRepo(t, true)
			e := Explorer{Store: store.New(t.TempDir()), Git: git.CLI{}, Clock: fixedClock(time.Now())}
			for _, s := range tc.before {
				if err := s(e, repo); err != nil {
					t.Fatalf("before: %v", err)
				}
			}
			err := tc.do(e, repo)
			var refused *ExploreError
			if !errors.As(err, &refused) || refused.Code != tc.wantCode || err.Error() != tc.want {
				t.Fatalf("err = %v (%T), want %s %q", err, err, tc.wantCode, tc.want)
			}
		})
	}
}

func TestExplorerOutsideAWorktree(t *testing.T) {
	e := Explorer{Store: store.New(t.TempDir()), Git: git.CLI{}, Clock: fixedClock(time.Now())}
	_, err := e.Active(context.Background(), t.TempDir())
	var refused *ExploreError
	if !errors.As(err, &refused) || refused.Code != ExploreNoWorktree || !strings.HasPrefix(err.Error(), "run redpact explore inside a git worktree: ") {
		t.Fatalf("err = %v, want no_worktree naming the worktree", err)
	}
}

func TestExplorerNeedsACommit(t *testing.T) {
	repo := exploreRepo(t, false)
	st := store.New(t.TempDir())
	e := Explorer{Store: st, Git: git.CLI{}, Clock: fixedClock(time.Now())}
	err := e.Start(context.Background(), repo, "one")
	if err == nil {
		t.Fatal("start before the first commit succeeded")
	}
	// Not a mistake in the call: it is reported as it happened.
	if errors.As(err, new(*ExploreError)) {
		t.Fatalf("err = %v, want git's own error", err)
	}
	root, _ := git.CLI{}.Root(context.Background(), repo)
	if got, err := st.Explorations(evidence.CheckoutID(root)); err != nil || len(got) != 0 {
		t.Fatalf("explorations = %+v, %v; want none kept", got, err)
	}
}
