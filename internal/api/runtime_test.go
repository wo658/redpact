package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/config"
)

func TestListen(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	busy := taken.Addr().(*net.TCPAddr).Port

	t.Run("free port", func(t *testing.T) {
		port := freePort(t)
		ln, err := Listen(port, true, &bytes.Buffer{})
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		if got := ln.Addr().(*net.TCPAddr).Port; got != port {
			t.Errorf("listening on %d, want %d", got, port)
		}
	})
	t.Run("default port taken gives way", func(t *testing.T) {
		var warn bytes.Buffer
		ln, err := Listen(busy, false, &warn)
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		if ln.Addr().(*net.TCPAddr).Port == busy {
			t.Fatal("listening on the taken port")
		}
		if !strings.Contains(warn.String(), "in use") {
			t.Errorf("warning = %q, want it to say the port is in use", warn.String())
		}
	})
	t.Run("chosen port taken fails", func(t *testing.T) {
		ln, err := Listen(busy, true, &bytes.Buffer{})
		if err == nil {
			ln.Close()
			t.Fatal("listen on a taken chosen port: err = nil")
		}
		if !strings.Contains(err.Error(), "runtime.port") {
			t.Errorf("err = %v, want it to name runtime.port", err)
		}
	})
}

func TestLockWait(t *testing.T) {
	tests := []struct {
		name string
		// hold keeps the lock taken; releaseAfter lets it go, 0 never.
		hold         bool
		releaseAfter time.Duration
		wait         time.Duration
		cancel       bool
		wantErr      error
	}{
		{name: "free", wait: time.Second},
		{name: "released while waiting", hold: true, releaseAfter: 100 * time.Millisecond, wait: 5 * time.Second},
		{name: "still held when the wait ends", hold: true, wait: 100 * time.Millisecond, wantErr: ErrLocked},
		{name: "cancelled", hold: true, wait: 5 * time.Second, cancel: true, wantErr: context.Canceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			if tt.hold {
				release, err := Lock(home)
				if err != nil {
					t.Fatal(err)
				}
				if tt.releaseAfter > 0 {
					time.AfterFunc(tt.releaseAfter, release)
				} else {
					t.Cleanup(release)
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tt.cancel {
				cancel()
			}
			release, err := LockWait(ctx, home, tt.wait)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("LockWait err = %v, want %v", err, tt.wantErr)
			}
			if err != nil {
				if errors.Is(err, ErrLocked) && !strings.Contains(err.Error(), "runtime.json") {
					t.Errorf("err = %v, want it to point at runtime.json", err)
				}
				return
			}
			release()
		})
	}
}

// portSettings is a config.json that fixes the runtime's port.
type portSettings struct{ port int }

func (p portSettings) Local() (config.Local, error) {
	return config.Local{RuntimePort: p.port}, nil
}

func (portSettings) LoadEnv(string) (map[string]string, error) { return nil, nil }

type closeFunc func()

func (f closeFunc) Close() { f() }

func TestRun(t *testing.T) {
	tests := []struct {
		name string
		// stop ends the running runtime.
		stop          func(ctx context.CancelFunc, client Client, started Started) error
		wantRunsEnded bool
		wantSpawn     bool
	}{
		{
			name: "shutdown keeps runs",
			stop: func(_ context.CancelFunc, c Client, _ Started) error {
				return c.Shutdown(context.Background())
			},
		},
		{
			name: "signal stops runs",
			stop: func(cancel context.CancelFunc, _ Client, _ Started) error {
				cancel()
				return nil
			},
			wantRunsEnded: true,
		},
		{
			name: "restart spawns once unlocked",
			stop: func(_ context.CancelFunc, _ Client, s Started) error {
				s.Restart()
				return nil
			},
			wantSpawn: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var (
				closed   []string
				runsErr  error
				released bool
				started  = make(chan Started, 1)
				spawned  bool
				spawnErr error
			)
			rt := Runtime{
				Home:     home,
				Settings: portSettings{freePort(t)},
				Log:      io.Discard,
				Build: func(_ context.Context, s Started) (Built, error) {
					started <- s
					return Built{
						Config:     Config{Version: "1.2.3", Token: token},
						Questions:  closeFunc(func() { closed = append(closed, "questions") }),
						Deliveries: closeFunc(func() { closed = append(closed, "deliveries") }),
						Runs: closeFunc(func() {
							closed = append(closed, "runs")
							runsErr = s.Runs.Err()
						}),
						Release: func() { released = true },
					}, nil
				},
				Spawn: func() error {
					spawned = true
					// The replacement takes the lock and writes its own
					// runtime.json, so both must be free by now.
					release, err := Lock(home)
					if err != nil {
						spawnErr = err
						return nil
					}
					release()
					if _, err := ReadInfo(home); !errors.Is(err, fs.ErrNotExist) {
						spawnErr = errors.New("runtime.json is still there")
					}
					return nil
				},
			}
			done := make(chan error, 1)
			go func() { done <- Run(ctx, rt) }()

			var s Started
			select {
			case s = <-started:
			case err := <-done:
				t.Fatalf("Run returned %v before building", err)
			case <-time.After(10 * time.Second):
				t.Fatal("Build was not called")
			}
			info := awaitInfo(t, home)
			if info.Version != "1.2.3" || info.Token != token {
				t.Fatalf("runtime.json = %+v", info)
			}
			if err := tt.stop(cancel, clientFor(info), s); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("Run = %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("Run did not return")
			}

			if want := []string{"questions", "deliveries", "runs"}; strings.Join(closed, ",") != strings.Join(want, ",") {
				t.Errorf("closed %v, want %v", closed, want)
			}
			if (runsErr != nil) != tt.wantRunsEnded {
				t.Errorf("runs context at close = %v, want ended %v", runsErr, tt.wantRunsEnded)
			}
			if !released {
				t.Error("what Build started was not released")
			}
			if spawned != tt.wantSpawn {
				t.Errorf("spawned = %v, want %v", spawned, tt.wantSpawn)
			}
			if spawnErr != nil {
				t.Errorf("at spawn: %v", spawnErr)
			}
			if _, err := ReadInfo(home); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("runtime.json after Run: err = %v, want it removed", err)
			}
		})
	}
}

func TestRunRefusesAnUnusablePort(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	home := t.TempDir()
	built := false
	err = Run(context.Background(), Runtime{
		Home:     home,
		Settings: portSettings{taken.Addr().(*net.TCPAddr).Port},
		Log:      io.Discard,
		Build:    func(context.Context, Started) (Built, error) { built = true; return Built{}, nil },
	})
	if err == nil || !strings.Contains(err.Error(), "runtime.port") {
		t.Fatalf("Run = %v, want the port refused", err)
	}
	if built {
		t.Error("Build ran without a port")
	}
	// The lock is let go on the way out.
	release, err := Lock(home)
	if err != nil {
		t.Fatalf("lock after Run: %v", err)
	}
	release()
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func awaitInfo(t *testing.T, home string) Info {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if info, err := ReadInfo(home); err == nil {
			return info
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("runtime.json did not appear")
	return Info{}
}
