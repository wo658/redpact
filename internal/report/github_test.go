package report

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGH puts a gh on PATH that logs its arguments and stdin to calls and
// runs script, a shell body that may read "$@".
func fakeGH(t *testing.T, script string) (calls string) {
	t.Helper()
	dir := t.TempDir()
	calls = filepath.Join(dir, "calls")
	body := "#!/bin/sh\necho \"$PWD|$*\" >> " + calls + "\n" +
		"case \"$*\" in *--body-file*) cat >> " + calls + ";; esac\n" + script + "\n"
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/bin:/usr/bin")
	return calls
}

func logged(t *testing.T, calls string) string {
	t.Helper()
	data, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestReady(t *testing.T) {
	t.Run("signed in", func(t *testing.T) {
		calls := fakeGH(t, "exit 0")
		if err := (CLI{}).Ready(context.Background()); err != nil {
			t.Fatalf("Ready = %v, want nil", err)
		}
		if got := logged(t, calls); !strings.Contains(got, "auth status") {
			t.Fatalf("calls = %q, want auth status", got)
		}
	})
	t.Run("signed out", func(t *testing.T) {
		fakeGH(t, "echo 'You are not logged into any GitHub hosts.' >&2; exit 1")
		err := (CLI{}).Ready(context.Background())
		if err == nil || !strings.Contains(err.Error(), "gh auth login") {
			t.Fatalf("Ready = %v, want one that says to run gh auth login", err)
		}
	})
	t.Run("not installed", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		err := (CLI{}).Ready(context.Background())
		if err == nil || !strings.Contains(err.Error(), "not installed") {
			t.Fatalf("Ready = %v, want not installed", err)
		}
	})
}

func TestFindPR(t *testing.T) {
	calls := fakeGH(t, `echo '[{"url":"https://github.com/acme/shop/pull/7"}]'`)
	repo := t.TempDir()
	url, err := CLI{}.FindPR(context.Background(), repo, "feature")
	if err != nil || url != "https://github.com/acme/shop/pull/7" {
		t.Fatalf("FindPR = %q, %v", url, err)
	}
	if got := logged(t, calls); !strings.Contains(got, repo+"|pr list --head feature --state open --json url --limit 1") {
		t.Fatalf("calls = %q", got)
	}
	fakeGH(t, `echo '[]'`)
	if url, err := (CLI{}).FindPR(context.Background(), repo, "feature"); err != nil || url != "" {
		t.Fatalf("FindPR with none open = %q, %v; want \"\"", url, err)
	}
}

func TestCreatePR(t *testing.T) {
	calls := fakeGH(t, `echo 'Creating pull request for feature into main'; echo 'https://github.com/acme/shop/pull/8'`)
	url, err := CLI{}.CreatePR(context.Background(), t.TempDir(), "main", "feature", "Retry once", "the body")
	if err != nil || url != "https://github.com/acme/shop/pull/8" {
		t.Fatalf("CreatePR = %q, %v", url, err)
	}
	got := logged(t, calls)
	if !strings.Contains(got, "pr create --base main --head feature --title Retry once --body-file -") || !strings.Contains(got, "the body") {
		t.Fatalf("calls = %q", got)
	}
	fakeGH(t, "echo 'GraphQL: Head sha can not be blank' >&2; exit 1")
	if _, err := (CLI{}).CreatePR(context.Background(), t.TempDir(), "main", "feature", "t", "b"); err == nil || !strings.Contains(err.Error(), "Head sha can not be blank") {
		t.Fatalf("CreatePR error = %v, want gh's message", err)
	}
}

func TestComment(t *testing.T) {
	calls := fakeGH(t, "exit 0")
	if err := (CLI{}).Comment(context.Background(), t.TempDir(), "https://github.com/acme/shop/pull/7", "version 2"); err != nil {
		t.Fatal(err)
	}
	if got := logged(t, calls); !strings.Contains(got, "pr comment https://github.com/acme/shop/pull/7 --body-file -") || !strings.Contains(got, "version 2") {
		t.Fatalf("calls = %q", got)
	}
}

func TestGitHubView(t *testing.T) {
	fakeGH(t, `echo '{"state":"MERGED","mergeCommit":{"oid":"abc123"}}'`)
	got, err := CLI{}.View(context.Background(), t.TempDir(), "https://github.com/acme/shop/pull/7")
	if err != nil || got.State != "MERGED" || got.MergeCommit != "abc123" {
		t.Fatalf("View = %+v, %v", got, err)
	}
	fakeGH(t, `echo '{"state":"OPEN","mergeCommit":null}'`)
	got, err = CLI{}.View(context.Background(), t.TempDir(), "https://github.com/acme/shop/pull/7")
	if err != nil || got.State != "OPEN" || got.MergeCommit != "" {
		t.Fatalf("View = %+v, %v", got, err)
	}
}
