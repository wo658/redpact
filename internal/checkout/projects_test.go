package checkout

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

const shopList = `{
  "name": "shop",
  "repos": {"api": "/r1/", "web": "/src/web"},
  "services": {
    "pg": {"provider": "container", "image": "postgres:17", "ports": [5432]},
    "llm": {"provider": "external", "variants": {"mock": {"env": {"U": "m"}}, "real": {"env": {"U": "r"}}}},
    "api": {"app": "api", "uses": ["pg", "llm=mock"]}
  }
}`

type fakeLists map[string]string

func (l fakeLists) ListNames() ([]string, error) {
	var names []string
	for n := range l {
		names = append(names, n)
	}
	slices.Sort(names)
	return names, nil
}

func (l fakeLists) LoadList(name string) ([]byte, error) {
	data, ok := l[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return []byte(data), nil
}

type fakeInstances []Instance

func (f fakeInstances) Instances(project string) []Instance {
	if project != "shop" {
		return nil
	}
	return f
}

func listedService() *Service {
	s, _ := newService()
	s.Lists = fakeLists{"shop": shopList, "broken": `{`}
	return s
}

func TestProjectsFromLists(t *testing.T) {
	s := listedService()
	ctx := context.Background()
	got, err := s.Projects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("Projects = %+v, want shop and r2", got)
	}
	shop, r2 := got[0], got[1]
	web := evidence.RepoID("/src/web")
	if shop.ID != "shop" || shop.Name != "shop" || !shop.Listed || shop.StackRepoID != "r1" || !slices.Equal(shop.RepoIDs, []string{"r1", web}) {
		t.Fatalf("shop = %+v", shop)
	}
	wantRepos := []ProjectRepo{
		{ID: "r1", Name: "api", Path: "/r1", Known: true},
		{ID: web, Name: "web", Path: "/src/web"},
	}
	if !slices.Equal(shop.Repos, wantRepos) {
		t.Fatalf("shop repos = %+v, want %+v", shop.Repos, wantRepos)
	}
	if r2.ID != "r2" || r2.Listed || !slices.Equal(r2.RepoIDs, []string{"r2"}) || !slices.Equal(r2.Repos, []ProjectRepo{{ID: "r2", Name: "r2", Path: "/r2", Known: true}}) {
		t.Fatalf("r2 = %+v", r2)
	}
	list, err := s.List(ctx)
	if err != nil || list[0].ProjectID != "shop" || list[1].ProjectID != "r2" {
		t.Fatalf("List = %+v, %v", list, err)
	}
}

func TestStackListsServicesAndInstances(t *testing.T) {
	s := listedService()
	pg := Instance{Service: "pg", CheckoutID: "c1", State: "running", Host: "127.0.0.1", Ports: map[int]int{5432: 55001}}
	s.Instances = fakeInstances{pg}
	got, err := s.Stack(context.Background(), "shop")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, svc := range got.Services {
		names = append(names, svc.Name)
	}
	if got.ProjectID != "shop" || !slices.Equal(names, []string{"api", "llm", "pg"}) {
		t.Fatalf("Stack = %+v", got)
	}
	api, llm, pgSvc := got.Services[0], got.Services[1], got.Services[2]
	// The web reaches an app's base branch app through its repository.
	if api.Kind != "app" || api.Repo != "api" || api.RepoID != "r1" || api.Source != "base" || !slices.Equal(api.Uses, []string{"pg", "llm=mock"}) {
		t.Fatalf("api = %+v", api)
	}
	if llm.Kind != "external" || !slices.Equal(llm.Variants, []string{"mock", "real"}) {
		t.Fatalf("llm = %+v", llm)
	}
	if pgSvc.Kind != "inline" || pgSvc.Provider != "container" || pgSvc.Image != "postgres:17" || len(pgSvc.Instances) != 1 || pgSvc.Instances[0].CheckoutID != "c1" {
		t.Fatalf("pg = %+v", pgSvc)
	}
	if api.Instances == nil || len(api.Instances) != 0 || api.Variants == nil {
		t.Fatalf("api lists must be empty, not null: %+v", api)
	}
}

type fakeEngine bool

func (e fakeEngine) Reachable(context.Context) bool { return bool(e) }

