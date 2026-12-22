package runner

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
)

// SessionEngine lists containers carrying every given label and starts
// stopped ones; docker.Docker is one.
type SessionEngine interface {
	Containers(ctx context.Context, labels map[string]string) ([]docker.Container, error)
	StartContainer(ctx context.Context, id string) error
}

// SessionServices lists the services a checkout's session keeps, and
// starts the stopped ones again. List needs Engine, Home and PortHost.
type SessionServices struct {
	Engine SessionEngine
	// Home is the data folder's ID, the value of docker.LabelHome.
	Home string
	// PortHost is where published ports are reached.
	PortHost string
	// Services knows when a service is ready.
	Services *Services
	// Uses records a start, so the session's idle time counts from it.
	Uses WorkspaceUses
	// TryLock takes the checkout's session lock, which a run and the
	// sweeper hold while they use the session.
	TryLock func(checkout string) (unlock func(), locked bool, err error)
}

// KeptServices is the services a checkout's session keeps.
type KeptServices struct {
	// Running maps each running service to its ports, container port to
	// the host address it is published at.
	Running map[string]map[int]string
	// Stopped names the services stopped with their data, in order.
	Stopped []string
}

// SessionCode names why a session's services could not be started.
type SessionCode string

// Codes a start answers with.
const (
	SessionBusy         SessionCode = "busy"
	SessionEngineFailed SessionCode = "docker_unavailable"
	// SessionNotReady means a service did not start or get ready; the
	// others were started all the same.
	SessionNotReady SessionCode = "not_ready"
)

// SessionError is a start that could not be done, or not for every service.
type SessionError struct {
	Code SessionCode
	Err  error
}

func (e *SessionError) Error() string { return e.Err.Error() }

func (e *SessionError) Unwrap() error { return e.Err }

// startLimit bounds a whole start, so an engine that hangs does not hold
// the session lock for good.
const startLimit = 3 * time.Minute

// List reads the services of the worktree at root.
func (s SessionServices) List(ctx context.Context, root string) (KeptServices, error) {
	items, err := s.containers(ctx, root)
	if err != nil {
		return KeptServices{}, err
	}
	return s.session(items), nil
}

// containers lists the session's service containers.
func (s SessionServices) containers(ctx context.Context, root string) ([]docker.Container, error) {
	// `redpact status` waits on this; an engine that hangs must not hold it.
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	items, err := s.Engine.Containers(ctx, map[string]string{
		docker.LabelHome: s.Home, docker.LabelCheckout: evidence.CheckoutID(root),
		docker.LabelKind: docker.KindService, docker.LabelKeep: string(config.KeepSession),
	})
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(items, func(c docker.Container) bool { return c.Labels[docker.LabelService] == "" }), nil
}

func (s SessionServices) session(items []docker.Container) KeptServices {
	out := KeptServices{Running: map[string]map[int]string{}}
	for _, item := range items {
		name := item.Labels[docker.LabelService]
		switch {
		case item.State == "running":
			ports := map[int]string{}
			for port, published := range item.Ports {
				ports[port] = net.JoinHostPort(s.PortHost, strconv.Itoa(published))
			}
			out.Running[name] = ports
		case item.Stopped():
			out.Stopped = append(out.Stopped, name)
		}
	}
	slices.Sort(out.Stopped)
	return out
}

// Start starts the stopped services of the worktree at root with their
// data and waits until they are ready. It refuses while a run or the
// sweeper holds the session. A service that fails is left for the next run
// and does not keep the others from starting.
func (s SessionServices) Start(ctx context.Context, root string) (KeptServices, error) {
	checkout := evidence.CheckoutID(root)
	unlock, locked, err := s.TryLock(checkout)
	if err != nil {
		return KeptServices{}, err
	}
	if !locked {
		return KeptServices{}, &SessionError{Code: SessionBusy, Err: errors.New("the worktree's services are in use")}
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(ctx, startLimit)
	defer cancel()
	items, err := s.containers(ctx, root)
	if err != nil {
		return KeptServices{}, &SessionError{Code: SessionEngineFailed, Err: err}
	}
	stopped := slices.DeleteFunc(slices.Clone(items), func(c docker.Container) bool { return !c.Stopped() })
	names := make([]string, 0, len(stopped))
	for _, c := range stopped {
		names = append(names, c.Labels[docker.LabelService])
	}
	checks, err := s.Services.readyChecks(ctx, root, names)
	if err != nil {
		return KeptServices{}, err
	}
	// Best effort, as for a run: a use not recorded only stops them sooner.
	defer func() { _ = s.Uses.Touch(checkout) }()
	failed := map[string]error{}
	for _, c := range stopped {
		if err := s.Engine.StartContainer(ctx, c.ID); err != nil {
			failed[c.ID] = err
		}
	}
	// Docker picks new host ports on a start, so they are read after it.
	items, err = s.containers(ctx, root)
	if err != nil {
		return KeptServices{}, &SessionError{Code: SessionEngineFailed, Err: err}
	}
	errs := make([]error, len(stopped))
	var wg sync.WaitGroup
	for i, c := range stopped {
		name := c.Labels[docker.LabelService]
		if err := failed[c.ID]; err != nil {
			errs[i] = fmt.Errorf("%s: %w", name, err)
			continue
		}
		ep := config.Endpoint{Host: s.PortHost}
		for _, item := range items {
			if item.ID == c.ID {
				ep.Ports = item.Ports
			}
		}
		wg.Go(func() {
			if err := s.Services.waitContainer(ctx, c.ID, checks[name], ep); err != nil {
				errs[i] = fmt.Errorf("%s: %w", name, s.Services.withLogs(ctx, c.ID, err))
			}
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return KeptServices{}, &SessionError{Code: SessionNotReady, Err: err}
	}
	return s.session(items), nil
}
