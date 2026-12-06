package git

import (
	"context"
	"strings"
)

// This file holds what a pull request needs of origin (decision 0025). Git
// talks to origin with the user's own credentials, but never asks for them
// on a terminal nobody watches.

// remoteEnv keeps Git from prompting for credentials.
var remoteEnv = []string{"GIT_TERMINAL_PROMPT=0"}

// Fetch brings origin's branch into refs/remotes/origin/<branch> and
// returns its commit, or "" when origin has no branch of that name.
func (CLI) Fetch(ctx context.Context, repo, branch string) (string, error) {
	ref := "refs/heads/" + branch
	listed, err := outputEnv(ctx, repo, remoteEnv, "ls-remote", "--heads", "origin", ref)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(listed) == "" {
		return "", nil
	}
	if _, err := outputEnv(ctx, repo, remoteEnv, "fetch", "-q", "--no-tags", "origin", "+"+ref+":refs/remotes/origin/"+branch); err != nil {
		return "", err
	}
	out, err := output(ctx, repo, "rev-parse", "--verify", "--end-of-options", "refs/remotes/origin/"+branch+"^{commit}")
	return strings.TrimSpace(out), err
}

// Push sets origin's branch to commit. It is never forced, so origin
// refuses a commit that is not ahead of its branch. The repository's hooks
// do not run: Redpact pushes what a person approved, not what a hook makes
// of it.
func (CLI) Push(ctx context.Context, repo, commit, branch string) error {
	_, err := outputEnv(ctx, repo, remoteEnv, "push", "-q", "--no-verify", "origin", commit+":refs/heads/"+branch)
	return err
}

// FirstSubject returns the subject of the oldest commit head has that base
// lacks, or "" when it has none.
func (CLI) FirstSubject(ctx context.Context, repo, base, head string) (string, error) {
	out, err := output(ctx, repo, "log", "--reverse", "--format=%s", "--end-of-options", base+".."+head)
	if err != nil {
		return "", err
	}
	first, _, _ := strings.Cut(out, "\n")
	return strings.TrimSpace(first), nil
}