func TestStackTellsEachServiceHealth(t *testing.T) {
	starting := Instance{Service: "pg", CheckoutID: "c1", State: "starting"}
	tests := []struct {
		name      string
		engine    Engine
		instances fakeInstances
		want      map[string]string
	}{
		{name: "engine unknown", want: map[string]string{"api": "ready", "llm": "ready", "pg": "ready"}},
		{name: "engine up", engine: fakeEngine(true), want: map[string]string{"api": "ready", "llm": "ready", "pg": "ready"}},
		{name: "engine down", engine: fakeEngine(false), want: map[string]string{"api": "ready", "llm": "ready", "pg": "down"}},
		{name: "a copy starting", engine: fakeEngine(true), instances: fakeInstances{starting}, want: map[string]string{"api": "ready", "llm": "ready", "pg": "starting"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := listedService()
			s.Engine = tt.engine
			s.Instances = tt.instances
			got, err := s.Stack(context.Background(), "shop")
			if err != nil {
				t.Fatal(err)
			}
			states := map[string]string{}
			for _, svc := range got.Services {
				states[svc.Name] = string(svc.State)
				if (svc.State == "ready") != (svc.Detail == "") {
					t.Fatalf("%s: state %q detail %q", svc.Name, svc.State, svc.Detail)
				}
			}
			if !maps.Equal(states, tt.want) {
				t.Fatalf("states = %v, want %v", states, tt.want)
			}
		})
	}
}

func TestStackOfAnUnlistedProjectIsEmpty(t *testing.T) {
	s := listedService()
	got, err := s.Stack(context.Background(), "r2")
	if err != nil || got.ProjectID != "r2" || got.Services == nil || len(got.Services) != 0 {
		t.Fatalf("Stack(r2) = %+v, %v", got, err)
	}
	if _, err := s.Stack(context.Background(), "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Stack(nope) error = %v", err)
	}
}

type fakeRunReader map[string]evidence.Run

func (f fakeRunReader) Run(id string) (evidence.Run, error) {
	r, ok := f[id]
	if !ok {
		return evidence.Run{}, errors.New("no run")
	}
	return r, nil
}

func TestInboxGathersAProjectsWork(t *testing.T) {
	git := &fakeBoardGit{bases: map[string]string{"/r1": "main", "/r2": "main"}}
	checkouts := fakeCheckouts{
		{ID: "c1", RepoID: "r1", Repo: "/r1", Path: "/wt/c1", Branch: "feature", LastRunID: ptr("run2"), LastFullRunID: ptr("run1"),
			Verdict: &evidence.Verdict{State: evidence.StateBlocked, Reasons: []evidence.Reason{evidence.ReasonNewFailures}}},
		{ID: "c2", RepoID: "r1", Repo: "/r1", Path: "/wt/c2", Branch: "ready", Verdict: &evidence.Verdict{State: evidence.StateReady}, Report: &evidence.ReportRef{ID: "rep", State: "review"}},
		{ID: "c3", RepoID: "r2", Repo: "/r2", Path: "/wt/c3", Branch: "other"},
		{ID: "c4", RepoID: "r1", Repo: "/r1", Path: "/r1", Branch: "main"},
	}
	s := NewService(git, fakeFiles{}, checkouts)
	s.Lists = fakeLists{"shop": shopList}
	s.Runs = fakeRunReader{
		"run1": {Info: evidence.Info{ID: "run1", Status: evidence.StatusFinished}, Tests: []evidence.Test{{Name: "unit", State: evidence.TestStateNewFailure}}},
		"run2": {Info: evidence.Info{ID: "run2", Status: evidence.StatusRunning}, Tests: []evidence.Test{{Name: "unit", Status: evidence.StatusRunning}}},
	}
	got, err := s.Inbox(context.Background(), "shop")
	if err != nil {
		t.Fatal(err)
	}
	if got.ProjectID != "shop" || len(got.Rows) != 2 {
		t.Fatalf("inbox = %+v", got)
	}
	first, second := got.Rows[0], got.Rows[1]
	if first.CheckoutID != "c2" || first.Group != GroupNeedsYou || first.RepoID != "r1" || first.Repo != "api" {
		t.Fatalf("first = %+v", first)
	}
	if second.CheckoutID != "c1" || second.Group != GroupInProgress || second.Run == nil || second.Run.ID != "run2" {
		t.Fatalf("second = %+v", second)
	}
	if got.Counts[GroupNeedsYou] != 1 || got.Counts[GroupInProgress] != 1 {
		t.Fatalf("counts = %v", got.Counts)
	}
	if _, err := s.Inbox(context.Background(), "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Inbox(nope) error = %v", err)
	}
}

func ptr[T any](v T) *T { return &v }

type fakeAgents map[string]string

func (f fakeAgents) Running(checkout string) string { return f[checkout] }

