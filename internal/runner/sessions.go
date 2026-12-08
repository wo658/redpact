package runner

import (
	"context"
	"net"
	"strconv"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
)

// SessionEngine lists containers carrying every given label; docker.Docker
// is one.
type SessionEngine interface {
	Containers(ctx context.Context, labels map[string]string) ([]docker.Container, error)
}

// SessionServices lists the services a checkout's session keeps running.
type SessionServices struct {
	Engine SessionEngine
	// Home is the data folder's ID, the value of docker.LabelHome.
	Home string
	// PortHost is where published ports are reached.
	PortHost string
}

// List maps each running service of the worktree at root to its ports,
// container port to the host address it is published at.
func (s SessionServices) List(ctx context.Context, root string) (map[string]map[int]string, error) {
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
	services := map[string]map[int]string{}
	for _, item := range items {
		name := item.Labels[docker.LabelService]
		if item.State != "running" || name == "" {
			continue
		}
		ports := map[int]string{}
		for port, published := range item.Ports {
			ports[port] = net.JoinHostPort(s.PortHost, strconv.Itoa(published))
		}
		services[name] = ports
	}
	return services, nil
}
