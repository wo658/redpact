package setup

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/checkout"
)

const (
	codexUser = "/home/me/.agents/skills/redpact/SKILL.md"
	codexShop = "/src/shop/.agents/skills/redpact/SKILL.md"
	userSkill = "/home/me/.claude/skills/redpact/SKILL.md"
	shopSkill = "/src/shop/.claude/skills/redpact/SKILL.md"
	webSkill  = "/src/web/.claude/skills/redpact/SKILL.md"
)

var commerce = checkout.Project{ID: "commerce", Name: "Commerce", Repos: []checkout.ProjectRepo{
	{ID: "r-shop", Name: "shop", Path: "/src/shop"},
	{ID: "r-web", Name: "web", Path: "/src/web"},
	{ID: "r-gone", Name: "gone", Path: "/src/gone"},
}}

func TestCatalogList(t *testing.T) {
	codexUserPlace := Place{Scope: User, Path: codexUser, State: NotInstalled}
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
				codexShop: content,
				userSkill: content,
				shopSkill: "old\n" + Marker + " -->\n",
				webSkill:  "my own skill\n",
			},
			want: []Group{
				{Target: Claude, Places: []Place{
					{Scope: User, Path: userSkill, State: Installed},
					{Scope: Repo, RepoID: "r-shop", RepoName: "shop", Path: shopSkill, State: UpdateAvailable},
					{Scope: Repo, RepoID: "r-web", RepoName: "web", Path: webSkill, State: Foreign},
					{Scope: Repo, RepoID: "r-gone", RepoName: "gone", State: Missing},
				}},
				{Target: Codex, Places: []Place{
					codexUserPlace,
					{Scope: Repo, RepoID: "r-shop", RepoName: "shop", Path: codexShop, State: Installed},
					{Scope: Repo, RepoID: "r-web", RepoName: "web", Path: "/src/web/.agents/skills/redpact/SKILL.md", State: NotInstalled},
					{Scope: Repo, RepoID: "r-gone", RepoName: "gone", State: Missing},
				}},
			},
		},
		{
			name: "no project lists the user scope only",
			want: []Group{
				{Target: Claude, Places: []Place{{Scope: User, Path: userSkill, State: NotInstalled}}},
				{Target: Codex, Places: []Place{codexUserPlace}},
			},
		},
		{name: "unknown project", project: "nope", wantCode: NotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, files := newCatalog(tt.existing)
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
			if len(files) != len(tt.existing) {
				t.Fatalf("files = %v, want nothing written", files)
			}
		})
	}
}

func TestCatalogInstall(t *testing.T) {
	tests := []struct {
		name       string
		req        InstallRequest
		existing   map[string]string
		wantPath   string
		wantAction ConnectorAction
		wantCode   ConnectorCode
		wantFile   string
	}{
		{name: "user scope", req: InstallRequest{Target: Claude, Scope: User}, wantPath: userSkill, wantAction: ConnectorCreated, wantFile: content},
		{name: "a project's repository", req: InstallRequest{Target: Claude, Scope: Repo, Repo: "r-shop"}, existing: map[string]string{shopSkill: "old\n" + Marker + " -->\n"}, wantPath: shopSkill, wantAction: Updated, wantFile: content},
		{name: "already there", req: InstallRequest{Target: Claude, Scope: User}, existing: map[string]string{userSkill: content}, wantPath: userSkill, wantAction: Unchanged, wantFile: content},
		{name: "never overwrites a foreign file", req: InstallRequest{Target: Claude, Scope: Repo, Repo: "r-web"}, existing: map[string]string{webSkill: "my own skill\n"}, wantPath: webSkill, wantCode: Conflict, wantFile: "my own skill\n"},
		{name: "repository folder gone", req: InstallRequest{Target: Claude, Scope: Repo, Repo: "r-gone"}, wantCode: ConnectorNoWorktree},
		{name: "unknown repository", req: InstallRequest{Target: Claude, Scope: Repo, Repo: "nope"}, wantCode: NotFound},
		{name: "repo scope without a repository", req: InstallRequest{Target: Claude, Scope: Repo}, wantCode: Invalid},
		{name: "user scope with a repository", req: InstallRequest{Target: Claude, Scope: User, Repo: "r-shop"}, wantCode: Invalid},
		{name: "codex user", req: InstallRequest{Target: Codex, Scope: User}, wantPath: codexUser, wantAction: ConnectorCreated, wantFile: content},
		{name: "codex repository", req: InstallRequest{Target: Codex, Scope: Repo, Repo: "r-shop"}, wantPath: codexShop, wantAction: ConnectorCreated, wantFile: content},
		{name: "unknown target", req: InstallRequest{Target: "unknown", Scope: User}, wantCode: ConnectorNotSupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, files := newCatalog(tt.existing)
			got, err := c.Install(context.Background(), tt.req)
			if tt.wantCode != "" {
				var cerr *ConnectorError
				if !errors.As(err, &cerr) || cerr.Code != tt.wantCode {
					t.Fatalf("err = %v, want code %s", err, tt.wantCode)
				}
			} else if err != nil {
				t.Fatalf("err = %v", err)
			} else if got.Path != tt.wantPath || got.Action != tt.wantAction {
				t.Fatalf("result = %+v, want path %s and action %s", got, tt.wantPath, tt.wantAction)
			}
			if tt.wantFile != "" && string(files[tt.wantPath]) != tt.wantFile {
				t.Fatalf("file = %q, want %q", files[tt.wantPath], tt.wantFile)
			}
			if tt.wantFile == "" && len(files) != len(tt.existing) {
				t.Fatalf("files = %v, want nothing written", files)
			}
		})
	}
}

func newCatalog(existing map[string]string) (Catalog, fakeConnectorFiles) {
	files := fakeConnectorFiles{}
	for path, data := range existing {
		files[path] = []byte(data)
	}
	c := Catalog{
		Service:  ConnectorService{Worktree: folderWorktree{missing: "/src/gone"}, Files: files},
		Projects: fakeProjects{commerce},
		Home:     "/home/me",
		Content:  []byte(content),
	}
	return c, files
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