func TestWorkFillsAgentState(t *testing.T) {
	s, _ := newService()
	s.Agents = fakeAgents{"c1": "a1"}
	b, err := s.Work(context.Background(), "r1")
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Items) != 1 || b.Items[0].AgentState != AgentStateWorking || b.Items[0].AgentID != "a1" {
		t.Fatalf("items = %+v", b.Items)
	}
}

// countingCheckouts counts how often the registry is listed: each list
// costs Git reads per checkout.
type countingCheckouts struct {
	fakeCheckouts
	lists int
}

func (c *countingCheckouts) List() []evidence.Checkout {
	c.lists++
	return c.fakeCheckouts.List()
}

func TestInboxListsCheckoutsOnce(t *testing.T) {
	git := &fakeBoardGit{bases: map[string]string{"/r1": "main"}}
	checkouts := &countingCheckouts{fakeCheckouts: fakeCheckouts{
		{ID: "c1", RepoID: "r1", Repo: "/r1", Path: "/wt/c1", Branch: "a"},
		{ID: "c2", RepoID: "r1", Repo: "/r1", Path: "/wt/c2", Branch: "b"},
	}}
	s := NewService(git, fakeFiles{}, checkouts)
	s.Lists = fakeLists{"shop": shopList}
	if _, err := s.Inbox(context.Background(), "shop"); err != nil {
		t.Fatal(err)
	}
	if checkouts.lists != 1 {
		t.Fatalf("listed checkouts %d times, want 1", checkouts.lists)
	}
}

func TestInboxSkipsARepositoryItCannotRead(t *testing.T) {
	git := &fakeBoardGit{bases: map[string]string{"/r1": "main"}, failLog: "/wt/c1"}
	checkouts := fakeCheckouts{
		{ID: "c1", RepoID: "r1", Repo: "/r1", Path: "/wt/c1", Branch: "a"},
		{ID: "c3", RepoID: "r3", Repo: "/src/web", Path: "/wt/c3", Branch: "b"},
	}
	git.bases["/src/web"] = "main"
	s := NewService(git, fakeFiles{}, checkouts)
	s.Lists = fakeLists{"shop": shopList}
	got, err := s.Inbox(context.Background(), "shop")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rows) != 1 || got.Rows[0].CheckoutID != "c3" || len(got.Warnings) != 1 || !strings.Contains(got.Warnings[0], "api") {
		t.Fatalf("inbox = %+v", got)
	}
}

func TestProjectsIgnoreRelativeLocationsAndRepeatedNames(t *testing.T) {
	s, git := newService()
	s.Lists = fakeLists{
		"a-shop":  shopList,
		"b-again": shopList,
		"remote":  `{"name": "remote", "repos": {"api": "git@example.com:o/api.git"}, "services": {}}`,
	}
	got, err := s.Projects(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, p := range got {
		ids = append(ids, p.ID)
	}
	if !slices.Equal(ids, []string{"shop", "remote", "r2"}) {
		t.Fatalf("projects = %v", ids)
	}
	if len(got[1].Repos) != 0 {
		t.Fatalf("a remote location became a repository: %+v", got[1])
	}
	if slices.Contains(git.resolved, "git@example.com:o/api.git") {
		t.Fatalf("git ran on a remote location: %v", git.resolved)
	}
}

// Checkouts come most recently updated first, so a merge moves its
// repository up; the projects must not move with it.
func TestProjectsKeepTheirOrderWhenACheckoutIsUpdated(t *testing.T) {
	a := evidence.Checkout{ID: "c1", RepoID: "r1", Repo: "/src/alpha", Path: "/wt/c1"}
	b := evidence.Checkout{ID: "c2", RepoID: "r2", Repo: "/src/beta", Path: "/wt/c2"}
	other := evidence.Checkout{ID: "c3", RepoID: "r3", Repo: "/work/alpha", Path: "/wt/c3"}
	for name, checkouts := range map[string]fakeCheckouts{
		"alpha updated last": {a, b, other},
		"beta updated last":  {b, other, a},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := NewService(&fakeBoardGit{}, fakeFiles{}, checkouts).Projects(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			var ids []string
			for _, p := range got {
				ids = append(ids, p.ID)
			}
			if !slices.Equal(ids, []string{"r1", "r3", "r2"}) {
				t.Fatalf("projects = %v, want them by name, then path", ids)
			}
		})
	}
}

