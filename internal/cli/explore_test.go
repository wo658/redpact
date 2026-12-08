package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
	"github.com/wo658/redpact/internal/store"
)

func TestHelpListsExplore(t *testing.T) {
	var output bytes.Buffer
	Run(context.Background(), []string{"help"}, Env{Stdout: &output})
	if !strings.Contains(output.String(), "explore start") {
		t.Fatal("help must explain how to start recording exploratory HTTP requests")
	}
}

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
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte("already waiting"))
	}))
	defer server.Close()
	repo := exploreRepo(t, true)
	st := store.New(t.TempDir())
	at := time.Date(2026, 12, 8, 1, 2, 3, 0, time.UTC)
	e := Explorer{Store: st, Git: git.CLI{}, Now: func() time.Time { return at }}
	ctx := context.Background()
	var out bytes.Buffer
	for _, args := range [][]string{
		{"start", "waiting list"},
		{"curl", "-X", "POST", server.URL + "/wait"},
		{"finish", "--result", "fail", "--note", "twice"},
	} {
		if err := e.Run(ctx, repo, args, &out); err != nil {
			t.Fatalf("explore %v: %v", args, err)
		}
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
	if len(s.Requests) != 1 || s.Requests[0].Status != "409" || s.Requests[0].Method != "POST" || out.String() != "already waiting" {
		t.Fatalf("requests = %+v, terminal %q", s.Requests, out.String())
	}
}

func TestExplorerRefuses(t *testing.T) {
	for _, tc := range []struct {
		name string
		// before run first, and must succeed.
		before [][]string
		args   []string
		commit bool
		want   string
	}{
		{name: "no subcommand", commit: true, want: "expected explore start, curl or finish"},
		{name: "an unknown subcommand", args: []string{"stop"}, commit: true, want: "expected explore start, curl or finish"},
		{name: "start without a title", args: []string{"start", " "}, commit: true, want: "expected explore start <title>"},
		{name: "start twice", before: [][]string{{"start", "one"}}, args: []string{"start", "two"}, commit: true, want: "finish the active exploration first"},
		{name: "curl before start", args: []string{"curl", "http://127.0.0.1:1/"}, commit: true, want: "start an exploration first"},
		{name: "finish before start", args: []string{"finish"}, commit: true, want: "start an exploration first"},
		{name: "a result that is not one", before: [][]string{{"start", "one"}}, args: []string{"finish", "--result", "maybe"}, commit: true, want: "result must be pass, fail or observed"},
		{name: "an option without its value", before: [][]string{{"start", "one"}}, args: []string{"finish", "--note"}, commit: true, want: "expected a value after --note"},
		{name: "an unknown option", before: [][]string{{"start", "one"}}, args: []string{"finish", "--why", "x"}, commit: true, want: "unknown option --why"},
		{name: "a curl argument it does not take", before: [][]string{{"start", "one"}}, args: []string{"curl", "-o", "x", "http://127.0.0.1:1/"}, commit: true, want: `unexpected curl argument "-o"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := exploreRepo(t, tc.commit)
			e := Explorer{Store: store.New(t.TempDir()), Git: git.CLI{}, Now: time.Now}
			for _, args := range tc.before {
				if err := e.Run(context.Background(), repo, args, io.Discard); err != nil {
					t.Fatalf("explore %v: %v", args, err)
				}
			}
			err := e.Run(context.Background(), repo, tc.args, io.Discard)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("explore %v = %v, want %q", tc.args, err, tc.want)
			}
			// Each is a mistake in how explore was called, so it exits 2.
			if !errors.As(err, new(InputError)) {
				t.Fatalf("explore %v = %T, want an input error", tc.args, err)
			}
		})
	}
}

func TestExplorerOutsideAWorktree(t *testing.T) {
	e := Explorer{Store: store.New(t.TempDir()), Git: git.CLI{}, Now: time.Now}
	err := e.Run(context.Background(), t.TempDir(), []string{"start", "one"}, io.Discard)
	if !errors.As(err, new(InputError)) || !strings.Contains(err.Error(), "inside a git worktree") {
		t.Fatalf("err = %v, want an input error naming the worktree", err)
	}
}

func TestExplorerNeedsACommit(t *testing.T) {
	repo := exploreRepo(t, false)
	st := store.New(t.TempDir())
	e := Explorer{Store: st, Git: git.CLI{}, Now: time.Now}
	if err := e.Run(context.Background(), repo, []string{"start", "one"}, io.Discard); err == nil {
		t.Fatal("start before the first commit succeeded")
	}
	root, _ := git.CLI{}.Root(context.Background(), repo)
	if got, err := st.Explorations(evidence.CheckoutID(root)); err != nil || len(got) != 0 {
		t.Fatalf("explorations = %+v, %v; want none kept", got, err)
	}
}

// A request the agent can fix exits 2, like every other command's input
// problem; a request that ran and failed exits 1.
func TestExploreExitCodes(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{name: "recorded", want: ExitPassed},
		{name: "input", err: InputError{Err: errors.New("start an exploration first")}, want: ExitInput},
		{name: "request failed", err: errors.New("exit status 7"), want: ExitFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			explore := func(context.Context, string, []string, io.Writer) error { return tt.err }
			if got := Run(context.Background(), []string{"explore", "curl", "x"}, Env{Stdout: &stdout, Stderr: &stderr, Explore: explore}); got != tt.want {
				t.Fatalf("exit = %d, want %d", got, tt.want)
			}
			if tt.err != nil && !strings.Contains(stderr.String(), tt.err.Error()) {
				t.Fatalf("stderr = %q, want the error", stderr.String())
			}
		})
	}
}
