package runner

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestFreePortCanBeListenedOn(t *testing.T) {
	p, err := PortChecker{}.FreePort()
	if err != nil || p <= 0 {
		t.Fatalf("port %d, %v", p, err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(p))
	if err != nil {
		t.Fatal(err)
	}
	_ = l.Close()
}

func TestDial(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := l.Addr().(*net.TCPAddr).Port
	c := PortChecker{}
	if err := c.Dial(context.Background(), "127.0.0.1", p); err != nil {
		t.Fatalf("open port: %v", err)
	}
	_ = l.Close()
	if err := c.Dial(context.Background(), "127.0.0.1", p); err == nil {
		t.Fatal("a closed port accepted")
	}
}

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()
	c := PortChecker{}
	if code, err := c.Get(context.Background(), srv.URL+"/health"); err != nil || code != 200 {
		t.Fatalf("health: %d, %v", code, err)
	}
	if code, _ := c.Get(context.Background(), srv.URL+"/other"); code != 503 {
		t.Fatalf("other: %d", code)
	}
}
