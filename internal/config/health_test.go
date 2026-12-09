package config

import "testing"

func TestHealthOf(t *testing.T) {
	postgres := Service{Name: "postgres", Kind: ServiceKindInline, Provider: "container", Image: "postgres:17"}
	mysql := Service{Name: "mysql", Kind: ServiceKindCompose, Repo: "api", Path: "docker-compose.yml"}
	worker := Service{Name: "worker", Kind: ServiceKindInline, Provider: "process", Command: "./worker"}
	llm := Service{Name: "llm", Kind: ServiceKindExternal, Provider: "external"}
	app := Service{Name: "app", Kind: ServiceKindApp, Repo: "api"}

	tests := []struct {
		name     string
		svc      Service
		engineUp bool
		starting int
		want     Health
	}{
		{name: "container with Docker up", svc: postgres, engineUp: true, want: Health{State: StateReady}},
		{name: "container without Docker", svc: postgres, want: Health{State: StateDown, Detail: "Docker is not reachable"}},
		{name: "compose without Docker", svc: mysql, want: Health{State: StateDown, Detail: "Docker is not reachable"}},
		{name: "process needs no Docker", svc: worker, want: Health{State: StateReady}},
		{name: "external needs no Docker", svc: llm, want: Health{State: StateReady}},
		{name: "app needs no Docker", svc: app, want: Health{State: StateReady}},
		{name: "one copy starting", svc: postgres, engineUp: true, starting: 1, want: Health{State: StateStarting, Detail: "Starting for 1 worktree"}},
		{name: "copies starting", svc: worker, starting: 2, want: Health{State: StateStarting, Detail: "Starting for 2 worktrees"}},
		{name: "down wins over starting", svc: postgres, starting: 1, want: Health{State: StateDown, Detail: "Docker is not reachable"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := HealthOf(tt.svc, tt.engineUp, tt.starting); got != tt.want {
				t.Fatalf("HealthOf = %+v, want %+v", got, tt.want)
			}
		})
	}
}
