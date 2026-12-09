package setup

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/config"
)

type fakeProjectRepos struct {
	roots   map[string]string
	remotes map[string]string
}

func (r fakeProjectRepos) Root(_ context.Context, dir string) (string, error) {
	root, ok := r.roots[dir]
	if !ok {
		return "", errors.New("not a git repository")
	}
	return root, nil
}

func (r fakeProjectRepos) Remote(_ context.Context, root string) (string, error) {
	return r.remotes[root], nil
}

type fakeCompose map[string]config.ComposeFile

func (c fakeCompose) Read(_ context.Context, path, _ string) (config.ComposeFile, error) {
	f, ok := c[path]
	if !ok {
		return config.ComposeFile{}, errors.New("no such file")
	}
	return f, nil
}

type rwFiles map[string][]byte

func (f rwFiles) ReadFile(path string) ([]byte, error) {
	data, ok := f[path]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return data, nil
}

func (f rwFiles) WriteFile(path string, data []byte) error {
	f[path] = data
	return nil
}

type fakeLists struct {
	lists  map[string][]byte
	checks map[string][]byte
}

func (l fakeLists) SaveList(name string, data []byte) error { l.lists[name] = data; return nil }

func (l fakeLists) LoadList(name string) ([]byte, error) {
	data, ok := l.lists[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return data, nil
}

func (l fakeLists) ListNames() ([]string, error) {
	var names []string
	for n := range l.lists {
		names = append(names, n)
	}
	slices.Sort(names)
	return names, nil
}

func (l fakeLists) ListPath(name string) string { return "/data/stacks/" + name + ".json" }

func (l fakeLists) SaveListCheck(name string, data []byte) error { l.checks[name] = data; return nil }

func (l fakeLists) LoadListCheck(name string) ([]byte, error) {
	data, ok := l.checks[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return data, nil
}

type projectFixedClock struct{}

func (projectFixedClock) Now() time.Time { return time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC) }

const goodList = `{
  "name": "community",
  "repos": {"channel-api": "/src/channel-api", "web": "/src/web"},
  "services": {
    "mysql": {"from": "channel-api/docker-compose.yml"},
    "kafka": {"from": "channel-api/docker-compose.yml"},
    "api": {"app": "channel-api", "uses": ["mysql", "kafka"]}
  }
}`

func newLists() (Lists, rwFiles, fakeLists) {
	files := rwFiles{
		"/src/channel-api/docker-compose.yml": []byte("services: {}"),
		"/src/web/.redpact/settings.json":     []byte(`{"tests": {"e2e": {"mode": "in-process", "command": "npx playwright test", "uses": ["api"]}, "unit": {"mode": "in-process", "command": "npm test"}}}`),
	}
	store := fakeLists{lists: map[string][]byte{}, checks: map[string][]byte{}}
	return Lists{
		Repos: fakeProjectRepos{
			roots:   map[string]string{"/src/channel-api": "/src/channel-api", "/src/web": "/src/web", "/src/web/app": "/src/web"},
			remotes: map[string]string{"/src/channel-api": "https://example.com/team/channel-api.git", "/src/web": "https://example.com/team/web.git"},
		},
		Files: files,
		Compose: fakeCompose{"/src/channel-api/docker-compose.yml": {Services: map[string]config.ComposeService{
			"mysql": {Image: "mysql:8.4", Ports: []int{3306}},
			"kafka": {Image: "apache/kafka:4.1", Ports: []int{9092}},
		}}},
		Store: store,
		Clock: projectFixedClock{},
	}, files, store
}

func TestProjectScan(t *testing.T) {
	l, _, _ := newLists()
	res, err := l.Scan(context.Background(), []string{"/src/channel-api", "/src/web/app"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range res.Candidates {
		got = append(got, c.Name+" "+c.From)
	}
	if want := []string{"kafka channel-api/docker-compose.yml", "mysql channel-api/docker-compose.yml"}; !slices.Equal(got, want) {
		t.Fatalf("candidates = %q, want %q", got, want)
	}
	if len(res.Repos) != 2 || res.Repos[1].Name != "web" || res.Repos[1].Root != "/src/web" {
		t.Fatalf("repos = %+v", res.Repos)
	}
	draft, err := config.ParseServiceList(res.Draft)
	if err != nil {
		t.Fatalf("the draft does not parse: %v\n%s", err, res.Draft)
	}
	if draft.Repos["channel-api"] != "/src/channel-api" || draft.Services["mysql"].Kind != config.ServiceKindCompose {
		t.Fatalf("draft = %+v", draft)
	}
	// Schemas have no public address; `redpact schema stack` prints it.
	if strings.Contains(string(res.Draft), "$schema") {
		t.Fatalf("the draft names a schema:\n%s", res.Draft)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], `"api"`) {
		t.Fatalf("warnings = %q, want one about api", res.Warnings)
	}
}

func TestScanLeavesUnusableServicesOutOfTheDraft(t *testing.T) {
	l, _, _ := newLists()
	c := l.Compose.(fakeCompose)
	c["/src/channel-api/docker-compose.yml"].Services["api"] = config.ComposeService{Build: true}
	res, err := l.Scan(context.Background(), []string{"/src/channel-api", "/src/web"})
	if err != nil {
		t.Fatal(err)
	}
	draft, err := config.ParseServiceList(res.Draft)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := draft.Services["api"]; ok {
		t.Fatalf("the draft keeps a service that builds its image: %s", res.Draft)
	}
	all := strings.Join(res.Warnings, "\n")
	if !strings.Contains(all, "api in channel-api/docker-compose.yml is left out") || !strings.Contains(all, `uses "api", which no Compose file defines`) {
		t.Fatalf("warnings = %q", res.Warnings)
	}
}

func TestCheckPasses(t *testing.T) {
	l, _, store := newLists()
	res, err := l.Check(context.Background(), []byte(goodList))
	if err != nil {
		t.Fatal(err)
	}
	if res.State != ListPassed {
		t.Fatalf("state = %s, problems = %+v %+v", res.State, res.Services, res.Tests)
	}
	if len(res.Tests) != 1 || res.Tests[0].Repo != "web" || res.Tests[0].Test != "e2e" ||
		!slices.Equal(res.Tests[0].Services, []string{"api named", "mysql used by api", "kafka used by api"}) {
		t.Fatalf("tests = %+v", res.Tests)
	}
	if _, ok := store.checks["community"]; !ok {
		t.Fatal("the check was not recorded")
	}
}

func TestCheckFindsProblems(t *testing.T) {
	tests := []struct {
		name   string
		list   string
		change func(l *Lists, store fakeLists)
		want   string
	}{
		{
			name: "repository is not a git root",
			list: strings.Replace(goodList, `"/src/web"`, `"/src/missing"`, 1),
			want: "not a git repository",
		},
		{
			name: "location is not a path",
			list: strings.Replace(goodList, `"/src/web"`, `"https://example.com/web.git"`, 1),
			want: "path on this machine",
		},
		{
			name: "service missing from the Compose file",
			list: strings.Replace(goodList, `"kafka": {"from": "channel-api/docker-compose.yml"}`, `"kafka": {"from": "channel-api/docker-compose.yml", "service": "broker"}`, 1),
			want: `no service "broker"`,
		},
		{
			name: "unset variable",
			list: goodList,
			change: func(l *Lists, _ fakeLists) {
				c := l.Compose.(fakeCompose)
				f := c["/src/channel-api/docker-compose.yml"]
				f.Warnings = []string{`The "DB_PASSWORD" variable is not set.`}
				c["/src/channel-api/docker-compose.yml"] = f
			},
			want: "DB_PASSWORD",
		},
		{
			name: "unusable Compose service",
			list: goodList,
			change: func(l *Lists, _ fakeLists) {
				c := l.Compose.(fakeCompose)
				c["/src/channel-api/docker-compose.yml"].Services["mysql"] = config.ComposeService{Build: true}
			},
			want: "build",
		},
		{
			name: "test uses a name the list lacks",
			list: strings.Replace(goodList, `"api": {"app": "channel-api", "uses": ["mysql", "kafka"]}`, `"backend": {"app": "channel-api"}`, 1),
			want: `unknown service "api"`,
		},
		{
			name: "repository already in another project",
			list: goodList,
			change: func(_ *Lists, store fakeLists) {
				store.lists["other"] = []byte(`{"name": "other", "repos": {"web": "/src/web"}, "services": {"x": {"provider": "container", "image": "a"}}}`)
			},
			want: `already in project "other"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, _, store := newLists()
			if tt.change != nil {
				tt.change(&l, store)
			}
			res, err := l.Check(context.Background(), []byte(tt.list))
			if err != nil {
				t.Fatal(err)
			}
			if res.State != ListBroken {
				t.Fatalf("state = %s, want broken", res.State)
			}
			if all := strings.Join(res.Problems(), "\n"); !strings.Contains(all, tt.want) {
				t.Fatalf("problems:\n%s\nwant one mentioning %q", all, tt.want)
			}
		})
	}
}

func TestCheckRejectsAnInvalidList(t *testing.T) {
	l, _, _ := newLists()
	_, err := l.Check(context.Background(), []byte(`{"name": "x"}`))
	var perr *ProjectError
	if !errors.As(err, &perr) || perr.Code != ListInvalid {
		t.Fatalf("err = %v, want %s", err, ListInvalid)
	}
}

func TestProjectApply(t *testing.T) {
	ctx := context.Background()
	l, _, store := newLists()
	if _, err := l.Apply(ctx, []byte(goodList), false); codeOf(err) != ProjectNotChecked {
		t.Fatalf("apply before check: %v", err)
	}
	if _, err := l.Check(ctx, []byte(goodList)); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Apply(ctx, []byte(goodList+" "), false); codeOf(err) != ProjectNotChecked {
		t.Fatalf("apply of other content: %v", err)
	}
	res, err := l.Apply(ctx, []byte(goodList), false)
	if err != nil || res.Action != ProjectCreated || res.Path != "/data/stacks/community.json" || string(store.lists["community"]) != goodList {
		t.Fatalf("apply = %+v, %v", res, err)
	}
	if _, err := l.Apply(ctx, []byte(goodList), false); codeOf(err) != ListExists {
		t.Fatalf("second apply: %v", err)
	}
	if res, err := l.Apply(ctx, []byte(goodList), true); err != nil || res.Action != ProjectReplaced {
		t.Fatalf("apply with replace = %+v, %v", res, err)
	}

	broken := strings.Replace(goodList, `"/src/web"`, `"/src/missing"`, 1)
	if _, err := l.Check(ctx, []byte(broken)); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Apply(ctx, []byte(broken), true); codeOf(err) != ProjectCheckFailed {
		t.Fatalf("apply of a broken check: %v", err)
	}
}

func TestSave(t *testing.T) {
	ctx := context.Background()
	l, files, store := newLists()
	if _, err := l.Save(ctx, "community", "/src/web", false); codeOf(err) != NoList {
		t.Fatalf("save without a list: %v", err)
	}
	// A list kept from an older draft carries the address it named.
	store.lists["community"] = []byte(strings.Replace(goodList, "{", `{"$schema": "https://example.com/stack.schema.json",`, 1))
	if _, err := l.Save(ctx, "community", "/src/elsewhere", false); codeOf(err) != ProjectNoWorktree {
		t.Fatalf("save outside a repository: %v", err)
	}
	l.Repos.(fakeProjectRepos).roots["/src/other"] = "/src/other"
	if _, err := l.Save(ctx, "community", "/src/other", false); codeOf(err) != NotMember {
		t.Fatalf("save into a repository outside the project: %v", err)
	}

	res, err := l.Save(ctx, "community", "/src/web/app", false)
	if err != nil || res.Path != "/src/web/.redpact/stack.json" || res.Action != ProjectCreated {
		t.Fatalf("save = %+v, %v", res, err)
	}
	saved, err := config.ParseServiceList(files[res.Path])
	if err != nil {
		t.Fatalf("saved list does not parse: %v\n%s", err, files[res.Path])
	}
	if saved.Repos["web"] != "https://example.com/team/web.git" || saved.Services["api"].Kind != config.ServiceKindApp {
		t.Fatalf("saved = %+v", saved)
	}
	var raw map[string]any
	_ = json.Unmarshal(files[res.Path], &raw)
	if _, ok := raw["$schema"]; ok {
		t.Errorf("the saved list names a schema: %s", files[res.Path])
	}
	if _, err := l.Save(ctx, "community", "/src/web", false); codeOf(err) != StackExists {
		t.Fatalf("second save: %v", err)
	}

	delete(l.Repos.(fakeProjectRepos).remotes, "/src/channel-api")
	_, err = l.Save(ctx, "community", "/src/web", true)
	if codeOf(err) != NoRemote || !strings.Contains(err.Error(), "channel-api") {
		t.Fatalf("save without a remote: %v", err)
	}
}

func codeOf(err error) ProjectCode {
	var perr *ProjectError
	if errors.As(err, &perr) {
		return perr.Code
	}
	return ""
}

// A service's detail names what it runs, one word apart.
func TestCheckDetailOfInlineServices(t *testing.T) {
	tests := []struct {
		name, service, want string
	}{
		{name: "container", service: `{"provider": "container", "image": "redis:8"}`, want: "container redis:8"},
		{name: "container with a command", service: `{"provider": "container", "image": "opensearch:3.3.2", "command": "opensearch -Ediscovery.type=single-node"}`, want: "container opensearch:3.3.2 opensearch -Ediscovery.type=single-node"},
		{name: "process", service: `{"provider": "process", "command": "./mock-llm"}`, want: "process ./mock-llm"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, _, _ := newLists()
			list := `{"name": "community", "repos": {"web": "/src/web"}, "services": {"svc": ` + tt.service + `}}`
			res, err := l.Check(context.Background(), []byte(list))
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Services) != 1 || res.Services[0].Detail != tt.want {
				t.Fatalf("services = %+v, want detail %q", res.Services, tt.want)
			}
		})
	}
}
