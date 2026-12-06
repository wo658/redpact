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

	mu   sync.Mutex
	last *Host
}

// Host returns an engine that answers ping, or an *UnavailableError.
func (f *Finder) Host(ctx context.Context) (Host, error) {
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
