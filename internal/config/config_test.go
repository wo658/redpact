package config

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	data := `{
	  "$schema": "https://example.com/settings.schema.json",
	  "tests": {
	    "unit": {
	      "mode": "in-process",
	      "command": "go test ./..."
	    }
	  },
	  "default": ["unit"]
	}`
	got, warnings, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := Settings{
		Tests: map[string]Def{
			"unit": {
				Name:    "unit",
				Mode:    ModeInProcess,
				Command: "go test ./...",
				Timeout: DefaultTimeout,
			},
		},
		Default: []string{"unit"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("settings = %+v, want %+v", got, want)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none", warnings)
	}
}

func TestParseWarnsWhenModeIsMissing(t *testing.T) {
	data := `{"tests": {"unit": {"command": "make test"}}}`
	got, warnings, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got.Tests["unit"].Mode != ModeInProcess {
		t.Fatalf("mode = %q, want %q", got.Tests["unit"].Mode, ModeInProcess)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `"unit"`) {
		t.Fatalf("warnings = %v, want one about unit", warnings)
	}
}

func TestParseDir(t *testing.T) {
	data := `{"tests": {"unit": {
	  "mode": "in-process",
	  "dir": "services/api",
	  "command": "gradle test"
	}}}`
	got, _, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := Def{
		Name:    "unit",
		Mode:    ModeInProcess,
		Dir:     "services/api",
		Command: "gradle test",
		Timeout: DefaultTimeout,
	}
	if !reflect.DeepEqual(got.Tests["unit"], want) {
		t.Fatalf("test = %+v, want %+v", got.Tests["unit"], want)
	}
}

