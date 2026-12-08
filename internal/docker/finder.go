package docker

import (
	"context"
	"sync"
)

// Finder remembers the engine it found, so later calls only check that it
// still answers. When it stops, Finder looks again, which catches an engine
// that was started, stopped or switched while the runtime ran.
type Finder struct {
	Env      Env
	Override string
	Ping     func(context.Context, Host) error
	// Err, when set, is returned by every lookup: the settings that may
	// name the host could not be read. It does not stop the runtime,
	// since tests run without Docker.
	Err error

	mu   sync.Mutex
	last *Host
}

// NewFinder looks for Docker on this machine the way the Docker CLI does,
// unless override names a host.
func NewFinder(override string) *Finder {
	return &Finder{Env: FromOS(), Override: override, Ping: Ping}
}

// Host returns an engine that answers ping, or an *UnavailableError.
func (f *Finder) Host(ctx context.Context) (Host, error) {
	if f.Err != nil {
		return Host{}, f.Err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.last != nil {
		pctx, cancel := context.WithTimeout(ctx, pingTimeout)
		err := f.Ping(pctx, *f.last)
		cancel()
		if err == nil {
			return *f.last, nil
		}
		f.last = nil
	}
	h, err := Find(ctx, f.Env, f.Override, f.Ping)
	if err != nil {
		return Host{}, err
	}
	f.last = &h
	return h, nil
}

// Addr is the address of the engine Host finds.
func (f *Finder) Addr(ctx context.Context) (string, error) {
	h, err := f.Host(ctx)
	if err != nil {
		return "", err
	}
	return h.Addr, nil
}
