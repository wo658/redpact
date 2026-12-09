package config

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestParseStartKeys(t *testing.T) {
	list, err := ParseServiceList([]byte(`{
  "name": "p",
  "repos": {"web": "/src/web"},
  "services": {
    "pg": {"provider": "container", "image": "postgres:17", "ports": [5432],
           "env": {"POSTGRES_PASSWORD": "pw"}, "ready": "pg_isready -U postgres",
           "exports": {"DATABASE_URL": "postgres://postgres:pw@{host}:{port:5432}/postgres"}},
    "api": {"app": "web", "uses": ["pg"], "exports": {"API_URL": "http://{host}:{port}"}}
  }
}`))
	if err != nil {
		t.Fatal(err)
	}
	pg := list.Services["pg"]
	if !slices.Equal(pg.Ports, []int{5432}) || pg.Ready != "pg_isready -U postgres" || pg.Exports["DATABASE_URL"] == "" {
		t.Fatalf("pg = %+v", pg)
	}
	if list.Services["api"].Exports["API_URL"] != "http://{host}:{port}" {
		t.Fatalf("api = %+v", list.Services["api"])
	}
}

func TestParseRejectsStartKeys(t *testing.T) {
	tests := []struct {
		name, service, want string
	}{
		{"ports on an app", `{"app": "web", "ports": [80]}`, "ports apply only to a container"},
		{"ready on external", `{"provider": "external", "ready": "true"}`, "ready applies only to a container"},
		{"bad port", `{"provider": "container", "image": "x", "ports": [0]}`, "ports: 0 is not a port"},
		{"bad export name", `{"provider": "container", "image": "x", "exports": {"1X": "y"}}`, `exports: invalid variable name "1X"`},
		{"unknown placeholder", `{"provider": "container", "image": "x", "exports": {"X": "{hots}"}}`, `exports.X: unknown placeholder {hots}`},
		{"port not published", `{"provider": "container", "image": "x", "ports": [80], "exports": {"X": "{port:81}"}}`, "exports.X: {port:81} is not in ports"},
		{"external placeholder", `{"provider": "external", "env": {"X": "{host}"}}`, "external"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseServiceList([]byte(`{"name": "p", "repos": {"web": "/w"}, "services": {"s": ` + tt.service + `}}`))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestOrderStartsWhatAnAppUsesFirst(t *testing.T) {
	list, err := ParseServiceList([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Resolve(list, []Use{{Name: "auth"}, {Name: "api"}}, "web")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range Order(got) {
		names = append(names, r.Service.Name)
	}
	pos := func(n string) int { return slices.Index(names, n) }
	if len(names) != 6 {
		t.Fatalf("order = %v", names)
	}
	for _, dep := range [][2]string{{"postgres", "auth"}, {"kafka", "auth"}, {"llm", "auth"}, {"mysql", "api"}, {"kafka", "api"}} {
		if pos(dep[0]) > pos(dep[1]) {
			t.Fatalf("%s starts after %s: %v", dep[0], dep[1], names)
		}
	}
}

func TestExports(t *testing.T) {
	tests := []struct {
		name string
		svc  Service
		vr   string
		ep   Endpoint
		want map[string]string
	}{
		{
			name: "container",
			svc:  Service{Name: "pg-main", Kind: ServiceKindInline, Provider: "container", Exports: map[string]string{"DATABASE_URL": "pg://{host}:{port:5432}/db"}},
			ep:   Endpoint{Host: "localhost", Ports: map[int]int{5432: 55001, 8080: 55002}},
			want: map[string]string{
				"PG_MAIN_HOST": "localhost", "PG_MAIN_PORT": "55001", "PG_MAIN_PORT_5432": "55001", "PG_MAIN_PORT_8080": "55002",
				"DATABASE_URL": "pg://localhost:55001/db",
			},
		},
		{
			name: "app",
			svc:  Service{Name: "api", Kind: ServiceKindApp, Exports: map[string]string{"API": "http://{host}:{port}/v1"}},
			ep:   Endpoint{Host: "127.0.0.1", Port: 41000},
			want: map[string]string{"API_HOST": "127.0.0.1", "API_PORT": "41000", "API_URL": "http://127.0.0.1:41000", "API": "http://127.0.0.1:41000/v1"},
		},
		{
			name: "external with a variant",
			svc: Service{Name: "llm", Kind: ServiceKindExternal, Env: map[string]string{"LLM_MODEL": "small"},
				Variants: map[string]Variant{"mock": {Env: map[string]string{"LLM_URL": "http://localhost:4010"}}, "api": {Env: map[string]string{"LLM_URL": "https://x"}}}},
			vr:   "mock",
			want: map[string]string{"LLM_MODEL": "small", "LLM_URL": "http://localhost:4010"},
		},
		{
			name: "external picks the first variant by default",
			svc: Service{Name: "llm", Kind: ServiceKindExternal,
				Variants: map[string]Variant{"mock": {Env: map[string]string{"LLM_URL": "m"}}, "api": {Env: map[string]string{"LLM_URL": "a"}}}, VariantOrder: []string{"mock", "api"}},
			want: map[string]string{"LLM_URL": "m"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Exports(tt.svc, tt.vr, tt.ep)
			if err != nil {
				t.Fatal(err)
			}
			if !maps.Equal(got, tt.want) {
				t.Fatalf("got %v\nwant %v", got, tt.want)
			}
		})
	}
}

func TestPickVariant(t *testing.T) {
	svc := Service{Variants: map[string]Variant{"a": {}, "b": {}}, VariantOrder: []string{"b", "a"}}
	if PickVariant(svc, "") != "b" || PickVariant(svc, "a") != "a" || PickVariant(Service{}, "") != "" {
		t.Fatal("wrong variant")
	}
}

func TestExpandForApp(t *testing.T) {
	got, err := Expand("--server.port={port} --host={host}", Endpoint{Host: "127.0.0.1", Port: 4100})
	if err != nil || got != "--server.port=4100 --host=127.0.0.1" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := Expand("{port:80}", Endpoint{Port: 1}); err == nil {
		t.Fatal("a missing container port expanded")
	}
}