func TestParseRejects(t *testing.T) {
	tests := []struct {
		name string
		data string
		want string
	}{
		{name: "malformed json", data: `{`, want: "unexpected EOF"},
		{name: "unknown field", data: `{"tests": {"unit": {"command": "x", "app": {}}}}`, want: `unknown field "app"`},
		{name: "bad uses", data: `{"tests": {"unit": {"command": "x", "uses": ["My DB"]}}}`, want: `"unit": uses:`},
		{name: "no tests", data: `{"tests": {}}`, want: "at least one test"},
		{name: "report is gone", data: `{"tests": {"unit": {"command": "x", "report": {"format": "go-json", "path": "r"}}}}`, want: `unknown field "report"`},
		{name: "preset is gone", data: `{"tests": {"unit": {"command": "x", "preset": "go"}}}`, want: `unknown field "preset"`},
		{name: "select is gone", data: `{"tests": {"unit": {"command": "x", "select": "-run {case}"}}}`, want: `unknown field "select"`},
		{name: "missing command", data: `{"tests": {"unit": {"mode": "in-process"}}}`, want: `"unit": command is required`},
		{name: "unknown mode", data: `{"tests": {"unit": {"mode": "remote", "command": "x"}}}`, want: `"unit": unknown mode "remote"`},
		{name: "dir outside worktree", data: `{"tests": {"unit": {"command": "x", "dir": "../other"}}}`, want: `"unit": dir must be a relative path inside the worktree`},
		{name: "absolute dir", data: `{"tests": {"unit": {"command": "x", "dir": "/srv/app"}}}`, want: `"unit": dir must be a relative path inside the worktree`},
		{name: "env name with =", data: `{"tests": {"unit": {"command": "x", "env": {"passthrough": ["A=B"]}}}}`, want: `"unit": env.passthrough: invalid variable name "A=B"`},
		{name: "empty env set name", data: `{"tests": {"unit": {"command": "x", "env": {"set": {"": "v"}}}}}`, want: `"unit": env.set: invalid variable name ""`},
		{name: "unknown env key", data: `{"tests": {"unit": {"command": "x", "env": {"pass": []}}}}`, want: `unknown field "pass"`},
		{name: "bad timeout", data: `{"tests": {"unit": {"command": "x", "timeout": "soon"}}}`, want: `"unit": timeout: invalid duration "soon"`},
		{name: "zero timeout", data: `{"tests": {"unit": {"command": "x", "timeout": "0s"}}}`, want: `"unit": timeout must be positive`},
		{name: "bad path glob", data: `{"tests": {"unit": {"command": "x", "paths": ["../src/**"]}}}`, want: `"unit": paths: invalid glob "../src/**"`},
		{name: "empty path glob", data: `{"tests": {"unit": {"command": "x", "paths": [""]}}}`, want: `"unit": paths: invalid glob ""`},
		{name: "empty paths", data: `{"tests": {"unit": {"command": "x", "paths": []}}}`, want: `"unit": paths must list at least one glob`},
		{name: "unknown default", data: `{"tests": {"unit": {"command": "x"}}, "default": ["e2e"]}`, want: `default names unknown test "e2e"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := Parse([]byte(tt.data))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestParseEnv(t *testing.T) {
	data := `{"tests": {"unit": {"mode": "in-process", "command": "x",
	  "env": {"passthrough": ["DATABASE_URL", "NPM_TOKEN"], "set": {"APP_ENV": "test"}}}}}`
	got, _, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := Env{Passthrough: []string{"DATABASE_URL", "NPM_TOKEN"}, Set: map[string]string{"APP_ENV": "test"}}
	if !reflect.DeepEqual(got.Tests["unit"].Env, want) {
		t.Fatalf("env = %+v, want %+v", got.Tests["unit"].Env, want)
	}
}

func TestParseTimeout(t *testing.T) {
	data := `{"tests": {"unit": {"mode": "in-process", "command": "x", "timeout": "90s"}}}`
	got, _, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got.Tests["unit"].Timeout != 90*time.Second {
		t.Fatalf("timeout = %v, want 90s", got.Tests["unit"].Timeout)
	}
}

func TestParseChangeKeys(t *testing.T) {
	data := `{"tests": {"web": {"mode": "in-process", "command": "npm run check",
		"changeCommand": "npx vitest --changed $REDPACT_BASE", "paths": ["web/**", "package.json"]}}}`
	got, _, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	web := got.Tests["web"]
	if web.ChangeCommand != "npx vitest --changed $REDPACT_BASE" || !reflect.DeepEqual(web.Paths, []string{"web/**", "package.json"}) {
		t.Fatalf("web = %+v", web)
	}
}

func TestParseUses(t *testing.T) {
	got, _, err := Parse([]byte(`{"tests": {"e2e": {"mode": "in-process", "command": "x", "uses": ["api", "llm=mock"]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"api", "llm=mock"}
	if !reflect.DeepEqual(got.Tests["e2e"].Uses, want) {
		t.Fatalf("uses = %v, want %v", got.Tests["e2e"].Uses, want)
	}
}

func TestParseApp(t *testing.T) {
	s, _, err := Parse([]byte(`{
  "tests": {"e2e": {"mode": "in-process", "command": "npm run e2e"}},
  "app": {"build": "./gradlew bootJar", "command": "java -jar build/libs/app.jar", "dir": "server",
          "env": {"SERVER_PORT": "{port}"}, "ready": {"path": "/health", "timeout": "90s"}}
}`))
	if err != nil {
		t.Fatal(err)
	}
	want := App{Build: "./gradlew bootJar", Command: "java -jar build/libs/app.jar", Dir: "server",
		Env: map[string]string{"SERVER_PORT": "{port}"}, ReadyPath: "/health", ReadyTimeout: 90 * time.Second}
	if s.App == nil || s.App.Build != want.Build || s.App.Command != want.Command || s.App.Dir != want.Dir ||
		s.App.Env["SERVER_PORT"] != "{port}" || s.App.ReadyPath != want.ReadyPath || s.App.ReadyTimeout != want.ReadyTimeout {
		t.Fatalf("app = %+v", s.App)
	}
	s, _, err = Parse([]byte(`{"tests": {"u": {"mode": "in-process", "command": "x"}}, "app": {"command": "serve"}}`))
	if err != nil || s.App.ReadyTimeout != DefaultReadyTimeout || s.App.ReadyPath != "" {
		t.Fatalf("defaults: %+v, %v", s.App, err)
	}
}

func TestParseRejectsApp(t *testing.T) {
	tests := []struct{ name, app, want string }{
		{"no command", `{}`, "app.command is required"},
		{"dir outside", `{"command": "x", "dir": "../x"}`, "app.dir must be a relative path"},
		{"bad env name", `{"command": "x", "env": {"1A": "y"}}`, `app.env: invalid variable name "1A"`},
		{"container port", `{"command": "x", "env": {"A": "{port:80}"}}`, "app.env.A"},
		{"path", `{"command": "x", "ready": {"path": "health"}}`, "app.ready.path must start with /"},
		{"timeout", `{"command": "x", "ready": {"timeout": "soon"}}`, "app.ready.timeout"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := Parse([]byte(`{"tests": {"u": {"mode": "in-process", "command": "x"}}, "app": ` + tt.app + `}`))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestParseWorkspace(t *testing.T) {
	s, _, err := Parse([]byte(`{
  "tests": {"u": {"mode": "in-process", "command": "./gradlew test"}},
  "workspace": {"image": "eclipse-temurin:21-jdk", "cache": ["/root/.gradle"], "include": ["local.properties"], "docker": true}
}`))
	if err != nil {
		t.Fatal(err)
	}
	w := s.Workspace
	if w == nil || w.Image != "eclipse-temurin:21-jdk" || !slices.Equal(w.Cache, []string{"/root/.gradle"}) ||
		!slices.Equal(w.Include, []string{"local.properties"}) || !w.Docker {
		t.Fatalf("workspace = %+v", w)
	}
	if w.Keep != KeepSession || w.Idle != DefaultIdle {
		t.Fatalf("keep = %q, idle = %v; want a session that stops after %v by default", w.Keep, w.Idle, DefaultIdle)
	}
	s, _, err = Parse([]byte(`{"tests": {"u": {"mode": "in-process", "command": "x"}}, "workspace": {"image": "x", "keep": "run", "idle": "2h"}}`))
	if err != nil || s.Workspace.Keep != KeepRun || s.Workspace.Idle != 2*time.Hour {
		t.Fatalf("workspace = %+v, %v", s.Workspace, err)
	}
	s, _, err = Parse([]byte(`{"tests": {"u": {"mode": "in-process", "command": "x"}}, "workspace": {"image": "x", "idle": "5m"}}`))
	if err != nil || s.Workspace.Idle != MinIdle {
		t.Fatalf("the shortest idle: %+v, %v", s.Workspace, err)
	}
	s, _, err = Parse([]byte(`{"tests": {"u": {"mode": "in-process", "command": "x"}}}`))
	if err != nil || s.Workspace != nil {
		t.Fatalf("without workspace: %+v, %v; want nil: tests run on the host", s.Workspace, err)
	}
}

func TestParseRejectsWorkspace(t *testing.T) {
	tests := []struct{ name, workspace, want string }{
		{"no image", `{}`, "workspace.image is required"},
		{"relative cache", `{"image": "x", "cache": ["root/.gradle"]}`, "workspace.cache"},
		{"cache on the workspace", `{"image": "x", "cache": ["/workspace/build"]}`, "workspace.cache"},
		{"include outside", `{"image": "x", "include": ["../secret"]}`, "workspace.include"},
		{"include absolute", `{"image": "x", "include": ["/etc/hosts"]}`, "workspace.include"},
		{"unknown keep", `{"image": "x", "keep": "forever"}`, "workspace.keep"},
		{"bad idle", `{"image": "x", "idle": "soon"}`, "workspace.idle"},
		{"zero idle", `{"image": "x", "idle": "0s"}`, "workspace.idle"},
		{"idle below the shortest", `{"image": "x", "idle": "4m59s"}`, "at least 5m"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := Parse([]byte(`{"tests": {"u": {"mode": "in-process", "command": "x"}}, "workspace": ` + tt.workspace + `}`))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
		})
	}
}
