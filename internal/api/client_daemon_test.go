package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
)

func TestLock(t *testing.T) {
	home := t.TempDir()
	release, err := Lock(home)
	if err != nil {
		t.Fatalf("Lock: %v", err)
	}
	if _, err := Lock(home); !errors.Is(err, ErrLocked) {
		t.Fatalf("second Lock: err = %v, want %v", err, ErrLocked)
	}
	release()
	again, err := Lock(home)
	if err != nil {
		t.Fatalf("Lock after release: %v", err)
	}
	again()
}

func TestInfoFile(t *testing.T) {
	home := t.TempDir()
	if _, err := ReadInfo(home); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ReadInfo without a runtime: err = %v, want not exist", err)
	}
	info := Info{Version: "1", PID: 42, Addr: "127.0.0.1:1", Token: "t", StartedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
	if err := WriteInfo(home, info); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(filepath.Join(home, "runtime.json"))
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("runtime.json mode = %v, want 0600 because it holds the token", st.Mode().Perm())
	}
	got, err := ReadInfo(home)
	if err != nil || got != info {
		t.Fatalf("ReadInfo = %+v, %v; want %+v", got, err, info)
	}
	RemoveInfo(home, 7)
	if _, err := ReadInfo(home); err != nil {
		t.Fatal("RemoveInfo removed another runtime's file")
	}
	RemoveInfo(home, 42)
	if _, err := ReadInfo(home); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("runtime.json still there after RemoveInfo: %v", err)
	}
}

// fakeRuntime is a minimal runtime API.
type fakeRuntime struct {
	*httptest.Server
	home    string
	version string
	mu      sync.Mutex
	stopped bool
	posted  map[string]any
	run     evidence.Run
	events  []evidence.Event
	// planned is the last plan request; passthrough is what the plan
	// names.
	planned     TestRequest
	passthrough []string
}

