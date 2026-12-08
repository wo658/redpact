package docker

import (
	"context"
	"errors"
	"testing"
)

func TestFinderRemembersTheHost(t *testing.T) {
	up := map[string]bool{"unix:///var/run/docker.sock": true}
	var pings []string
	f := &Finder{
		Env: fakeEnv(nil, nil),
		Ping: func(_ context.Context, h Host) error {
			pings = append(pings, h.Addr)
			if up[h.Addr] {
				return nil
			}
			return errors.New("refused")
		},
	}
	ctx := context.Background()

	h, err := f.Host(ctx)
	if err != nil || h.Addr != "unix:///var/run/docker.sock" {
		t.Fatalf("first Host = %+v, %v", h, err)
	}

	pings = nil
	if h, err := f.Host(ctx); err != nil || h.Addr != "unix:///var/run/docker.sock" {
		t.Fatalf("second Host = %+v, %v", h, err)
	}
	if len(pings) != 1 {
		t.Errorf("a remembered host that answers is pinged once, got %v", pings)
	}

	// The engine moves: the remembered one stops, another starts.
	up = map[string]bool{"unix:///run/podman/podman.sock": true}
	h, err = f.Host(ctx)
	if err != nil || h.Addr != "unix:///run/podman/podman.sock" {
		t.Fatalf("after the move Host = %+v, %v", h, err)
	}

	up = map[string]bool{}
	var u *UnavailableError
	if _, err := f.Host(ctx); !errors.As(err, &u) {
		t.Fatalf("with nothing up Host error = %v, want UnavailableError", err)
	}
}

func TestFinderOverride(t *testing.T) {
	var pings []string
	f := &Finder{
		Env:      fakeEnv(map[string]string{"DOCKER_HOST": "tcp://other:2375"}, nil),
		Override: "tcp://build:2375",
		Ping: func(_ context.Context, h Host) error {
			pings = append(pings, h.Addr)
			return nil
		},
	}
	h, err := f.Host(context.Background())
	if err != nil || h.Addr != "tcp://build:2375" || h.Source != "setting docker.host" {
		t.Fatalf("Host = %+v, %v", h, err)
	}
	if len(pings) != 1 {
		t.Errorf("pings = %v, want only the override", pings)
	}
}
