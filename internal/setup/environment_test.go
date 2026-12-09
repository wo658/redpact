package setup

import (
	"reflect"
	"testing"
	"time"
)

func TestNewEnvironment(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	rt := Runtime{Version: "0.4.0", OS: "darwin", Arch: "arm64", PID: 42, StartedAt: at}
	gitOK := Check{Name: "git", Kind: KindGit, Level: LevelOK, Version: "2.43.0"}
	agentOK := Check{Name: "agent", Kind: KindAgent, Level: LevelOK, Detail: "claude"}
	dockerOK := Check{Name: "docker", Kind: KindDocker, Level: LevelOK, Detail: "unix:///var/run/docker.sock"}
	dockerDown := Check{Name: "docker", Kind: KindDocker, Level: LevelWarning, Detail: "no Docker host answered", Install: dockerMac}
	unset := []Unset{{RepoID: "r1", Name: "api", Path: "/src/api"}}

	tests := []struct {
		name       string
		report     Report
		unset      []Unset
		wantOK     bool
		wantDocker Engine
	}{
		{
			name:       "all well",
			report:     Report{OK: true, Checks: []Check{gitOK, dockerOK, agentOK}},
			wantOK:     true,
			wantDocker: Engine{Reachable: true, Addr: "unix:///var/run/docker.sock"},
		},
		{
			name:       "Docker does not answer",
			report:     Report{OK: true, Checks: []Check{gitOK, dockerDown, agentOK}},
			wantDocker: Engine{Reason: "no Docker host answered", Fix: dockerMac},
		},
		{
			name:       "a repository not set up",
			report:     Report{OK: true, Checks: []Check{gitOK, dockerOK, agentOK}},
			unset:      unset,
			wantDocker: Engine{Reachable: true, Addr: "unix:///var/run/docker.sock"},
		},
		{
			name:       "a check failed",
			report:     Report{Checks: []Check{{Name: "git", Kind: KindGit, Level: LevelError}, dockerOK, agentOK}, Next: "Install what is marked error"},
			wantDocker: Engine{Reachable: true, Addr: "unix:///var/run/docker.sock"},
		},
		{
			name:       "Docker not checked",
			report:     Report{OK: true, Checks: []Check{gitOK, agentOK}},
			wantDocker: Engine{Reason: "not checked"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewEnvironment(tt.report, rt, tt.unset, at)
			if got.OK != tt.wantOK || got.Docker != tt.wantDocker {
				t.Fatalf("ok %v, docker %+v; want %v, %+v", got.OK, got.Docker, tt.wantOK, tt.wantDocker)
			}
			if got.Runtime != rt || !got.CheckedAt.Equal(at) || !reflect.DeepEqual(got.Checks, tt.report.Checks) || got.Next != tt.report.Next {
				t.Fatalf("environment = %+v", got)
			}
			// Lists are arrays in JSON even when empty.
			if got.Unset == nil || len(got.Unset) != len(tt.unset) {
				t.Fatalf("unset = %#v, want %v", got.Unset, tt.unset)
			}
		})
	}
}
