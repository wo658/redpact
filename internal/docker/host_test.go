package docker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// fakeEnv builds an Env from a map of variables and a map of files.
func fakeEnv(vars map[string]string, files map[string]string) Env {
	return Env{
		Getenv: func(k string) string { return vars[k] },
		Home:   "/home/me",
		UID:    1000,
		ReadFile: func(p string) ([]byte, error) {
			if s, ok := files[p]; ok {
				return []byte(s), nil
			}
			return nil, fs.ErrNotExist
		},
	}
}

func metaPath(configDir, name string) string {
	sum := sha256.Sum256([]byte(name))
	return filepath.Join(configDir, "contexts", "meta", hex.EncodeToString(sum[:]), "meta.json")
}

func meta(name, host string) string {
	return fmt.Sprintf(`{"Name":%q,"Endpoints":{"docker":{"Host":%q}}}`, name, host)
}

// The sockets every machine is checked for, after DOCKER_HOST and the context.
var defaults = []Candidate{
	{Source: "default socket", Host: "unix:///var/run/docker.sock"},
	{Source: "Docker Desktop", Host: "unix:///home/me/.docker/run/docker.sock"},
	{Source: "Docker Desktop", Host: "unix:///home/me/.docker/desktop/docker.sock"},
	{Source: "rootless Docker", Host: "unix:///run/user/1000/docker.sock"},
	{Source: "Podman", Host: "unix:///run/user/1000/podman/podman.sock"},
	{Source: "Podman", Host: "unix:///run/podman/podman.sock"},
}

func TestCandidates(t *testing.T) {
	tests := []struct {
		name  string
		vars  map[string]string
		files map[string]string
		want  []Candidate
	}{
		{
			name: "nothing configured",
			want: defaults,
		},
		{
			name: "DOCKER_HOST comes first",
			vars: map[string]string{"DOCKER_HOST": "tcp://10.0.0.5:2375"},
			want: append([]Candidate{{Source: "DOCKER_HOST", Host: "tcp://10.0.0.5:2375"}}, defaults...),
		},
		{
			name: "DOCKER_HOST with TLS",
			vars: map[string]string{"DOCKER_HOST": "tcp://10.0.0.5:2376", "DOCKER_TLS_VERIFY": "1", "DOCKER_CERT_PATH": "/certs"},
			want: append([]Candidate{{Source: "DOCKER_HOST", Host: "tcp://10.0.0.5:2376", TLS: &TLS{Dir: "/certs", Verify: true}}}, defaults...),
		},
		{
			name: "current context from the config file",
			files: map[string]string{
				"/home/me/.docker/config.json":         `{"currentContext":"colima"}`,
				metaPath("/home/me/.docker", "colima"): meta("colima", "unix:///home/me/.colima/default/docker.sock"),
			},
			want: append([]Candidate{{Source: `context "colima"`, Host: "unix:///home/me/.colima/default/docker.sock"}}, defaults...),
		},
		{
			name: "DOCKER_CONTEXT overrides the config file",
			vars: map[string]string{"DOCKER_CONTEXT": "remote"},
			files: map[string]string{
				"/home/me/.docker/config.json":         `{"currentContext":"colima"}`,
				metaPath("/home/me/.docker", "remote"): meta("remote", "tcp://build:2375"),
			},
			want: append([]Candidate{{Source: `context "remote"`, Host: "tcp://build:2375"}}, defaults...),
		},
		{
			name: "DOCKER_CONFIG moves the config folder",
			vars: map[string]string{"DOCKER_CONFIG": "/etc/dock"},
			files: map[string]string{
				"/etc/dock/config.json":        `{"currentContext":"x"}`,
				metaPath("/etc/dock", "x"):     meta("x", "unix:///srv/x.sock"),
				"/home/me/.docker/config.json": `{"currentContext":"ignored"}`,
			},
			want: append([]Candidate{{Source: `context "x"`, Host: "unix:///srv/x.sock"}}, defaults...),
		},
		{
			name:  "the default context adds nothing",
			files: map[string]string{"/home/me/.docker/config.json": `{"currentContext":"default"}`},
			want:  defaults,
		},
		{
			name:  "a context without metadata is reported",
			files: map[string]string{"/home/me/.docker/config.json": `{"currentContext":"gone"}`},
			want:  append([]Candidate{{Source: `context "gone"`, Problem: "no metadata for this context"}}, defaults...),
		},
		{
			name:  "a broken config file is reported",
			files: map[string]string{"/home/me/.docker/config.json": `{`},
			want:  append([]Candidate{{Source: "docker config", Problem: "cannot read /home/me/.docker/config.json: unexpected end of JSON input"}}, defaults...),
		},
		{
			name: "XDG_RUNTIME_DIR sockets, without duplicates",
			vars: map[string]string{"XDG_RUNTIME_DIR": "/run/user/1000", "DOCKER_HOST": "unix:///var/run/docker.sock"},
			want: []Candidate{
				{Source: "DOCKER_HOST", Host: "unix:///var/run/docker.sock"},
				defaults[3], defaults[1], defaults[2], defaults[4], defaults[5],
			},
		},
		{
			name: "XDG_RUNTIME_DIR elsewhere",
			vars: map[string]string{"XDG_RUNTIME_DIR": "/tmp/rt"},
			want: []Candidate{
				defaults[0],
				{Source: "rootless Docker", Host: "unix:///tmp/rt/docker.sock"},
				defaults[1], defaults[2], defaults[3],
				{Source: "Podman", Host: "unix:///tmp/rt/podman/podman.sock"},
				defaults[4], defaults[5],
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Candidates(fakeEnv(tt.vars, tt.files))
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Candidates:\n got  %+v\n want %+v", got, tt.want)
			}
		})
	}
}