func startRuntime(t *testing.T, home, version string) *fakeRuntime {
	t.Helper()
	f := &fakeRuntime{home: home, version: version}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/runtime", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			return
		}
		fmt.Fprintf(w, `{"version":%q}`, f.version)
	})
	mux.HandleFunc("POST /api/v1/runtime:shutdown", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.stopped = true
		f.mu.Unlock()
		os.Remove(filepath.Join(home, "runtime.json"))
		w.WriteHeader(202)
		go f.CloseClientConnections()
	})
	// Every absolute folder but /tmp is a worktree; its checkout ID is
	// the folder without slashes.
	mux.HandleFunc("POST /api/v1/checkouts", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Dir string `json:"dir"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Dir == "/tmp" {
			w.WriteHeader(400)
			fmt.Fprint(w, `{"error":{"code":"not_repository","message":"no git repository at /tmp"}}`)
			return
		}
		if req.Dir == "/nogit" {
			w.WriteHeader(503)
			fmt.Fprint(w, `{"error":{"code":"git_missing","message":"git cannot run"}}`)
			return
		}
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(evidence.Checkout{ID: strings.ReplaceAll(req.Dir, "/", ""), Path: req.Dir})
	})
	resource(mux, "/api/v1/checkouts/{id}", map[string]http.HandlerFunc{"POST :planTests": func(w http.ResponseWriter, r *http.Request) {
		f.planned = TestRequest{}
		_ = json.NewDecoder(r.Body).Decode(&f.planned)
		f.planned.Dir = "/" + r.PathValue("id")
		if f.planned.Dir == "/unset" {
			w.WriteHeader(422)
			fmt.Fprint(w, `{"passthrough":null,"refused":{"ok":false,"error":{"code":"not_setup","message":"no settings"},"next":{"guide":"Set it up."}}}`)
			return
		}
		_ = json.NewEncoder(w).Encode(TestPlan{Passthrough: append([]string{}, f.passthrough...)})
	}})
	mux.HandleFunc("POST /api/v1/checkouts/{id}/runs", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&f.posted)
		f.posted["checkout"] = r.PathValue("id")
		if f.posted["checkout"] == "bad" {
			w.WriteHeader(422)
			fmt.Fprint(w, `{"error":{"code":"settings_invalid","message":"bad settings"}}`)
			return
		}
		w.WriteHeader(202)
		_ = json.NewEncoder(w).Encode(evidence.Run{Info: evidence.Info{ID: "r1", Status: evidence.StatusQueued}})
	})
	mux.HandleFunc("GET /api/v1/runs/r1", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(f.run)
	})
	mux.HandleFunc("GET /api/v1/runs/r1/testOutput", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(TestAnswer(f.run, "LINK", config.Report{}))
	})
	mux.HandleFunc("GET /api/v1/events", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("run") != "r1" || r.Header.Get("Last-Event-ID") != "0" {
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, ": connected\n\n")
		for i, e := range f.events {
			data, _ := json.Marshal(e)
			fmt.Fprintf(w, "id: %d\ndata: %s\n\n", i+1, data)
		}
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	addr := strings.TrimPrefix(f.URL, "http://")
	if err := WriteInfo(home, Info{Version: version, PID: os.Getpid(), Addr: addr, Token: "tok"}); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestConnect(t *testing.T) {
	ctx := context.Background()

	t.Run("uses a running runtime", func(t *testing.T) {
		home := t.TempDir()
		startRuntime(t, home, "v1")
		c := Connector{Home: home, Version: "v1", Spawn: func() error { t.Fatal("spawned a second runtime"); return nil }}
		if _, err := c.Connect(ctx); err != nil {
			t.Fatalf("Connect: %v", err)
		}
	})

	t.Run("starts one when absent", func(t *testing.T) {
		home := t.TempDir()
		spawned := 0
		c := Connector{Home: home, Version: "v1", Spawn: func() error {
			spawned++
			go func() {
				time.Sleep(20 * time.Millisecond)
				startRuntime(t, home, "v1")
			}()
			return nil
		}}
		client, err := c.Connect(ctx)
		if err != nil || spawned != 1 || client.Token != "tok" {
			t.Fatalf("Connect = %+v, %v after %d spawns; want one spawn", client, err, spawned)
		}
	})

	t.Run("replaces a stale runtime file", func(t *testing.T) {
		home := t.TempDir()
		if err := WriteInfo(home, Info{Version: "v1", Addr: "127.0.0.1:1", Token: "tok"}); err != nil {
			t.Fatal(err)
		}
		c := Connector{Home: home, Version: "v1", Spawn: func() error {
			startRuntime(t, home, "v1")
			return nil
		}}
		if _, err := c.Connect(ctx); err != nil {
			t.Fatalf("Connect: %v", err)
		}
	})

	t.Run("restarts on a version mismatch", func(t *testing.T) {
		home := t.TempDir()
		old := startRuntime(t, home, "v0")
		c := Connector{Home: home, Version: "v1", Spawn: func() error {
			startRuntime(t, home, "v1")
			return nil
		}}
		if _, err := c.Connect(ctx); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		if !old.stopped {
			t.Fatal("the old runtime was not asked to stop")
		}
	})

	t.Run("mismatch that does not go away", func(t *testing.T) {
		home := t.TempDir()
		startRuntime(t, home, "v0")
		c := Connector{Home: home, Version: "v1", StopTimeout: 50 * time.Millisecond, Spawn: func() error {
			startRuntime(t, home, "v0")
			return nil
		}}
		_, err := c.Connect(ctx)
		var derr *Error
		if !errors.As(err, &derr) || derr.Code != "runtime_mismatch" {
			t.Fatalf("err = %v, want runtime_mismatch", err)
		}
	})

	// A runtime that no longer answers but still holds the lock keeps the
	// new one from starting: the user has to stop it, which is no bug.
	t.Run("a runtime that holds the lock without answering", func(t *testing.T) {
		tests := []struct {
			name   string
			locked bool
			want   string
		}{
			{name: "lock held", locked: true, want: "runtime_mismatch"},
			{name: "lock free", locked: false, want: "internal"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				home := t.TempDir()
				if tt.locked {
					release, err := Lock(home)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(release)
				}
				c := Connector{Home: home, Version: "v1", StartTimeout: 50 * time.Millisecond, Spawn: func() error { return nil }}
				_, err := c.Connect(ctx)
				var derr *Error
				if !errors.As(err, &derr) || derr.Code != tt.want {
					t.Fatalf("err = %v, want %s", err, tt.want)
				}
			})
		}
	})
}

func TestOpenURLUsesASignInCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/signInCodes" || r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"code":"c0de"}`))
	}))
	defer srv.Close()
	c := Client{Addr: strings.TrimPrefix(srv.URL, "http://"), Token: "tok"}
	got, err := c.OpenURL(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := srv.URL + "/?code=c0de"; got != want {
		t.Fatalf("OpenURL = %q, want %q", got, want)
	}
	if strings.Contains(got, "tok") {
		t.Fatalf("OpenURL %q holds the token", got)
	}
}
