package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseLocal(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		want    Local
		wantErr string
	}{
		{name: "empty object", data: `{}`},
		{name: "schema only", data: `{"$schema": "./config.schema.json"}`},
		{name: "unix host", data: `{"docker": {"host": "unix:///run/docker.sock"}}`, want: Local{DockerHost: "unix:///run/docker.sock"}},
		{name: "tcp host", data: `{"docker": {"host": "tcp://build:2375"}}`, want: Local{DockerHost: "tcp://build:2375"}},
		{name: "empty docker", data: `{"docker": {}}`},
		{name: "unknown key", data: `{"ports": 1}`, wantErr: `unknown field "ports"`},
		{name: "unknown docker key", data: `{"docker": {"context": "x"}}`, wantErr: `unknown field "context"`},
		{name: "bare path", data: `{"docker": {"host": "/var/run/docker.sock"}}`, wantErr: "docker.host must start with unix:// or tcp://"},
		{name: "ssh", data: `{"docker": {"host": "ssh://me@build"}}`, wantErr: "docker.host must start with unix:// or tcp://"},
		{name: "not JSON", data: `{`, wantErr: "unexpected EOF"},
		{
			name: "secrets",
			data: `{"secrets": {"CLAUDE_CODE_OAUTH_TOKEN": "sk-ant-oat01-x", "LLM_API_KEY": "k"}}`,
			want: Local{Secrets: map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": "sk-ant-oat01-x", "LLM_API_KEY": "k"}},
		},
		{name: "empty secrets", data: `{"secrets": {}}`},
		{name: "runtime port", data: `{"runtime": {"port": 7400}}`, want: Local{RuntimePort: 7400}},
		{name: "empty runtime", data: `{"runtime": {}}`},
		{name: "port zero", data: `{"runtime": {"port": 0}}`, wantErr: "runtime.port must be between 1 and 65535"},
		{name: "port too high", data: `{"runtime": {"port": 70000}}`, wantErr: "runtime.port must be between 1 and 65535"},
		{name: "unknown runtime key", data: `{"runtime": {"host": "0.0.0.0"}}`, wantErr: `unknown field "host"`},
		{name: "base app ports", data: `{"baseApps": {"ports": {"/src/web": 4100, "/src/api/": 4200}}}`,
			want: Local{BaseAppPorts: map[string]int{"/src/web": 4100, "/src/api": 4200}}},
		{name: "empty base apps", data: `{"baseApps": {}}`},
		{name: "base app port zero", data: `{"baseApps": {"ports": {"/src/web": 0}}}`, wantErr: "baseApps.ports: /src/web must be between 1 and 65535"},
		{name: "base app with a relative path", data: `{"baseApps": {"ports": {"web": 4100}}}`, wantErr: `baseApps.ports: "web" must be the absolute path of a repository`},
		{name: "one repository twice", data: `{"baseApps": {"ports": {"/src/web": 4100, "/src/web/": 4200}}}`, wantErr: "baseApps.ports: /src/web is set twice"},
		{name: "one port for two base apps", data: `{"baseApps": {"ports": {"/src/api": 4100, "/src/web": 4100}}}`, wantErr: "baseApps.ports: /src/api and /src/web both use 4100"},
		{name: "unknown base apps key", data: `{"baseApps": {"port": 4100}}`, wantErr: `unknown field "port"`},
		{name: "lowercase secret name", data: `{"secrets": {"token": "x"}}`, wantErr: `secrets: name "token" must match [A-Z_][A-Z0-9_]*`},
		{name: "secret name with a digit first", data: `{"secrets": {"1TOKEN": "x"}}`, wantErr: `secrets: name "1TOKEN" must match`},
		{name: "empty secret value", data: `{"secrets": {"TOKEN": ""}}`, wantErr: `secrets: TOKEN is empty`},
		{name: "secret that is not a string", data: `{"secrets": {"TOKEN": 1}}`, wantErr: "cannot unmarshal number"},
		{name: "agent claude", data: `{"agent": {"cli": "claude"}}`, want: Local{Agent: Agent{CLI: "claude"}}},
		{name: "agent codex", data: `{"agent": {"cli": "codex"}}`, want: Local{Agent: Agent{CLI: "codex"}}},
		{name: "agent agy", data: `{"agent": {"cli": "agy"}}`, want: Local{Agent: Agent{CLI: "agy"}}},
		{name: "empty agent", data: `{"agent": {}}`},
		{name: "unknown agent cli", data: `{"agent": {"cli": "aider"}}`, wantErr: `agent.cli must be claude, codex or agy`},
		{name: "unknown agent key", data: `{"agent": {"model": "x"}}`, wantErr: `unknown field "model"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseLocal([]byte(tt.data))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("ParseLocal error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseLocal: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseLocal = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestListenPort(t *testing.T) {
	tests := []struct {
		name      string
		local     Local
		wantPort  int
		wantFixed bool
	}{
		{name: "default", local: Local{}, wantPort: DefaultPort, wantFixed: false},
		{name: "configured", local: Local{RuntimePort: 7400}, wantPort: 7400, wantFixed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			port, fixed := tt.local.ListenPort()
			if port != tt.wantPort || fixed != tt.wantFixed {
				t.Fatalf("ListenPort = %d, %v; want %d, %v", port, fixed, tt.wantPort, tt.wantFixed)
			}
		})
	}
}