func TestCandidatesWithoutUID(t *testing.T) {
	env := fakeEnv(nil, nil)
	env.UID = -1
	for _, c := range Candidates(env) {
		if strings.Contains(c.Host, "/run/user/") {
			t.Errorf("no uid, yet got %s", c.Host)
		}
	}
}

func TestFind(t *testing.T) {
	up := map[string]bool{"unix:///home/me/.docker/run/docker.sock": true, "tcp://10.0.0.5:2375": true}
	ping := func(_ context.Context, h Host) error {
		if up[h.Addr] {
			return nil
		}
		return errors.New("connection refused")
	}

	t.Run("the first host that answers", func(t *testing.T) {
		got, err := Find(context.Background(), fakeEnv(nil, nil), "", ping)
		if err != nil {
			t.Fatalf("Find: %v", err)
		}
		want := Host{Source: "Docker Desktop", Addr: "unix:///home/me/.docker/run/docker.sock"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Find = %+v, want %+v", got, want)
		}
	})

	t.Run("an override is the only host tried", func(t *testing.T) {
		_, err := Find(context.Background(), fakeEnv(nil, nil), "unix:///srv/none.sock", ping)
		var u *UnavailableError
		if !errors.As(err, &u) {
			t.Fatalf("Find error = %v, want UnavailableError", err)
		}
		want := "no Docker host answered:\n  setting docker.host (unix:///srv/none.sock): connection refused"
		if err.Error() != want {
			t.Errorf("error:\n%s\nwant:\n%s", err, want)
		}
		got, err := Find(context.Background(), fakeEnv(nil, nil), "tcp://10.0.0.5:2375", ping)
		if err != nil || got.Addr != "tcp://10.0.0.5:2375" {
			t.Errorf("Find = %+v, %v", got, err)
		}
	})

	t.Run("every attempt is listed when none answers", func(t *testing.T) {
		files := map[string]string{"/home/me/.docker/config.json": `{"currentContext":"gone"}`}
		_, err := Find(context.Background(), fakeEnv(nil, files), "", func(context.Context, Host) error { return errors.New("refused") })
		var u *UnavailableError
		if !errors.As(err, &u) {
			t.Fatalf("Find error = %v, want UnavailableError", err)
		}
		lines := strings.Split(err.Error(), "\n")
		if lines[0] != "no Docker host answered:" || len(lines) != 1+1+len(defaults) {
			t.Fatalf("error:\n%s", err)
		}
		if lines[1] != `  context "gone": no metadata for this context` {
			t.Errorf("line 1 = %q", lines[1])
		}
		if lines[2] != "  default socket (unix:///var/run/docker.sock): refused" {
			t.Errorf("line 2 = %q", lines[2])
		}
	})
}

