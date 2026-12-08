package runner

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/docker"
	"github.com/wo658/redpact/internal/evidence"
)

func TestSessionServicesList(t *testing.T) {
	const root = "/repo/wt"
	checkout := evidence.CheckoutID(root)
	kept := func(id, service, state string, ports map[int]int, owner string) docker.Container {
		return docker.Container{ID: id, State: state, Ports: ports, Labels: map[string]string{
			docker.LabelHome: home, docker.LabelCheckout: owner, docker.LabelKind: docker.KindService,
			docker.LabelKeep: string(config.KeepSession), docker.LabelService: service,
		}}
	}
	tests := []struct {
		name       string
		containers []docker.Container
		listErr    error
		portHost   string
		want       map[string]map[int]string
		wantErr    bool
	}{
		{
			name:       "a kept service's ports at the port host",
			containers: []docker.Container{kept("c1", "redis", "running", map[int]int{6379: 49152}, checkout)},
			portHost:   "127.0.0.1",
			want:       map[string]map[int]string{"redis": {6379: "127.0.0.1:49152"}},
		},
		{
			name:       "an IPv6 host is bracketed",
			containers: []docker.Container{kept("c1", "pg", "running", map[int]int{5432: 5433}, checkout)},
			portHost:   "::1",
			want:       map[string]map[int]string{"pg": {5432: "[::1]:5433"}},
		},
		{
			name: "stopped, unnamed and other checkouts' services are left out",
			containers: []docker.Container{
				kept("c1", "redis", "exited", map[int]int{6379: 49152}, checkout),
				kept("c2", "", "running", map[int]int{80: 8080}, checkout),
				kept("c3", "redis", "running", map[int]int{6379: 49153}, "other"),
			},
			portHost: "127.0.0.1",
			want:     map[string]map[int]string{},
		},
		{name: "the engine cannot list", listErr: errors.New("docker is not running"), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := &fakeEngine{containers: tt.containers, listErr: tt.listErr}
			got, err := SessionServices{Engine: e, Home: home, PortHost: tt.portHost}.List(context.Background(), root)
			if (err != nil) != tt.wantErr {
				t.Fatalf("List error = %v, want error %v", err, tt.wantErr)
			}
			if !tt.wantErr && !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("List = %v, want %v", got, tt.want)
			}
			labels := map[string]string{docker.LabelHome: home, docker.LabelCheckout: checkout,
				docker.LabelKind: docker.KindService, docker.LabelKeep: string(config.KeepSession)}
			if len(e.lists) != 1 || !reflect.DeepEqual(e.lists[0], labels) {
				t.Fatalf("listed by %v, want %v", e.lists, labels)
			}
		})
	}
}
