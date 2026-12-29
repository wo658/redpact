package runner

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/config"
)

func TestConditions(t *testing.T) {
	ctx := context.Background()
	base := func() (Tester, config.Def, []string) {
		def := config.Def{Name: "e2e", Command: "x", Uses: []string{"mysql"},
			Env: config.Env{Passthrough: []string{"CI", "STAGE"}, Set: map[string]string{"A": "1"}}}
		s := Tester{Key: func() []byte { return []byte("k") }, Locals: &fakeLocals{values: map[string]string{"TOKEN": "secret"}}, Services: &fakeServices{described: "mysql:8"}}
		return s, def, []string{"CI=true", "STAGE=dev", "PATH=/bin"}
	}
	s, def, env := base()
	want := s.Conditions(ctx, root, def, false, env)
	if len(want) != 64 || strings.Contains(want, "secret") {
		t.Fatalf("Conditions = %q, want a digest", want)
	}
	tests := []struct {
		name   string
		change func(s *Tester, def *config.Def, env *[]string)
		same   bool
	}{
		{name: "nothing", change: func(*Tester, *config.Def, *[]string) {}, same: true},
		{name: "a variable the test does not take", change: func(_ *Tester, _ *config.Def, env *[]string) { *env = append(*env, "TERM=x") }, same: true},
		{name: "the order of the caller's variables", change: func(_ *Tester, _ *config.Def, env *[]string) { *env = []string{"PATH=/bin", "STAGE=dev", "CI=true"} }, same: true},
		{name: "how long it may take", change: func(_ *Tester, def *config.Def, _ *[]string) { def.Timeout = 5 }, same: true},
		{name: "the tools on the host", change: func(_ *Tester, _ *config.Def, env *[]string) { (*env)[2] = "PATH=/node22/bin" }},
		{name: "a passed variable", change: func(_ *Tester, _ *config.Def, env *[]string) { (*env)[0] = "CI=false" }},
		{name: "a set variable", change: func(_ *Tester, def *config.Def, _ *[]string) { def.Env.Set = map[string]string{"A": "2"} }},
		{name: "the services it uses", change: func(_ *Tester, def *config.Def, _ *[]string) { def.Uses = []string{"redis"} }},
		{name: "what a service is", change: func(s *Tester, _ *config.Def, _ *[]string) { s.Services = &fakeServices{described: "mysql:9"} }},
		{name: "a local value", change: func(s *Tester, _ *config.Def, _ *[]string) {
			s.Locals = &fakeLocals{values: map[string]string{"TOKEN": "other"}}
		}},
		{name: "the key", change: func(s *Tester, _ *config.Def, _ *[]string) { s.Key = func() []byte { return []byte("k2") } }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, def, env := base()
			tt.change(&s, &def, &env)
			if got := s.Conditions(ctx, root, def, false, env); (got == want) != tt.same {
				t.Fatalf("same conditions: %v, want %v", got == want, tt.same)
			}
		})
	}
}

// A container brings its own tools, so the caller's do not reach the test.
func TestConditionsInAContainerLeaveOutTheHostsTools(t *testing.T) {
	def := config.Def{Name: "u", Command: "x", Env: config.Env{Passthrough: []string{"CI"}}}
	digest := func(env ...string) string { return Tester{}.Conditions(context.Background(), root, def, true, env) }
	if digest("PATH=/a", "CI=1") != digest("PATH=/b", "CI=1") {
		t.Fatal("the host's PATH counts in a container")
	}
	if digest("CI=1") == digest("CI=2") {
		t.Fatal("a passed variable does not count in a container")
	}
}

// Another image is another place to run in, which only a run that has one
// can tell.
func TestRunInRecordsTheWorkspaceInItsConditions(t *testing.T) {
	seen := map[string]string{}
	for name, ws := range map[string]*config.Workspace{"host": nil, "node:22": {Image: "node:22"}, "node:24": {Image: "node:24"}, "idle": {Image: "node:24", Idle: 5}} {
		s := Tester{Executor: &svcExecutor{}}
		runs := s.RunIn(context.Background(), root, []config.Def{{Name: "u", Command: "x"}}, ws, []string{}, nil, &fakeObserver{})
		seen[name] = runs[0].Conditions
	}
	if seen["host"] == "" || seen["host"] == seen["node:22"] || seen["node:22"] == seen["node:24"] || seen["idle"] != seen["node:24"] {
		t.Fatalf("conditions = %v, want one per place, whatever its idle time", seen)
	}
}

