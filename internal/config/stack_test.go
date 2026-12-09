package config

import (
	"slices"
	"strings"
	"testing"
)

const sample = `{
  "name": "community",
  "repos": {
    "channel-api": "/src/channel-api",
    "auth-service": "/src/auth-service",
    "web": "/src/web"
  },
  "services": {
    "mysql": {"from": "channel-api/docker-compose.yml"},
    "kafka": {"from": "channel-api/docker-compose.yml", "env": {"KAFKA_TOPIC": "notify"}},
    "postgres": {"provider": "container", "image": "postgres:17"},
    "llm": {"provider": "external", "variants": {"mock": {"env": {"LLM_URL": "http://localhost:4010"}}, "api": {"secrets": ["LLM_API_KEY"]}}},
    "api": {"app": "channel-api", "uses": ["mysql", "kafka"]},
    "auth": {"app": "auth-service", "source": "pin:v1.4", "uses": ["postgres", "kafka", "llm=mock"]}
  }
}`

func TestParseReadsEverySource(t *testing.T) {
	list, err := ParseServiceList([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if list.Name != "community" || len(list.Repos) != 3 || list.Repos["web"] != "/src/web" {
		t.Fatalf("name or repos: %+v", list)
	}
	tests := []struct {
		name string
		want Service
	}{
		{"mysql", Service{Name: "mysql", Kind: ServiceKindCompose, Repo: "channel-api", Path: "docker-compose.yml", ComposeService: "mysql"}},
		{"postgres", Service{Name: "postgres", Kind: ServiceKindInline, Provider: "container", Image: "postgres:17"}},
		{"api", Service{Name: "api", Kind: ServiceKindApp, Repo: "channel-api", Source: Source{Kind: SourceBase}, Uses: []Use{{Name: "mysql"}, {Name: "kafka"}}}},
		{"auth", Service{Name: "auth", Kind: ServiceKindApp, Repo: "auth-service", Source: Source{Kind: SourcePin, Rev: "v1.4"}, Uses: []Use{{Name: "postgres"}, {Name: "kafka"}, {Name: "llm", Variant: "mock"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := list.Services[tt.name]
			if got.Name != tt.want.Name || got.Kind != tt.want.Kind || got.Repo != tt.want.Repo || got.Path != tt.want.Path ||
				got.ComposeService != tt.want.ComposeService || got.Provider != tt.want.Provider || got.Image != tt.want.Image ||
				got.Source != tt.want.Source || !slices.Equal(got.Uses, tt.want.Uses) {
				t.Fatalf("got %+v\nwant %+v", got, tt.want)
			}
		})
	}
	if list.Services["kafka"].Env["KAFKA_TOPIC"] != "notify" {
		t.Fatalf("kafka env: %+v", list.Services["kafka"].Env)
	}
	if v := list.Services["llm"].Variants; len(v) != 2 || v["mock"].Env["LLM_URL"] == "" || v["api"].Secrets[0] != "LLM_API_KEY" {
		t.Fatalf("llm variants: %+v", v)
	}
}

func TestParseServiceListRejects(t *testing.T) {
	tests := []struct {
		name, services, want string
	}{
		{"no source", `"x": {"env": {"A": "1"}}`, "one of provider, from or app"},
		{"two sources", `"x": {"provider": "container", "image": "a", "app": "web"}`, "one of provider, from or app"},
		{"unknown repo in from", `"x": {"from": "nope/compose.yml"}`, `unknown repository "nope"`},
		{"from outside the repo", `"x": {"from": "web/../x.yml"}`, "relative path inside"},
		{"unknown repo in app", `"x": {"app": "nope"}`, `unknown repository "nope"`},
		{"bad source", `"x": {"app": "web", "source": "head"}`, "source"},
		{"empty pin", `"x": {"app": "web", "source": "pin:"}`, "source"},
		{"uses on a non-app", `"x": {"provider": "container", "image": "a", "uses": ["y"]}`, "only an app"},
		{"unknown use", `"x": {"app": "web", "uses": ["nope"]}`, `unknown service "nope"`},
		{"unknown variant", `"x": {"app": "web", "uses": ["e=nope"]}, "e": {"provider": "external", "variants": {"mock": {}}}`, `no variant "nope"`},
		{"uses itself", `"x": {"app": "web", "uses": ["x"]}`, "cycle"},
		{"cycle", `"a": {"app": "web", "uses": ["b"]}, "b": {"app": "web", "uses": ["a"]}`, "cycle"},
		{"container without image", `"x": {"provider": "container"}`, "image is required"},
		{"process without command", `"x": {"provider": "process"}`, "command is required"},
		{"unknown provider", `"x": {"provider": "vm"}`, "unknown provider"},
		{"bad env name", `"x": {"provider": "container", "image": "a", "env": {"1A": "x"}}`, "invalid variable name"},
		{"bad service name", `"X Y": {"provider": "container", "image": "a"}`, "service name"},
		{"unknown key", `"x": {"provider": "container", "image": "a", "isolation": "shared"}`, "unknown field"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := `{"name": "p", "repos": {"web": "/src/web"}, "services": {` + tt.services + `}}`
			_, err := ParseServiceList([]byte(data))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestParseRejectsTheListShape(t *testing.T) {
	tests := []struct{ name, data, want string }{
		{"no name", `{"repos": {"web": "/w"}, "services": {}}`, "name"},
		{"bad name", `{"name": "My Project", "repos": {"web": "/w"}, "services": {}}`, "name"},
		{"no repos", `{"name": "p", "repos": {}, "services": {}}`, "repos"},
		{"empty location", `{"name": "p", "repos": {"web": ""}, "services": {}}`, "location"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := ParseServiceList([]byte(tt.data)); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestParseUse(t *testing.T) {
	tests := []struct {
		in   string
		want Use
		ok   bool
	}{
		{"mysql", Use{Name: "mysql"}, true},
		{"llm=api", Use{Name: "llm", Variant: "api"}, true},
		{"llm=", Use{}, false},
		{"=api", Use{}, false},
		{"a b", Use{}, false},
	}
	for _, tt := range tests {
		got, err := ParseUse(tt.in)
		if (err == nil) != tt.ok || got != tt.want {
			t.Errorf("ParseUse(%q) = %+v, %v", tt.in, got, err)
		}
	}
}

func TestResolveFollowsApps(t *testing.T) {
	list, err := ParseServiceList([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		uses []Use
		self string
		want []string
	}{
		{
			name: "another repository's apps bring what they use, once",
			uses: []Use{{Name: "api"}, {Name: "auth"}},
			self: "web",
			want: []string{"api named", "auth named", "mysql used by api", "kafka used by api, auth", "postgres used by auth", "llm=mock used by auth"},
		},
		{
			name: "an app in its own repository runs the worktree's code",
			uses: []Use{{Name: "api"}},
			self: "channel-api",
			want: []string{"api named self", "mysql used by api", "kafka used by api"},
		},
		{
			name: "plain services",
			uses: []Use{{Name: "mysql"}, {Name: "llm", Variant: "api"}},
			self: "web",
			want: []string{"mysql named", "llm=api named"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Resolve(list, tt.uses, tt.self)
			if err != nil {
				t.Fatal(err)
			}
			var lines []string
			for _, r := range got {
				lines = append(lines, r.String())
			}
			if !slices.Equal(lines, tt.want) {
				t.Fatalf("got  %q\nwant %q", lines, tt.want)
			}
		})
	}
}

func TestResolveRejects(t *testing.T) {
	list, err := ParseServiceList([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		uses []Use
		want string
	}{
		{"unknown name", []Use{{Name: "redis"}}, `unknown service "redis"`},
		{"two variants of one service", []Use{{Name: "auth"}, {Name: "llm", Variant: "api"}}, "variants"},
		{"unknown variant", []Use{{Name: "llm", Variant: "prod"}}, `no variant "prod"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Resolve(list, tt.uses, "web"); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestFromCompose(t *testing.T) {
	tests := []struct {
		name string
		in   ComposeService
		want string
	}{
		{"usable", ComposeService{Image: "mysql:8.4", Env: map[string]string{"MYSQL_ROOT_PASSWORD": "x"}, Ports: []int{3306}, Ready: []string{"mysqladmin", "ping"}}, ""},
		{"build", ComposeService{Build: true}, "build"},
		{"no image", ComposeService{}, "image"},
		{"bind outside", ComposeService{Image: "a", Unsupported: []string{"volumes[0]: bind mount outside the repository"}}, "volumes[0]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckCompose(tt.in)
			if tt.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}
