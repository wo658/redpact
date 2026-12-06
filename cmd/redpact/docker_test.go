package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDockerFinderReadsConfig(t *testing.T) {
	tests := []struct {
		name     string
		config   string // empty: no config.json
		override string
		wantErr  string
	}{
		{name: "no config.json"},
		{name: "no docker key", config: `{}`},
		{name: "docker.host", config: `{"docker": {"host": "tcp://build:2375"}}`, override: "tcp://build:2375"},
		{name: "invalid", config: `{"docker": {"host": "build"}}`, wantErr: "config.json: docker.host must start with"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			if tt.config != "" {
				writeFile(t, home, "config.json", tt.config)
			}
			f, err := dockerFinder(home)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) || !strings.Contains(err.Error(), filepath.Join(home, "config.json")) {
					t.Fatalf("dockerFinder error = %v, want the path and %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("dockerFinder: %v", err)
			}
			if f.Override != tt.override {
				t.Errorf("Override = %q, want %q", f.Override, tt.override)
			}
			if f.Ping == nil || f.Env.Getenv == nil {
				t.Errorf("finder is not wired to this machine: %+v", f)
			}
		})
	}
}
