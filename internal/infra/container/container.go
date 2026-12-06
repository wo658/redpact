// Package container starts and removes the containers of a test's services
// through the docker command (decision 0019).
package container

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"github.com/wo658/redpact/internal/domain/resource"
)

// Spec is a container to start.
type Spec struct {
	Snapshot *Snapshot
	Image    string
	Command  []string
	Env      map[string]string
	// Ports are published on random host ports.
	Ports  []int
	Mounts []Mount
	Labels map[string]string
	// Network, when set, is the network the container joins; containers on
	// it reach this one by its name.
	Network string
}

// Started is a running container.
type Started struct {
	Reused bool
	ID     string
	// Name is the container's name, its host name on its network.
	Name string
	// Ports maps each container port to the host port it is published on.
	Ports map[int]int
}

// Mount binds a host path into the container.
type Mount struct {
	Source, Target string
	ReadOnly       bool
}

// Docker runs the docker command.
type Docker struct {
	SnapshotDir string
	LockBuilder func(string) (func(), error)
	// Run runs docker and returns its stdout and stderr; nil runs the
	// docker command on PATH.
	Run func(ctx context.Context, args ...string) ([]byte, []byte, error)
	// PublishIP is the host address ports are published on: 127.0.0.1 for
	// a local engine, empty for every address of a remote one.
	PublishIP string
	// Name returns a new container name; nil makes a random one.
	Name func() string
}

func (d Docker) run(ctx context.Context, args ...string) ([]byte, error) {
	run := d.Run
	if run == nil {
		run = runDocker
	}
	stdout, stderr, err := run(ctx, args...)
	if err != nil {
		msg := strings.TrimSpace(string(stderr))
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("docker %s: %s: %w", args[0], msg, err)
	}
	return stdout, nil
}

