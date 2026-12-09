package cli

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/api"
)

func TestRuntimeOpenerSignsTheBrowserIn(t *testing.T) {
	runtime := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/signInCodes" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"code": "one time"}`))
	}))
	defer runtime.Close()
	addr := strings.TrimPrefix(runtime.URL, "http://")
	var opened string
	var log bytes.Buffer
	o := RuntimeOpener{
		Connect: func(context.Context) (api.Client, error) { return api.Client{Addr: addr, Token: "t"}, nil },
		Browse: func(_ context.Context, link string) error {
			opened = link
			return nil
		},
		Log: &log,
	}
	if err := o.Open(context.Background()); err != nil {
		t.Fatal(err)
	}
	if want := "http://" + addr + "/?code=one+time"; opened != want {
		t.Fatalf("opened %q, want %q", opened, want)
	}
	if want := "redpact: opening http://" + addr + "/\n"; log.String() != want {
		t.Fatalf("log = %q, want %q", log.String(), want)
	}
}

func TestRuntimeOpenerStopsWithoutARuntime(t *testing.T) {
	down := errors.New("no runtime is running")
	o := RuntimeOpener{
		Connect: func(context.Context) (api.Client, error) { return api.Client{}, down },
		Browse: func(context.Context, string) error {
			t.Error("a browser was opened")
			return nil
		},
		Log: &bytes.Buffer{},
	}
	if err := o.Open(context.Background()); !errors.Is(err, down) {
		t.Fatalf("Open = %v, want %v", err, down)
	}
}
