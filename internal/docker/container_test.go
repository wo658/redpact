package docker

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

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

// at is the engine at addr.
func at(addr string) func(context.Context) (Host, error) {
	return func(context.Context) (Host, error) { return Host{Addr: addr}, nil }
}

func hasPair(args []string, flag, val string) bool {
	for i := range len(args) - 1 {
		if args[i] == flag && args[i+1] == val {
			return true
		}
	}
	return false
}

func TestStart(t *testing.T) {
	inspect := `{"3306/tcp":[{"HostIp":"127.0.0.1","HostPort":"55001"}],"33060/tcp":null,"8080/tcp":[{"HostIp":"127.0.0.1","HostPort":"55002"}]}`
	tests := []struct {
		name    string
		network string
	}{
		{"on the default network", ""},
		{"on a run's network", "redpact-h"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fake{reply: map[string]call{"run": {stdout: "abc123\n"}, "inspect": {stdout: inspect}}}
			d := Docker{Run: f.run, Name: func() string { return "redpact-x1" }}
			got, err := d.Start(context.Background(), Spec{
				Image: "mysql:8.4", Command: []string{"--max-connections=50"}, Env: map[string]string{"B": "2", "A": "1"},
				Ports: []int{3306, 8080}, Labels: map[string]string{"redpact.home": "h"}, Network: tt.network,
				Mounts: []config.Mount{{Source: "/repo/db", Target: "/init", ReadOnly: true}, {Source: "/repo/conf", Target: "/conf"}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != "abc123" || got.Name != "redpact-x1" || got.Host != "127.0.0.1" || !maps.Equal(got.Ports, map[int]int{3306: 55001, 8080: 55002}) {
				t.Fatalf("started %+v", got)
			}
			args := f.calls[0]
			if args[0] != "run" || !slices.Contains(args, "-d") {
				t.Fatalf("run args = %v", args)
			}
			for _, pair := range [][2]string{
				{"--name", "redpact-x1"},
				{"--label", "redpact.home=h"},
				{"-e", "A=1"},
				{"-e", "B=2"},
				{"-p", "127.0.0.1::3306"},
				{"-p", "127.0.0.1::8080"},
				{"--mount", "type=bind,source=/repo/db,target=/init,readonly"},
				{"--mount", "type=bind,source=/repo/conf,target=/conf"},
			} {
				if !hasPair(args, pair[0], pair[1]) {
					t.Errorf("run args %v missing %s %s", args, pair[0], pair[1])
				}
			}
			if tt.network != "" {
				if !hasPair(args, "--network", tt.network) {
					t.Errorf("run args %v missing --network %s", args, tt.network)
				}
			} else if slices.Contains(args, "--network") {
				t.Errorf("run args %v unexpectedly set --network", args)
			}
			sep := slices.Index(args, "--")
			if sep < 0 || !slices.Equal(args[sep+1:], []string{"mysql:8.4", "--max-connections=50"}) {
				t.Fatalf("run args %v missing image/command after --", args)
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
	got, err := (Docker{Run: f.run, Engine: at("tcp://build:2375")}).Start(context.Background(), Spec{Image: "x", Ports: []int{80}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Host != "build" {
		t.Errorf("ports are reached at %q, want build", got.Host)
	}
	if !slices.Contains(f.calls[0], "80") || slices.Contains(f.calls[0], "127.0.0.1::80") {
		t.Fatalf("run = %v", f.calls[0])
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

func TestStartIdlePublishesPorts(t *testing.T) {
	tests := []struct {
		name string
		addr string
		want string
	}{
		{name: "a remote engine", addr: "tcp://build:2375", want: "-p 8080"},
		{name: "a local engine", addr: "unix:///d.sock", want: "-p 127.0.0.1::8080"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var created string
			d := Docker{Engine: at(tt.addr), Run: func(_ context.Context, args ...string) ([]byte, []byte, error) {
				if args[0] == "create" {
					created = strings.Join(args, " ")
				}
				return []byte("abc\n"), nil, nil
			}}
			if _, err := d.StartIdle(context.Background(), IdleSpec{Name: "n", Image: "img", Ports: []int{8080}}); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(created, tt.want+" ") {
				t.Fatalf("create = %q, want %q in it", created, tt.want)
			}
		})
	}
}

// sessionEngine is a docker command that lists containers by their labels
// and records what is removed and made.
func sessionEngine(t *testing.T, containers map[string]map[string]string) (Docker, *[]string) {
	t.Helper()
	did := &[]string{}
	return Docker{Run: func(_ context.Context, args ...string) ([]byte, []byte, error) {
		switch args[0] {
		case "ps":
			var ids []string
			for id, labels := range containers {
				match := true
				for _, arg := range args {
					if k, v, ok := strings.Cut(strings.TrimPrefix(arg, "label="), "="); ok && strings.HasPrefix(k, "redpact.") && labels[k] != v {
						match = false
					}
				}
				if match {
					ids = append(ids, id)
				}
			}
			slices.Sort(ids)
			return []byte(strings.Join(ids, "\n")), nil, nil
		case "inspect":
			if args[1] != "--type" {
				return []byte("{}"), nil, nil
			}
			var out []map[string]any
			for _, id := range args[3:] {
				out = append(out, map[string]any{"Id": id, "State": map[string]string{"Status": "running"}, "Config": map[string]any{"Labels": containers[id]}})
			}
			data, err := json.Marshal(out)
			return data, nil, err
		case "rm":
			id := args[len(args)-1]
			delete(containers, id)
			*did = append(*did, "rm "+id)
		case "create":
			*did = append(*did, "create")
			return []byte("new"), nil, nil
		}
		return nil, nil, nil
	}}, did
}

func kept(checkout, kind, service string) map[string]string {
	return map[string]string{LabelHome: "h", LabelCheckout: checkout, LabelWorktree: "/wt", LabelKind: kind, LabelService: service, LabelKeep: "session", LabelSpec: "one"}
}

// An app never outlives the services it was started with, whoever removes
// them.
func TestSessionServicesTakeTheAppWithThem(t *testing.T) {
	tests := []struct {
		name string
		do   func(d Docker) error
		want []string
	}{
		{name: "removed", want: []string{"rm db", "rm app"}, do: func(d Docker) error {
			return d.RemoveSessionServices(context.Background(), "h", "c", "db")
		}},
		{name: "replaced for a changed spec", want: []string{"rm db", "rm app", "create"}, do: func(d Docker) error {
			spec := Spec{Image: "x", Labels: kept("c", KindService, "db")}
			spec.Labels[LabelSpec] = "two"
			_, err := d.Start(context.Background(), spec)
			return err
		}},
		{name: "reused", do: func(d Docker) error {
			_, err := d.Start(context.Background(), Spec{Image: "x", Labels: kept("c", KindService, "db")})
			return err
		}},
		{name: "one more service", want: []string{"create"}, do: func(d Docker) error {
			_, err := d.Start(context.Background(), Spec{Image: "x", Labels: kept("c", KindService, "redis")})
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, did := sessionEngine(t, map[string]map[string]string{
				"app": kept("c", KindApp, ""), "db": kept("c", KindService, "db"), "ws": kept("c", KindWorkspace, ""),
				"other": kept("c2", KindApp, ""),
			})
			if err := tt.do(d); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(*did, tt.want) {
				t.Fatalf("docker did %v, want %v", *did, tt.want)
			}
		})
	}
}

// An app whose container was made while the services went must go too, and
// the order lets one being built see why it was removed.
func TestRemoveSessionServicesLooksForTheAppLast(t *testing.T) {
	containers := map[string]map[string]string{"db": kept("c", KindService, "db")}
	d, did := sessionEngine(t, containers)
	run := d.Run
	d.Run = func(ctx context.Context, args ...string) ([]byte, []byte, error) {
		if args[0] == "rm" && args[len(args)-1] == "db" {
			containers["app"] = kept("c", KindApp, "")
		}
		return run(ctx, args...)
	}
	if err := d.RemoveSessionServices(context.Background(), "h", "c", "db"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"rm db", "rm app"}; !slices.Equal(*did, want) {
		t.Fatalf("docker did %v, want %v", *did, want)
	}
}

// A stop of the app may be removing its container already, which docker
// refuses to do twice; that must not fail a test run.
func TestRemoveSessionServicesWhileTheAppIsBeingRemoved(t *testing.T) {
	for _, stuck := range []bool{false, true} {
		containers := map[string]map[string]string{"app": kept("c", KindApp, ""), "db": kept("c", KindService, "db")}
		d, did := sessionEngine(t, containers)
		run, tries := d.Run, 0
		d.Run = func(ctx context.Context, args ...string) ([]byte, []byte, error) {
			if args[0] == "rm" && args[len(args)-1] == "app" {
				tries++
				if !stuck {
					delete(containers, "app")
				}
				return nil, []byte("removal of container app is already in progress"), errors.New("exit 1")
			}
			return run(ctx, args...)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
		if !stuck {
			ctx = context.Background()
		}
		err := d.RemoveSessionServices(ctx, "h", "c", "db")
		cancel()
		if stuck && (err == nil || !strings.Contains(err.Error(), "in progress") || !slices.Equal(*did, []string{"rm db"})) {
			t.Errorf("an app that stays: %v, did %v; want the refusal", err, *did)
		}
		if !stuck && (err != nil || !slices.Equal(*did, []string{"rm db"}) || tries != 1) {
			t.Errorf("an app that goes: %v, did %v after %d tries", err, *did, tries)
		}
	}
}
