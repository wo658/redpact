package setup

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/checkout"
)

const (
	codexUser = "/home/me/.codex/config.toml"
	codexShop = "/src/shop/.agents/skills/redpact/SKILL.md"
	userSkill = "/home/me/.claude/skills/redpact/SKILL.md"
	shopSkill = "/src/shop/.claude/settings.json"
	webSkill  = "/src/web/.claude/settings.json"
	userClaud = "/home/me/.claude/settings.json"
)

var commerce = checkout.Project{ID: "commerce", Name: "Commerce", Repos: []checkout.ProjectRepo{
	{ID: "r-shop", Name: "shop", Path: "/src/shop"},
	{ID: "r-web", Name: "web", Path: "/src/web"},
	{ID: "r-gone", Name: "gone", Path: "/src/gone"},
}}

func TestCatalogList(t *testing.T) {
	const (
		claudeUserCmd = "claude plugin install redpact --marketplace wo658/redpact --scope user"
		claudeRepoCmd = "claude plugin install redpact --marketplace wo658/redpact --scope project"
		codexUserCmd  = "codex plugin marketplace add wo658/redpact && codex plugin add redpact@redpact"
		codexRepoCmd  = "npx skills add wo658/redpact --skill redpact -a codex"
	)
	codexUserPlace := Place{Scope: ScopeUser, Path: codexUser, State: ConnectorStateNotInstalled, Install: codexUserCmd}
	tests := []struct {
		name     string
		project  string
		existing map[string]string
		want     []Group
		wantCode ConnectorCode
	}{
		{
			name:    "every target of a project",
			project: "commerce",
			existing: map[string]string{
				codexShop: "Run `redpact guide`.\n",
				userSkill: "Run `redpact guide`.\n",
			},
			want: []Group{
				{Target: TargetClaude, Places: []Place{
					{Scope: ScopeUser, Path: userSkill, State: ConnectorStateInstalled, Install: claudeUserCmd},
					{Scope: ScopeRepo, RepoID: "r-shop", RepoName: "shop", Path: shopSkill, State: ConnectorStateNotInstalled, Install: claudeRepoCmd},
					{Scope: ScopeRepo, RepoID: "r-web", RepoName: "web", Path: webSkill, State: ConnectorStateNotInstalled, Install: claudeRepoCmd},
					{Scope: ScopeRepo, RepoID: "r-gone", RepoName: "gone", State: ConnectorStateNoWorktree, Install: claudeRepoCmd},
				}},
				{Target: TargetCodex, Places: []Place{
					codexUserPlace,
					{Scope: ScopeRepo, RepoID: "r-shop", RepoName: "shop", Path: codexShop, State: ConnectorStateInstalled, Install: codexRepoCmd},
					{Scope: ScopeRepo, RepoID: "r-web", RepoName: "web", Path: "/src/web/.agents/skills/redpact/SKILL.md", State: ConnectorStateNotInstalled, Install: codexRepoCmd},
					{Scope: ScopeRepo, RepoID: "r-gone", RepoName: "gone", State: ConnectorStateNoWorktree, Install: codexRepoCmd},
				}},
			},
		},
		{
			name: "no project lists the user scope only",
			want: []Group{
				{Target: TargetClaude, Places: []Place{{Scope: ScopeUser, Path: userClaud, State: ConnectorStateNotInstalled, Install: claudeUserCmd}}},
				{Target: TargetCodex, Places: []Place{codexUserPlace}},
			},
		},
		{name: "unknown project", project: "nope", wantCode: NotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newCatalog(tt.existing)
			got, err := c.List(context.Background(), tt.project)
			if tt.wantCode != "" {
				var cerr *ConnectorError
				if !errors.As(err, &cerr) || cerr.Code != tt.wantCode {
					t.Fatalf("err = %v, want code %s", err, tt.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatalf("err = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("groups =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

func newCatalog(existing map[string]string) Catalog {
	files := fakeConnectorFiles{}
	for path, data := range existing {
		files[path] = []byte(data)
	}
	c := Catalog{
		Service:  ConnectorService{Worktree: folderWorktree{missing: "/src/gone"}, Files: files},
		Projects: fakeProjects{commerce},
		Home:     "/home/me",
	}
	return c
}

// folderWorktree treats every folder as its own worktree root, except one.
type folderWorktree struct{ missing string }

func (w folderWorktree) Root(_ context.Context, dir string) (string, error) {
	if dir == w.missing {
		return "", errors.New("no such folder")
	}
	return dir, nil
}

type fakeProjects []checkout.Project

func (f fakeProjects) Projects(context.Context) ([]checkout.Project, error) { return f, nil }
