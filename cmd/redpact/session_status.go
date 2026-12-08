package main

import (
	"context"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/resource"
	"github.com/wo658/redpact/internal/infra/container"
	"github.com/wo658/redpact/internal/infra/docker"
)

func sessionServices(home string) func(context.Context, string) (map[string]map[int]string, error) {
	return func(ctx context.Context, root string) (map[string]map[int]string, error) {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		items, err := (container.Docker{}).Containers(ctx, map[string]string{
			resource.LabelHome: evidence.RepoID(home), resource.LabelCheckout: evidence.CheckoutID(root),
			resource.LabelKind: resource.KindService, resource.LabelKeep: string(config.KeepSession),
		})
		if err != nil {
			return nil, err
		}
		host := docker.Host{Addr: os.Getenv("DOCKER_HOST")}.PortHost()
		if host == "localhost" {
			host = "127.0.0.1"
		}
		services := map[string]map[int]string{}
		for _, item := range items {
			name := item.Labels[resource.LabelService]
			if item.State != "running" || name == "" {
				continue
			}
			ports := map[int]string{}
			for port, published := range item.Ports {
				ports[port] = net.JoinHostPort(host, strconv.Itoa(published))
			}
			services[name] = ports
		}
		return services, nil
	}
}