func TestServicesDescribe(t *testing.T) {
	const ownApp, apiFile = "/wt/web/.redpact/settings.json", "/src/channel-api/.redpact/settings.json"
	edit := func(path, from, to string) func(*fixture) {
		return func(f *fixture) { f.files.m[path] = strings.Replace(f.files.m[path], from, to, 1) }
	}
	tests := []struct {
		name   string
		root   string
		uses   string
		before func(f *fixture)
		change func(f *fixture)
		same   bool
	}{
		{name: "nothing", root: "/wt/web", uses: "web", change: func(*fixture) {}, same: true},
		{name: "another commit checked out for an app", root: "/wt/web", uses: "api", same: true, change: func(f *fixture) {
			f.files.m["/apps/community/channel-api/abc123/.redpact/settings.json"] = `{}`
		}},
		{name: "the project's definition", root: "/wt/ca", uses: "mysql", change: func(f *fixture) {
			f.svc.Lists = fakeLists{"community": strings.Replace(list, `"MYSQL_DATABASE": "test"`, `"MYSQL_DATABASE": "other"`, 1)}
		}},
		{name: "how the repository's own app starts", root: "/wt/web", uses: "web", change: edit(ownApp, "npm start", "npm run dev")},
		{name: "its own app's tests only", root: "/wt/web", uses: "web", same: true, change: edit(ownApp, `"command": "x"`, `"command": "y"`)},
		{name: "another repository's settings kept out of Git", root: "/wt/web", uses: "api", change: edit(apiFile, "./api", "./api -v")},
		{name: "the commit of another repository's app", root: "/wt/web", uses: "api", change: func(f *fixture) {
			f.svc.Git = fakeServicesGit{base: "def456"}
		}},
		{name: "an app behind the app", root: "/wt/web", uses: "web", change: func(f *fixture) {
			f.svc.Git = fakeServicesGit{base: "def456"}
		}},
		{name: "another repository's settings when its commit has them", root: "/wt/web", uses: "api", same: true, change: edit(apiFile, "./api", "./api -v"),
			before: func(f *fixture) { f.svc.Git = fakeServicesGit{base: "abc123", seed: "tracked"} }},
		{name: "what Compose resolves, such as an env_file", root: "/wt/ca", uses: "mysql", change: func(f *fixture) {
			f.svc.Compose = composeOf(config.ComposeService{Image: "mysql:8.4", Env: map[string]string{"PASSWORD": "x"}})
		}},
		{name: "files another repository's service mounts", root: "/wt/web", uses: "mysql", change: func(f *fixture) {
			f.svc.Git = fakeServicesGit{base: "abc123", tree: "edited"}
		}},
		{name: "another repository's files no service mounts", root: "/wt/web", uses: "mysql", same: true,
			before: func(f *fixture) { f.svc.Compose = composeOf(config.ComposeService{Image: "mysql:8.4"}) },
			change: func(f *fixture) { f.svc.Git = fakeServicesGit{base: "abc123", tree: "edited"} }},
		{name: "a snapshot's prepare script", root: "/wt/web", uses: "mysql", change: edit("/src/channel-api/seed.sh", "1", "2"), before: func(f *fixture) {
			f.svc.Lists = fakeLists{"community": strings.Replace(list, `"mysql": {`, `"mysql": {"snapshot": {"volume": "/var/lib/mysql", "prepare": "seed.sh"}, `, 1)}
			f.svc.Compose = composeOf(config.ComposeService{Image: "mysql:8.4"})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			f.files.m[apiFile] = apiSettings
			f.files.m["/src/channel-api/seed.sh"] = "echo 1"
			if tt.before != nil {
				tt.before(&f)
			}
			before, err := f.svc.Describe(context.Background(), tt.root, []string{tt.uses})
			if err != nil || before == "" {
				t.Fatalf("Describe = %q, %v", before, err)
			}
			tt.change(&f)
			after, err := f.svc.Describe(context.Background(), tt.root, []string{tt.uses})
			if err != nil {
				t.Fatal(err)
			}
			if (before == after) != tt.same {
				t.Fatalf("described the same: %v, want %v\n%s\n%s", before == after, tt.same, before, after)
			}
		})
	}
	if _, err := newFixture().svc.Describe(context.Background(), "/wt/other", []string{"mysql"}); err == nil {
		t.Fatal("want an error for a repository in no project")
	}
}

// The same code in two worktrees starts the same services.
func TestServicesDescribeIsTheSameInEveryWorktree(t *testing.T) {
	f := newFixture()
	a, err := f.svc.Describe(context.Background(), "/wt/ca", []string{"mysql"})
	if err != nil {
		t.Fatal(err)
	}
	if b, err := f.svc.Describe(context.Background(), "/wt/ca2", []string{"mysql"}); err != nil || a != b {
		t.Fatalf("described %s and %s, %v; want the same", a, b, err)
	}
}

// composeOf is a Compose file whose mysql service is svc.
type composeOf config.ComposeService

func (c composeOf) Read(context.Context, string, string) (config.ComposeFile, error) {
	return config.ComposeFile{Services: map[string]config.ComposeService{"mysql": config.ComposeService(c)}}, nil
}

func TestSettingsDigest(t *testing.T) {
	own, local := []byte(`{"tests": {"a": {"command": "x"}}}`), []byte(`{"tests": {"b": {"command": "y"}}}`)
	digest := func(data []byte) string {
		d, err := config.TestsDigest(data)
		if err != nil || d == "" {
			t.Fatalf("TestsDigest = %q, %v", d, err)
		}
		return d
	}
	files := fakeFiles{"/main/" + config.SettingsFile: local}
	if got, err := SettingsDigest(files, "/wt", "/main"); err != nil || got != digest(local) {
		t.Fatalf("digest = %q, %v; want the main worktree's", got, err)
	}
	files["/wt/"+config.SettingsFile] = own
	if got, err := SettingsDigest(files, "/wt", "/main"); err != nil || got != digest(own) {
		t.Fatalf("digest = %q, %v; want the worktree's own", got, err)
	}
	if _, err := SettingsDigest(fakeFiles{}, "/wt", "/main"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v, want not found", err)
	}
}