func runDocker(ctx context.Context, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

// Start starts a container in the background.
func (d Docker) Start(ctx context.Context, s Spec) (Started, error) {
	if s.Snapshot != nil {
		image, err := d.snapshotImage(ctx, s.Image)
		if err != nil {
			return Started{}, err
		}
		s.Image = image
		s.Labels = maps.Clone(s.Labels)
		s.Labels[resource.LabelSpec] += "-" + image
	}
	if s.Labels[resource.LabelKeep] == "session" {
		return d.sessionService(ctx, s)
	}
	name := randomName()
	if d.Name != nil {
		name = d.Name()
	}
	return d.createService(ctx, s, name, false)
}

func (d Docker) sessionService(ctx context.Context, s Spec) (Started, error) {
	labels := map[string]string{}
	for _, key := range []string{resource.LabelHome, resource.LabelCheckout, resource.LabelWorktree, resource.LabelKind, resource.LabelService, resource.LabelKeep} {
		labels[key] = s.Labels[key]
	}
	service := labels[resource.LabelService]
	if service == "ws" {
		// A period cannot appear in a service name. Reserve -ws for the workspace.
		service = "service.ws"
	}
	name := "redpact-" + labels[resource.LabelHome] + "-" + labels[resource.LabelCheckout] + "-" + service
	found, err := d.Containers(ctx, labels)
	if err != nil {
		return Started{}, err
	}
	if len(found) > 1 {
		return Started{}, fmt.Errorf("more than one session container for %s", name)
	}
	if len(found) == 1 {
		c := found[0]
		// A crash can leave a newly created container with a partial restore.
		incomplete := s.Snapshot != nil && c.State == "created"
		if !incomplete && c.Labels[resource.LabelSpec] == s.Labels[resource.LabelSpec] {
			if c.State != "running" {
				if _, err := d.run(ctx, "start", c.ID); err != nil {
					return Started{}, err
				}
			}
			ports, err := d.ports(ctx, c.ID)
			return Started{ID: c.ID, Name: name, Ports: ports, Reused: true}, err
		}
		if err := d.Remove(ctx, c.ID); err != nil {
			return Started{}, err
		}
	}
	return d.createService(ctx, s, name, true)
}

func (d Docker) createService(ctx context.Context, s Spec, name string, kept bool) (Started, error) {
	// A name of our own lets a container docker created but could not
	// start be removed.
	args := []string{"run", "-d", "--name", name}
	create := kept || s.Snapshot != nil
	if create {
		// A failed create may mean someone else owns the chosen name.
		// Only remove a kept container after learning its immutable ID.
		args = []string{"create", "--name", name}
	}
	if s.Snapshot != nil {
		args = append(args, "--mount", "type=volume,target="+s.Snapshot.Volume+",volume-nocopy")
	}
	for _, k := range sorted(s.Labels) {
		args = append(args, "--label", k+"="+s.Labels[k])
	}
	if s.Network != "" {
		args = append(args, "--network", s.Network)
	}
	for _, k := range sorted(s.Env) {
		args = append(args, "-e", k+"="+s.Env[k])
	}
	for _, p := range s.Ports {
		publish := strconv.Itoa(p)
		if d.PublishIP != "" {
			publish = d.PublishIP + "::" + publish
		}
		args = append(args, "-p", publish)
	}
	for _, m := range s.Mounts {
		mount := "type=bind,source=" + m.Source + ",target=" + m.Target
		if m.ReadOnly {
			mount += ",readonly"
		}
		args = append(args, "--mount", mount)
	}
	args = append(append(args, "--", s.Image), s.Command...)
	out, err := d.run(ctx, args...)
	if err != nil {
		if !create {
			_ = d.Remove(context.WithoutCancel(ctx), name)
		}
		return Started{}, err
	}
	id := strings.TrimSpace(string(out))
	if s.Snapshot != nil {
		if err := d.restore(ctx, id, s); err != nil {
			_ = d.Remove(context.WithoutCancel(ctx), id)
			return Started{}, fmt.Errorf("restore service snapshot: %w", err)
		}
	}
	if create {
		if _, err := d.run(ctx, "start", id); err != nil {
			_ = d.Remove(context.WithoutCancel(ctx), id)
			return Started{}, err
		}
	}
	ports, err := d.ports(ctx, id)
	if err != nil {
		_ = d.Remove(context.WithoutCancel(ctx), id)
		return Started{}, err
	}
	return Started{ID: id, Name: name, Ports: ports}, nil
}

func (d Docker) ports(ctx context.Context, id string) (map[int]int, error) {
	out, err := d.run(ctx, "inspect", "-f", "{{json .NetworkSettings.Ports}}", id)
	if err != nil {
		return nil, err
	}
	var raw portBindings
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("docker inspect %s: %w", id, err)
	}
	return raw.tcp(), nil
}

type portBindings map[string][]struct {
	HostPort string `json:"HostPort"`
}

func (raw portBindings) tcp() map[int]int {
	ports := map[int]int{}
	for key, bindings := range raw {
		num, proto, _ := strings.Cut(key, "/")
		c, err := strconv.Atoi(num)
		if err != nil || proto != "tcp" || len(bindings) == 0 {
			continue
		}
		h, err := strconv.Atoi(bindings[0].HostPort)
		if err != nil {
			continue
		}
		ports[c] = h
	}
	return ports
}

// Exec runs a command inside a container and returns its exit code.
func (d Docker) Exec(ctx context.Context, id string, cmd []string) (int, error) {
	_, err := d.run(ctx, append([]string{"exec", id}, cmd...)...)
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	if err != nil {
		return -1, err
	}
	return 0, nil
}

// Running reports whether a container is running.
func (d Docker) Running(ctx context.Context, id string) (bool, error) {
	out, err := d.run(ctx, "inspect", "-f", "{{.State.Running}}", id)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(out)) == "true", nil
}

// Logs returns the last lines a container printed, or "" when they cannot
// be read.
func (d Docker) Logs(ctx context.Context, id string, lines int) string {
	run := d.Run
	if run == nil {
		run = runDocker
	}
	stdout, stderr, _ := run(ctx, "logs", "--tail", strconv.Itoa(lines), id)
	return strings.TrimSpace(string(stdout) + string(stderr))
}

// Remove stops and removes a container with its anonymous volumes.
func (d Docker) Remove(ctx context.Context, id string) error {
	_, err := d.run(ctx, "rm", "-f", "-v", id)
	return err
}

func randomName() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "redpact-" + hex.EncodeToString(b)
}

func sorted(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
