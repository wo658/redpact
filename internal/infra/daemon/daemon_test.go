package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/evidence"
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
}

func startRuntime(t *testing.T, home, version string) *fakeRuntime {
	t.Helper()
	f := &fakeRuntime{home: home, version: version}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			return
		}
		fmt.Fprintf(w, `{"version":%q}`, f.version)
	})
	mux.HandleFunc("POST /api/shutdown", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.stopped = true
		f.mu.Unlock()
		os.Remove(filepath.Join(home, "runtime.json"))
		w.WriteHeader(202)
		go f.CloseClientConnections()
	})
	mux.HandleFunc("POST /api/runs", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&f.posted)
		if f.posted["dir"] == "/bad" {
			w.WriteHeader(422)
			fmt.Fprint(w, `{"error":{"code":"settings_invalid","message":"bad settings"}}`)
			return
		}
		w.WriteHeader(202)
		_ = json.NewEncoder(w).Encode(evidence.Run{Info: evidence.Info{ID: "r1", Status: evidence.Queued}})
	})
	mux.HandleFunc("GET /api/runs/r1", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(f.run)
	})
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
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
}

func TestTest(t *testing.T) {
	home := t.TempDir()
	rt := startRuntime(t, home, "v1")
	rt.events = []evidence.Event{
		{Type: evidence.RunQueued, RunID: "r1"},
		{Type: evidence.TestLog, RunID: "r1", Text: "hello\n"},
		{Type: evidence.RunFinished, RunID: "r1", Result: "passed"},
	}
	rt.run = evidence.Run{Info: evidence.Info{ID: "r1", Status: evidence.Finished, Result: evidence.Passed}}
	client, err := Connector{Home: home, Version: "v1"}.Connect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var seen []evidence.EventType
	run, err := client.Test(context.Background(), "/wt", []string{"unit"}, config.Change, []string{"PATH=/bin"}, func(e evidence.Event) {
		seen = append(seen, e.Type)
	})
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	if run.ID != "r1" || run.Result != evidence.Passed {
		t.Fatalf("run = %+v, want the finished run", run.Info)
	}
	if want := []evidence.EventType{evidence.RunQueued, evidence.TestLog, evidence.RunFinished}; !reflect.DeepEqual(seen, want) {
		t.Fatalf("events = %v, want %v", seen, want)
	}
	if rt.posted["dir"] != "/wt" || rt.posted["scope"] != "change" || !reflect.DeepEqual(rt.posted["env"], []any{"PATH=/bin"}) {
		t.Fatalf("posted %v, want dir, scope and env", rt.posted)
	}
	if got := client.Link("r1"); got != "http://"+client.Addr+"/#/runs/r1" {
		t.Fatalf("Link = %q", got)
	}

	_, err = client.Test(context.Background(), "/bad", nil, config.Change, nil, nil)
	var derr *Error
	if !errors.As(err, &derr) || derr.Code != "settings_invalid" || derr.Message != "bad settings" {
		t.Fatalf("err = %v, want the API error", err)
	}
}

func TestTestFallsBackToPolling(t *testing.T) {
	home := t.TempDir()
	rt := startRuntime(t, home, "v1")
	// The stream never says run.finished, but the run is done.
	rt.events = []evidence.Event{{Type: evidence.RunQueued, RunID: "r1"}}
	rt.run = evidence.Run{Info: evidence.Info{ID: "r1", Status: evidence.Finished}}
	client, _ := Connector{Home: home, Version: "v1"}.Connect(context.Background())
	client.Poll = 10 * time.Millisecond
	run, err := client.Test(context.Background(), "/wt", nil, config.Change, nil, func(evidence.Event) {})
	if err != nil || run.Status != evidence.Finished {
		t.Fatalf("Test = %+v, %v; want the finished run", run.Info, err)
	}
}

func TestOpenURLUsesASignInCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/sign-in-codes" || r.Header.Get("Authorization") != "Bearer tok" {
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
