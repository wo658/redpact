// Package github runs the gh CLI, signed in as the user, to open and
// follow pull requests (decision 0025). Redpact holds no GitHub token of
// its own.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// CLI runs gh from PATH. Each call runs in a repository, so gh names the
// GitHub repository from its origin.
type CLI struct{}

// Status is where a pull request stands, as gh names it: OPEN, MERGED or
// CLOSED.
type Status struct {
	State string
	// MergeCommit is empty until GitHub merged it.
	MergeCommit string
}

// Ready returns why gh cannot be used, or nil when it is installed and
// signed in to github.com.
func (CLI) Ready(ctx context.Context) error {
	if _, err := exec.LookPath("gh"); err != nil {
		return errors.New("the GitHub CLI (gh) is not installed")
	}
	if _, err := run(ctx, "", "", "auth", "status", "--hostname", "github.com"); err != nil {
		return errors.New("gh is not signed in to github.com; run `gh auth login`")
	}
	return nil
}

// FindPR returns the URL of the open pull request whose head is branch,
// or "" when there is none.
func (CLI) FindPR(ctx context.Context, repo, branch string) (string, error) {
	out, err := run(ctx, repo, "", "pr", "list", "--head", branch, "--state", "open", "--json", "url", "--limit", "1")
	if err != nil {
		return "", err
	}
	var prs []struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal([]byte(out), &prs); err != nil {
		return "", fmt.Errorf("gh pr list answered %q: %w", out, err)
	}
	if len(prs) == 0 {
		return "", nil
	}
	return prs[0].URL, nil
}

// CreatePR opens a pull request of head into base and returns its URL.
func (CLI) CreatePR(ctx context.Context, repo, base, head, title, body string) (string, error) {
	out, err := run(ctx, repo, body, "pr", "create", "--base", base, "--head", head, "--title", title, "--body-file", "-")
	if err != nil {
		return "", err
	}
	// gh may say what it does first; the URL is the last line.
	lines := strings.Split(strings.TrimSpace(out), "\n")
	url := strings.TrimSpace(lines[len(lines)-1])
	if !strings.HasPrefix(url, "https://") {
		return "", fmt.Errorf("gh pr create answered no URL: %q", out)
	}
	return url, nil
}

// Comment adds a comment to the pull request at url.
func (CLI) Comment(ctx context.Context, repo, url, body string) error {
	_, err := run(ctx, repo, body, "pr", "comment", url, "--body-file", "-")
	return err
}

// View returns where the pull request at url stands.
func (CLI) View(ctx context.Context, repo, url string) (Status, error) {
	out, err := run(ctx, repo, "", "pr", "view", url, "--json", "state,mergeCommit")
	if err != nil {
		return Status{}, err
	}
	var v struct {
		State       string `json:"state"`
		MergeCommit *struct {
			OID string `json:"oid"`
		} `json:"mergeCommit"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		return Status{}, fmt.Errorf("gh pr view answered %q: %w", out, err)
	}
	s := Status{State: v.State}
	if v.MergeCommit != nil {
		s.MergeCommit = v.MergeCommit.OID
	}
	return s, nil
}

// run runs gh in dir with stdin and returns its stdout. gh never prompts:
// nobody watches its terminal.
func run(ctx context.Context, dir, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GIT_TERMINAL_PROMPT=0", "NO_COLOR=1")
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("gh %s: %s", args[0], msg)
	}
	return stdout.String(), nil
}
