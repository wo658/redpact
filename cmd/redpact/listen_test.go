package main

import (
	"bytes"
	"net"
	"strings"
	"testing"
)

func TestListen(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	busy := taken.Addr().(*net.TCPAddr).Port

	t.Run("free port", func(t *testing.T) {
		free, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := free.Addr().(*net.TCPAddr).Port
		free.Close()
		ln, err := listen(port, true, &bytes.Buffer{})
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
		ln, err := listen(busy, false, &warn)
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
		if ln, err := listen(busy, true, &bytes.Buffer{}); err == nil {
			ln.Close()
			t.Fatal("listen on a taken chosen port: err = nil")
		}
	})
}
