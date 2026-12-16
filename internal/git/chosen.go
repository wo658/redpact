package git

import (
	"context"
	"slices"
	"strings"
)

// chosenKey is the repository's Git config entry naming the base branch a
// person picked. It lives in the repository's own config, not in a tracked
// file, because the branch work goes into can differ between the people
// who work on the same repository.
const chosenKey = "redpact.base"

// ChosenBase returns the base branch picked for the repository dir is in,
// or "" when none was.
func (CLI) ChosenBase(ctx context.Context, dir string) (string, error) {
	out, err := output(ctx, dir, "config", "--get", chosenKey)
	if exitedWith(err, 1) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// SetBase picks branch as the base of the repository dir is in, shared by
// all its worktrees; an empty branch clears the choice.
func (CLI) SetBase(ctx context.Context, dir, branch string) error {
	if branch == "" {
		_, err := output(ctx, dir, "config", "--unset", chosenKey)
		// 5: there was no choice to clear.
		if exitedWith(err, 5) {
			return nil
		}
		return err
	}
	_, err := output(ctx, dir, "config", chosenKey, branch)
	return err
}

// Branches lists the repository's local branches, then its
// remote-tracking ones as "<remote>/<name>", each sorted. Symbolic refs
// such as origin/HEAD are left out.
func (CLI) Branches(ctx context.Context, dir string) ([]string, error) {
	out, err := output(ctx, dir, "for-each-ref", "--format=%(refname)%00%(symref)", "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	refs := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if name, sym, ok := strings.Cut(line, "\x00"); ok && sym == "" {
			refs[name] = ""
		}
	}
	return branchNames(refs), nil
}

// Branches is CLI.Branches answered from the snapshot.
func (t *Tracked) Branches(ctx context.Context, dir string) ([]string, error) {
	_, s, ok := t.snapshotOf(ctx, dir)
	if !ok {
		return t.CLI.Branches(ctx, dir)
	}
	return branchNames(s.refs), nil
}

func branchNames[V any](refs map[string]V) []string {
	local, remote := []string{}, []string{}
	for ref := range refs {
		if name, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
			local = append(local, name)
		} else if name, ok := strings.CutPrefix(ref, "refs/remotes/"); ok {
			remote = append(remote, name)
		}
	}
	slices.Sort(local)
	slices.Sort(remote)
	return append(local, remote...)
}