func TestPortHost(t *testing.T) {
	tests := []struct {
		addr string
		want string
	}{
		{addr: "unix:///var/run/docker.sock", want: "localhost"},
		{addr: "tcp://10.0.0.5:2375", want: "10.0.0.5"},
		{addr: "tcp://build.local:2376", want: "build.local"},
		{addr: "tcp://[::1]:2375", want: "::1"},
	}
	for _, tt := range tests {
		t.Run(tt.addr, func(t *testing.T) {
			if got := (Host{Addr: tt.addr}).PortHost(); got != tt.want {
				t.Errorf("PortHost = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPublished(t *testing.T) {
	tests := []struct {
		addr        string
		wantHost    string
		wantPublish string
	}{
		// A local engine publishes on loopback only.
		{addr: "", wantHost: "127.0.0.1", wantPublish: "127.0.0.1"},
		{addr: "unix:///var/run/docker.sock", wantHost: "127.0.0.1", wantPublish: "127.0.0.1"},
		// A remote engine publishes on every address, reached at its host.
		{addr: "tcp://10.0.0.5:2375", wantHost: "10.0.0.5", wantPublish: ""},
		{addr: "tcp://build.local:2376", wantHost: "build.local", wantPublish: ""},
	}
	for _, tt := range tests {
		t.Run(tt.addr, func(t *testing.T) {
			host, publish := (Host{Addr: tt.addr}).Published()
			if host != tt.wantHost || publish != tt.wantPublish {
				t.Errorf("Published = %q, %q; want %q, %q", host, publish, tt.wantHost, tt.wantPublish)
			}
		})
	}
}

// serve answers /_ping on a fresh unix socket with the given status.
func serve(t *testing.T, status int) string {
	t.Helper()
	// Unix socket paths are short on some systems; t.TempDir can be too long.
	dir, err := os.MkdirTemp("", "rp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "d.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_ping" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
		fmt.Fprint(w, "OK")
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { srv.Close() })
	return "unix://" + sock
}

func TestPing(t *testing.T) {
	ok := serve(t, http.StatusOK)
	failing := serve(t, http.StatusInternalServerError)
	tests := []struct {
		name    string
		addr    string
		wantErr string
	}{
		{name: "answers", addr: ok},
		{name: "server error", addr: failing, wantErr: "status 500"},
		{name: "no socket", addr: "unix:///nonexistent/d.sock", wantErr: "no such file"},
		{name: "ssh", addr: "ssh://me@build", wantErr: `scheme "ssh" is not supported`},
		{name: "named pipe", addr: "npipe:////./pipe/docker_engine", wantErr: `scheme "npipe" is not supported`},
		{name: "not a URL", addr: "/var/run/docker.sock", wantErr: "not a Docker host address"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Ping(context.Background(), Host{Addr: tt.addr})
			if tt.wantErr == "" {
				if err != nil {
					t.Errorf("Ping: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Ping error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

// TestFindOnThisMachine reports which host this machine uses. It skips when
// no Docker host answers, so it needs no Docker to pass.
func TestFindOnThisMachine(t *testing.T) {
	h, err := Find(context.Background(), FromOS(), "", Ping)
	if err != nil {
		t.Skipf("no Docker here: %v", err)
	}
	t.Logf("found %s at %s, ports on %s", h.Source, h.Addr, h.PortHost())
}
