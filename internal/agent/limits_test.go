package agent

import (
	"reflect"
	"slices"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

func TestLimitsOf(t *testing.T) {
	gitTools := []string{"Bash(git diff:*)", "Bash(git status:*)", "Bash(git log:*)", "Bash(git show:*)"}
	fileTools := append([]string{"Read", "Grep", "Glob", "Edit", "Write"}, gitTools...)
	tests := []struct {
		role evidence.Role
		want Limits
	}{
		{evidence.RoleMerge, Limits{Role: evidence.RoleMerge, Writes: WritesWorktree, Tools: append(slices.Clone(fileTools), "Skill(redpact-merge:resolve-conflicts)", "Skill(redpact-merge:repair-tests)"), Denied: []string{"WebFetch", "WebSearch"}, Network: NetworkNone}},
		{evidence.RoleAsk, Limits{Role: evidence.RoleAsk, Writes: WritesNothing, Tools: append([]string{"Read", "Grep", "Glob"}, gitTools...), Denied: []string{"WebFetch", "WebSearch", "Edit", "Write", "NotebookEdit"}, Network: NetworkNone}},
		{evidence.RoleSetup, Limits{Role: evidence.RoleSetup, Writes: WritesNothing, Tools: append([]string{"Read", "Grep", "Glob"}, append(slices.Clone(gitTools), "Skill(redpact:redpact)", "Bash(redpact context:*)", "Bash(redpact setup scan:*)")...), Denied: []string{"WebFetch", "WebSearch", "Edit", "Write", "NotebookEdit"}, Network: NetworkNone}},
	}
	if want := []evidence.Role{evidence.RoleMerge, evidence.RoleAsk, evidence.RoleSetup}; !slices.Equal(Roles, want) {
		t.Fatalf("Roles = %q, want %q", Roles, want)
	}
	for _, tt := range tests {
		t.Run(string(tt.role), func(t *testing.T) {
			if got := LimitsOf(tt.role); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("LimitsOf = %+v,\nwant %+v", got, tt.want)
			}
		})
	}
}

// The limits shown are the ones Build passes to the CLI.
func TestBuildFollowsLimits(t *testing.T) {
	for _, role := range Roles {
		t.Run(string(role), func(t *testing.T) {
			s := Spec{Role: role, Harness: evidence.HarnessClaude, Worktree: worktree, GitDir: gitDir, Home: home}
			cmd, err := Build(s)
			if err != nil {
				t.Fatal(err)
			}
			l := LimitsOf(role)
			allowed := between(cmd.Args, "--allowedTools", "--disallowedTools")
			denied := between(cmd.Args, "--disallowedTools", "--setting-sources")
			if !slices.Equal(allowed, l.Tools) || !slices.Equal(denied, l.Denied) {
				t.Fatalf("args allow %q and deny %q; limits say %q and %q", allowed, denied, l.Tools, l.Denied)
			}
		})
	}
}

func TestUnreadable(t *testing.T) {
	want := []string{"~/.ssh", "~/.aws", "~/.config/gh", "~/.gnupg", "~/.docker"}
	if got := Unreadable(); !slices.Equal(got, want) {
		t.Fatalf("Unreadable = %q, want %q", got, want)
	}
}

func between(args []string, from, to string) []string {
	i, j := slices.Index(args, from), slices.Index(args, to)
	if i < 0 || j < i {
		return nil
	}
	return args[i+1 : j]
}