func TestProjectOf(t *testing.T) {
	s := listedService()
	if got := s.ProjectOf(context.Background(), "/r1"); got != "shop" {
		t.Fatalf("ProjectOf(/r1) = %q", got)
	}
	if got := s.ProjectOf(context.Background(), "/r2"); got != "" {
		t.Fatalf("ProjectOf(/r2) = %q", got)
	}
}

// One checkout git cannot read, such as one whose folder was deleted,
// is left off the board with a warning naming it; the others stay.
func TestWorkSkipsACheckoutItCannotRead(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail func(g *fakeBoardGit, path string)
		err  string
	}{
		{"log", func(g *fakeBoardGit, p string) { g.failLog = p }, "git log failed"},
		{"working changes", func(g *fakeBoardGit, p string) { g.failWorking = p }, "git status failed"},
		{"branch files", func(g *fakeBoardGit, p string) { g.failFiles = p }, "git diff failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			git := &fakeBoardGit{bases: map[string]string{"/r1": "main"}}
			tc.fail(git, "/wt/gone")
			checkouts := fakeCheckouts{
				{ID: "gone", RepoID: "r1", Repo: "/r1", Path: "/wt/gone", Branch: "deleted"},
				{ID: "ok", RepoID: "r1", Repo: "/r1", Path: "/wt/ok", Branch: "feature"},
			}
			s := NewService(git, fakeFiles{}, checkouts)
			s.Lists = fakeLists{"shop": shopList}

			b, err := s.Work(context.Background(), "r1")
			if err != nil {
				t.Fatalf("Work error = %v, want the board without the checkout", err)
			}
			if len(b.Items) != 1 || b.Items[0].CheckoutID != "ok" {
				t.Fatalf("board items = %+v, want only the healthy checkout", b.Items)
			}
			if len(b.Warnings) != 1 || !strings.Contains(b.Warnings[0], "/wt/gone") || !strings.Contains(b.Warnings[0], tc.err) {
				t.Fatalf("board warnings = %q, want one naming /wt/gone and %q", b.Warnings, tc.err)
			}

			in, err := s.Inbox(context.Background(), "shop")
			if err != nil {
				t.Fatal(err)
			}
			if len(in.Rows) != 1 || in.Rows[0].CheckoutID != "ok" {
				t.Fatalf("inbox rows = %+v, want only the healthy checkout", in.Rows)
			}
			if len(in.Warnings) != 1 || !strings.Contains(in.Warnings[0], "api") || !strings.Contains(in.Warnings[0], "/wt/gone") || !strings.Contains(in.Warnings[0], tc.err) {
				t.Fatalf("inbox warnings = %q, want one naming the repository, /wt/gone and %q", in.Warnings, tc.err)
			}
		})
	}
}

// A board every checkout of which reads well says so with no warnings, as
// an empty list rather than null.
func TestWorkHasNoWarningsWhenAllRead(t *testing.T) {
	s, _ := newService()
	b, err := s.Work(context.Background(), "r1")
	if err != nil {
		t.Fatal(err)
	}
	if b.Warnings == nil || len(b.Warnings) != 0 {
		t.Fatalf("warnings = %#v, want an empty list", b.Warnings)
	}
}

// A branch's own commits that reached the base are merged whoever merged
// them, so the board says so from git alone, with no report or delivery.
func TestWorkSeesBranchesMergedByGit(t *testing.T) {
	tests := []struct {
		name       string
		ahead      *int
		start, tip string
		want       bool
	}{
		{name: "its commits are on the base", ahead: ptr(0), start: "s1", tip: "t1", want: true},
		{name: "it has commits the base lacks", ahead: ptr(2), start: "s1", tip: "t1", want: false},
		{name: "nothing since it was made", ahead: ptr(0), start: "s1", tip: "s1", want: false},
		{name: "where it was made is not known", ahead: ptr(0), start: "", tip: "t1", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			git := &fakeBoardGit{bases: map[string]string{"/r1": "main"}, starts: map[string][2]string{"/wt/c1": {tt.start, tt.tip}}}
			checkouts := fakeCheckouts{{ID: "c1", RepoID: "r1", Repo: "/r1", Path: "/wt/c1", Branch: "feature", Ahead: tt.ahead}}
			b, err := NewService(git, fakeFiles{}, checkouts).Work(context.Background(), "r1")
			if err != nil || len(b.Items) != 1 {
				t.Fatalf("Work = %+v, %v", b, err)
			}
			if b.Items[0].Landed != tt.want {
				t.Fatalf("landed = %v, want %v", b.Items[0].Landed, tt.want)
			}
		})
	}
}
