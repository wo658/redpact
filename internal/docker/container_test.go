package docker

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/config"
)

type call struct {
	stdout string
	err    error
}

type fake struct {
	calls [][]string
	reply map[string]call // keyed by the docker subcommand
}

func (f *fake) run(_ context.Context, args ...string) ([]byte, []byte, error) {
	f.calls = append(f.calls, args)
	r := f.reply[args[0]]
	if r.err != nil {
		return nil, []byte("boom"), r.err
	}
	return []byte(r.stdout), nil, nil
}

func TestStart(t *testing.T) {
	inspect := `{"3306/tcp":[{"HostIp":"127.0.0.1","HostPort":"55001"}],"33060/tcp":null,"8080/tcp":[{"HostIp":"127.0.0.1","HostPort":"55002"}]}`
	tests := []struct {
		name    string
		network string
		// joins are the arguments between the labels and the env.
		joins []string
	}{
		{"on the default network", "", nil},
		{"on a run's network", "redpact-h", []string{"--network", "redpact-h"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fake{reply: map[string]call{"run": {stdout: "abc123\n"}, "inspect": {stdout: inspect}}}
			d := Docker{Run: f.run, PublishIP: "127.0.0.1", Name: func() string { return "redpact-x1" }}
			got, err := d.Start(context.Background(), Spec{
				Image: "mysql:8.4", Command: []string{"--max-connections=50"}, Env: map[string]string{"B": "2", "A": "1"},
				Ports: []int{3306, 8080}, Labels: map[string]string{"redpact.home": "h"}, Network: tt.network,
				Mounts: []config.Mount{{Source: "/repo/db", Target: "/init", ReadOnly: true}, {Source: "/repo/conf", Target: "/conf"}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != "abc123" || got.Name != "redpact-x1" || !maps.Equal(got.Ports, map[int]int{3306: 55001, 8080: 55002}) {
				t.Fatalf("started %+v", got)
			}
			want := []string{"run", "-d", "--name", "redpact-x1", "--label", "redpact.home=h"}
			want = append(want, tt.joins...)
			want = append(want, "-e", "A=1", "-e", "B=2",
				"-p", "127.0.0.1::3306", "-p", "127.0.0.1::8080",
				"--mount", "type=bind,source=/repo/db,target=/init,readonly", "--mount", "type=bind,source=/repo/conf,target=/conf",
				"--", "mysql:8.4", "--max-connections=50")
			if !slices.Equal(f.calls[0], want) {
				t.Fatalf("run args = %v\nwant %v", f.calls[0], want)
			}
		})
	}
}

func TestStartRemovesAContainerWhosePortsCannotBeRead(t *testing.T) {
	f := &fake{reply: map[string]call{"run": {stdout: "abc\n"}, "inspect": {err: errors.New("exit 1")}}}
	if _, err := (Docker{Run: f.run}).Start(context.Background(), Spec{Image: "x", Ports: []int{80}}); err == nil {
		t.Fatal("no error")
	}
	last := f.calls[len(f.calls)-1]
	if !slices.Equal(last, []string{"rm", "-f", "-v", "abc"}) {
		t.Fatalf("calls = %v", f.calls)
	}
}

func TestStartRemovesWhatAFailedRunLeft(t *testing.T) {
	f := &fake{reply: map[string]call{"run": {err: errors.New("exit 125")}}}
	_, err := (Docker{Run: f.run, Name: func() string { return "redpact-x2" }}).Start(context.Background(), Spec{Image: "nope"})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v", err)
	}
	if last := f.calls[len(f.calls)-1]; !slices.Equal(last, []string{"rm", "-f", "-v", "redpact-x2"}) {
		t.Fatalf("calls = %v", f.calls)
	}
}

func TestStartPublishesOnEveryAddressForARemoteEngine(t *testing.T) {
	f := &fake{reply: map[string]call{"run": {stdout: "abc\n"}, "inspect": {stdout: "{}"}}}
	if _, err := (Docker{Run: f.run}).Start(context.Background(), Spec{Image: "x", Ports: []int{80}}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f.calls[0], "80") || slices.Contains(f.calls[0], "127.0.0.1::80") {
		t.Fatalf("run = %v", f.calls[0])
	}
}

func TestRunning(t *testing.T) {
	for _, tt := range []struct {
		out  string
		want bool
	}{{"true\n", true}, {"false\n", false}} {
		f := &fake{reply: map[string]call{"inspect": {stdout: tt.out}}}
		got, err := (Docker{Run: f.run}).Running(context.Background(), "abc")
		if err != nil || got != tt.want {
			t.Fatalf("%q: got %v, %v", tt.out, got, err)
		}
	}
}

func TestStartReusesSessionService(t *testing.T) {
	for _, state := range []string{"running", "exited"} {
		t.Run(state, func(t *testing.T) {
			labels := map[string]string{"redpact.home": "h", "redpact.checkout": "c", "redpact.worktree": "/wt", "redpact.service": "db", "redpact.kind": "service", "redpact.keep": "session", "redpact.spec": "spec"}
			up := false
			d := Docker{Run: func(_ context.Context, args ...string) ([]byte, []byte, error) {
				switch args[0] {
				case "ps":
					return []byte("abc"), nil, nil
				case "inspect":
					if args[1] == "--type" {
						return []byte(`[{"Id":"abc","State":{"Status":"` + state + `"},"Config":{"Labels":{"redpact.spec":"spec"}}}]`), nil, nil
					}
					return []byte(`{"6379/tcp":[{"HostPort":"55001"}]}`), nil, nil
				case "start":
					up = true
					return nil, nil, nil
				default:
					t.Fatalf("unexpected docker command %v", args)
					return nil, nil, nil
				}
			}}
			got, err := d.Start(context.Background(), Spec{Image: "redis", Labels: labels})
			if err != nil || got.ID != "abc" || got.Name != "redpact-h-c-db" || got.Ports[6379] != 55001 || up != (state == "exited") {
				t.Fatalf("got %+v, started=%v, err=%v", got, up, err)
			}
		})
	}
}
