package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/config"
)

const secretName = "CLAUDE_CODE_OAUTH_TOKEN"

func TestSetSecret(t *testing.T) {
	tests := []struct {
		name   string
		before string // config.json before; "" means none
		value  string
		want   map[string]any
	}{
		{
			name:  "no config.json yet",
			value: "tok-1",
			want:  map[string]any{"secrets": map[string]any{secretName: "tok-1"}},
		},
		{
			name:   "keeps the other keys",
			before: `{"$schema": "s.json", "docker": {"host": "unix:///d.sock"}, "runtime": {"port": 4000}, "secrets": {"DB_PASSWORD": "p"}}`,
			value:  "tok-2",
			want: map[string]any{
				"$schema": "s.json",
				"docker":  map[string]any{"host": "unix:///d.sock"},
				"runtime": map[string]any{"port": float64(4000)},
				"secrets": map[string]any{"DB_PASSWORD": "p", secretName: "tok-2"},
			},
		},
		{
			name:   "replaces a stored token",
			before: `{"secrets": {"CLAUDE_CODE_OAUTH_TOKEN": "old"}}`,
			value:  "new",
			want:   map[string]any{"secrets": map[string]any{secretName: "new"}},
		},
		{
			name:   "removes the token and keeps other secrets",
			before: `{"secrets": {"CLAUDE_CODE_OAUTH_TOKEN": "old", "DB_PASSWORD": "p"}}`,
			want:   map[string]any{"secrets": map[string]any{"DB_PASSWORD": "p"}},
		},
		{
			name:   "removes the last secret",
			before: `{"docker": {"host": "unix:///d.sock"}, "secrets": {"CLAUDE_CODE_OAUTH_TOKEN": "old"}}`,
			want:   map[string]any{"docker": map[string]any{"host": "unix:///d.sock"}},
		},
		{
			name:   "removing an absent token",
			before: `{"docker": {"host": "unix:///d.sock"}}`,
			want:   map[string]any{"docker": map[string]any{"host": "unix:///d.sock"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.json")
			if tt.before != "" {
				if err := os.WriteFile(path, []byte(tt.before), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			s := New(dir)
			if err := s.SetSecret(secretName, tt.value); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("config.json = %s, want %v", data, tt.want)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0o600 {
				t.Fatalf("mode = %v, want 0600", info.Mode().Perm())
			}
			value, err := s.Secret(secretName)
			if err != nil || value != tt.value {
				t.Fatalf("Secret = %q, %v; want %q", value, err, tt.value)
			}
		})
	}
}

func TestSetSecretKeepsABrokenConfig(t *testing.T) {
	tests := []struct {
		name   string
		before string
	}{
		{name: "not JSON", before: `{"secrets": `},
		{name: "unknown key", before: `{"extra": 1}`},
		{name: "secrets not an object", before: `{"secrets": "tok"}`},
		{name: "bad secret name", before: `{"secrets": {"lower": "v"}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.json")
			if err := os.WriteFile(path, []byte(tt.before), 0o600); err != nil {
				t.Fatal(err)
			}
			err := New(dir).SetSecret(secretName, "tok-secret-value")
			if err == nil {
				t.Fatal("SetSecret wrote over a config.json it cannot read")
			}
			if strings.Contains(err.Error(), "tok-secret-value") {
				t.Fatalf("error %q repeats the value", err)
			}
			data, _ := os.ReadFile(path)
			if string(data) != tt.before {
				t.Fatalf("config.json changed to %s", data)
			}
		})
	}
}

func TestSetSecretRefusesBadNames(t *testing.T) {
	for _, name := range []string{"", "lower", "1A", "A-B"} {
		if err := New(t.TempDir()).SetSecret(name, "v"); err == nil {
			t.Errorf("SetSecret(%q) = nil, want an error", name)
		}
	}
}

func TestSecretWithoutConfig(t *testing.T) {
	got, err := New(t.TempDir()).Secret(secretName)
	if err != nil || got != "" {
		t.Fatalf("Secret = %q, %v; want empty, nil", got, err)
	}
}

func TestLocal(t *testing.T) {
	tests := []struct {
		name    string
		config  string // "" means no config.json
		want    config.Local
		wantErr bool
	}{
		{name: "no config.json is an empty one"},
		{
			name:   "read and validated",
			config: `{"docker": {"host": "unix:///d.sock"}, "runtime": {"port": 4000}}`,
			want:   config.Local{DockerHost: "unix:///d.sock", RuntimePort: 4000},
		},
		{name: "a config.json that cannot be used", config: `{"docker": {"host": "d.sock"}}`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := New(t.TempDir())
			if tt.config != "" {
				if err := os.WriteFile(filepath.Join(s.Dir, "config.json"), []byte(tt.config), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got, err := s.Local()
			if (err != nil) != tt.wantErr || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Local = %+v, %v; want %+v, error %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestSetAgentCLI(t *testing.T) {
	tests := []struct {
		name   string
		before string
		cli    string
		want   map[string]any
	}{
		{name: "no config yet", cli: "codex", want: map[string]any{"agent": map[string]any{"cli": "codex"}}},
		{
			name:   "keeps other keys",
			before: `{"docker": {"host": "unix:///d.sock"}}`,
			cli:    "agy",
			want:   map[string]any{"docker": map[string]any{"host": "unix:///d.sock"}, "agent": map[string]any{"cli": "agy"}},
		},
		{
			name:   "replaces agent cli",
			before: `{"agent": {"cli": "codex"}}`,
			cli:    "claude",
			want:   map[string]any{"agent": map[string]any{"cli": "claude"}},
		},
		{
			name:   "empty clears agent section",
			before: `{"docker": {"host": "unix:///d.sock"}, "agent": {"cli": "agy"}}`,
			cli:    "",
			want:   map[string]any{"docker": map[string]any{"host": "unix:///d.sock"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.json")
			if tt.before != "" {
				if err := os.WriteFile(path, []byte(tt.before), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			s := New(dir)
			if err := s.SetAgentCLI(tt.cli); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("config.json = %s, want %v", data, tt.want)
			}
			cli, err := s.AgentCLI()
			if err != nil || cli != tt.cli {
				t.Fatalf("AgentCLI = %q, %v; want %q", cli, err, tt.cli)
			}
		})
	}
	if err := New(t.TempDir()).SetAgentCLI("aider"); err == nil {
		t.Fatal("SetAgentCLI accepted unknown cli")
	}
}
