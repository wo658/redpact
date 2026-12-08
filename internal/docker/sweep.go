package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Container is a container found by its labels.
type Container struct {
	ID     string
	Labels map[string]string
	// State is the engine's: created, running, paused, restarting,
	// removing, exited or dead.
	State     string
	Ports     map[int]int
	CreatedAt time.Time
}

// Stopped reports whether the container has ended and will not start again
// on its own. A container just created is still starting.
func (c Container) Stopped() bool { return c.State == "exited" || c.State == "dead" }

// Volume is a volume found by its labels.
type Volume struct {
	Name      string
	Labels    map[string]string
	CreatedAt time.Time
}

// errNoHome keeps a list from reaching another data folder's resources.
var errNoHome = errors.New("listing engine resources needs the " + LabelHome + " label")

// Containers lists the containers, running or not, that carry every label.
// The labels must include LabelHome.
func (d Docker) Containers(ctx context.Context, labels map[string]string) ([]Container, error) {
	if labels[LabelHome] == "" {
		return nil, errNoHome
	}
	out, err := d.run(ctx, append([]string{"ps", "-a", "-q", "--no-trunc"}, filters(labels)...)...)
	if err != nil {
		return nil, err
	}
	ids := strings.Fields(string(out))
	if len(ids) == 0 {
		return nil, nil
	}
	// docker ps prints labels as one comma-joined string, which a worktree
	// path can break; inspect gives them as an object.
	out, err = d.inspect(ctx, []string{"inspect", "--type", "container"}, ids)
	if err != nil {
		return nil, err
	}
	var raw []struct {
		ID      string    `json:"Id"`
		Created time.Time `json:"Created"`
		State   struct {
			Status string `json:"Status"`
		} `json:"State"`
		NetworkSettings struct {
			Ports portBindings `json:"Ports"`
		} `json:"NetworkSettings"`
		Config struct {
			Labels map[string]string `json:"Labels"`
		} `json:"Config"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("docker inspect: %w", err)
	}
	found := make([]Container, 0, len(raw))
	for _, r := range raw {
		found = append(found, Container{ID: r.ID, Labels: orEmpty(r.Config.Labels), State: r.State.Status, Ports: r.NetworkSettings.Ports.tcp(), CreatedAt: r.Created})
	}
	return found, nil
}

// Volumes lists the volumes that carry every label. The labels must include
// LabelHome.
func (d Docker) Volumes(ctx context.Context, labels map[string]string) ([]Volume, error) {
	if labels[LabelHome] == "" {
		return nil, errNoHome
	}
	out, err := d.run(ctx, append([]string{"volume", "ls", "-q"}, filters(labels)...)...)
	if err != nil {
		return nil, err
	}
	names := strings.Fields(string(out))
	if len(names) == 0 {
		return nil, nil
	}
	out, err = d.inspect(ctx, []string{"volume", "inspect"}, names)
	if err != nil {
		return nil, err
	}
	var raw []struct {
		Name      string            `json:"Name"`
		CreatedAt time.Time         `json:"CreatedAt"`
		Labels    map[string]string `json:"Labels"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("docker volume inspect: %w", err)
	}
	found := make([]Volume, 0, len(raw))
	for _, r := range raw {
		found = append(found, Volume{Name: r.Name, Labels: orEmpty(r.Labels), CreatedAt: r.CreatedAt})
	}
	return found, nil
}

// RemoveVolume removes a volume; one that does not exist is no error. The
// engine refuses one a container uses.
func (d Docker) RemoveVolume(ctx context.Context, name string) error {
	_, err := d.run(ctx, "volume", "rm", "-f", name)
	return err
}

// inspect returns the JSON array cmd prints for names. A resource removed
// since it was listed makes docker fail the whole call, so then each is
// inspected alone and the ones gone are skipped; only when none can be
// read is it an error.
func (d Docker) inspect(ctx context.Context, cmd, names []string) ([]byte, error) {
	out, err := d.run(ctx, append(slices.Clone(cmd), names...)...)
	if err == nil || len(names) == 0 {
		return out, err
	}
	var found []json.RawMessage
	var first error
	for _, n := range names {
		one, err := d.run(ctx, append(slices.Clone(cmd), n)...)
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		var items []json.RawMessage
		if err := json.Unmarshal(one, &items); err != nil {
			return nil, fmt.Errorf("docker %s: %w", cmd[0], err)
		}
		found = append(found, items...)
	}
	if len(found) == 0 {
		return nil, first
	}
	return json.Marshal(found)
}

func filters(labels map[string]string) []string {
	var args []string
	for _, k := range sorted(labels) {
		args = append(args, "--filter", "label="+k+"="+labels[k])
	}
	return args
}

func orEmpty(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}

// StopContainer keeps the stopped container and its volumes for the next run.
func (d Docker) StopContainer(ctx context.Context, id string) error {
	_, err := d.run(ctx, "stop", id)
	return err
}
