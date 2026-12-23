package runner

import (
	"context"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/checkout"
	"github.com/wo658/redpact/internal/evidence"
)

// fakePorts keeps ports in memory and stands in for the machine's: busy
// ones cannot be opened.
type fakePorts struct {
	mu            sync.Mutex
	chosen, saved map[string]int
	busy          map[int]bool
	open          map[int]bool
}

func (p *fakePorts) Chosen() (map[string]int, error) { return p.chosen, nil }

func (p *fakePorts) Saved() (map[string]int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return maps.Clone(p.saved), nil
}

func (p *fakePorts) Save(id string, port int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.saved[id] = port
	return nil
}

func (p *fakePorts) listen(port int) (net.Listener, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.busy[port] || p.open[port] {
		return nil, errors.New("address already in use")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p.open[port] = true
	return &fakeListener{Listener: ln, closed: func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		delete(p.open, port)
	}}, nil
}

func (p *fakePorts) opened() map[int]bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return maps.Clone(p.open)
}

type fakeListener struct {
	net.Listener
	closed func()
}

func (l *fakeListener) Close() error {
	l.closed()
	return l.Listener.Close()
}

func TestBaseAppAddress(t *testing.T) {
	id := evidence.RepoID("/src/app")
	tests := []struct {
		name      string
		chosen    map[string]int
		saved     map[string]int
		busy      []int
		wantURL   string // "" means any port of the range
		wantSaved int    // 0 means the port of the URL
		wantFail  string
	}{
		{name: "the first start picks a port and saves it"},
		{name: "a saved port is used again", saved: map[string]int{id: 23700}, wantURL: "http://127.0.0.1:23700"},
		{name: "a busy saved port gives way for now", saved: map[string]int{id: 23700}, busy: []int{23700}, wantSaved: 23700},
		{name: "a chosen port wins over the saved one", chosen: map[string]int{"/src/app": 4100},
			saved: map[string]int{id: 23700}, wantURL: "http://127.0.0.1:4100", wantSaved: 23700},
		{name: "a busy chosen port is not replaced", chosen: map[string]int{"/src/app": 4100}, busy: []int{4100},
			wantFail: "cannot open port 4100, which config.json sets for this app"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newBaseFixture()
			f.ports.chosen, f.ports.saved = tt.chosen, map[string]int{}
			maps.Copy(f.ports.saved, tt.saved)
			for _, p := range tt.busy {
				f.ports.busy[p] = true
			}
			got, err := f.apps.Start(context.Background(), "/wt/feature")
			if err != nil {
				t.Fatal(err)
			}
			if tt.wantFail != "" {
				if got.State != checkout.BaseAppStateFailed || !strings.HasPrefix(got.Detail, tt.wantFail) {
					t.Fatalf("Start = %+v, want failed with %q", got, tt.wantFail)
				}
				if len(f.engine.specs) != 0 {
					t.Error("started a container for an app without an address")
				}
				return
			}
			opened := f.ports.opened()
			if len(opened) != 1 {
				t.Fatalf("open ports = %v, want one", opened)
			}
			var port int
			for port = range opened {
			}
			if want := baseAppURL(port); got.URL != want || (tt.wantURL != "" && got.URL != tt.wantURL) {
				t.Fatalf("URL = %q, want %q at open port %d", got.URL, tt.wantURL, port)
			}
			if tt.wantURL == "" && (port < firstAppPort || port >= firstAppPort+appPorts || port == 23700) {
				t.Errorf("port = %d, want another one of the range", port)
			}
			want := tt.wantSaved
			if want == 0 {
				want = port
			}
			if f.ports.saved[id] != want {
				t.Errorf("saved = %v, want %d", f.ports.saved, want)
			}
		})
	}
}

// An app that is stopped keeps its port, so no other repository gets it.
func TestBaseAppAddressLeavesOtherReposPorts(t *testing.T) {
	f := newBaseFixture()
	f.ports.saved = map[string]int{}
	for p := firstAppPort; p < firstAppPort+appPorts-2; p++ {
		f.ports.saved[baseAppURL(p)] = p
	}
	f.ports.chosen = map[string]int{"/src/other": firstAppPort + appPorts - 2}
	got, _ := f.apps.Start(context.Background(), "/wt/feature")
	if want := baseAppURL(firstAppPort + appPorts - 1); got.URL != want {
		t.Fatalf("URL = %q (%s), want the one port left, %s", got.URL, got.Detail, want)
	}
}

func TestBaseAppAddressCloses(t *testing.T) {
	ctx := context.Background()
	f := newBaseFixture()
	first, _ := f.apps.Start(ctx, "/wt/feature")
	if _, err := f.apps.Stop(ctx, "/wt/feature"); err != nil {
		t.Fatal(err)
	}
	if open := f.ports.opened(); len(open) != 0 {
		t.Errorf("open after Stop = %v", open)
	}
	again, _ := f.apps.Start(ctx, "/wt/feature")
	if again.URL != first.URL || again.URL == "" {
		t.Errorf("URL after a restart = %q, want %q", again.URL, first.URL)
	}
	// The next runtime needs the port as soon as this one lets go.
	f.apps.Close()
	if open := f.ports.opened(); len(open) != 0 {
		t.Errorf("open after Close = %v", open)
	}
	f.refs.move("/src/app", "c2")
	f.apps.Follow(ctx)
	if open := f.ports.opened(); len(open) != 0 {
		t.Errorf("opened after Close = %v", open)
	}
}

func TestFrontPassesConnectionsToTheAppItPointsAt(t *testing.T) {
	serve := func(body string) *httptest.Server {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			in, _ := io.ReadAll(r.Body)
			_, _ = io.WriteString(w, body+string(in))
		}))
		t.Cleanup(srv.Close)
		return srv
	}
	v1, v2 := serve("v1 "), serve("v2 ")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	f := newFront(ln, port)
	defer f.close()
	client := http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	post := func() (string, error) {
		resp, err := client.Post(baseAppURL(port), "text/plain", strings.NewReader("hello"))
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		return string(data), err
	}
	if got, err := post(); err == nil {
		t.Errorf("without an app: %q, want a closed connection", got)
	}
	for _, tt := range []struct {
		srv  *httptest.Server
		want string
	}{{v1, "v1 hello"}, {v2, "v2 hello"}} {
		f.point(tt.srv.Listener.Addr().String())
		if got, err := post(); err != nil || got != tt.want {
			t.Errorf("got %q, %v; want %q", got, err, tt.want)
		}
	}
}

func TestListenLocalRefusesAPortInUse(t *testing.T) {
	// A listener on every address does not stop another on 127.0.0.1 from
	// opening on macOS, which would take the first one's connections.
	for _, addr := range []string{"127.0.0.1:0", ":0"} {
		ln, err := net.Listen("tcp4", addr)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := listenLocal(ln.Addr().(*net.TCPAddr).Port); err == nil {
			_ = got.Close()
			t.Errorf("opened the port of a listener on %s", addr)
		}
		_ = ln.Close()
	}
}
