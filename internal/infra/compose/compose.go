// Package compose reads services from a Compose file through
// `docker compose config`, which resolves interpolation, extends and
// relative paths the way Compose itself does (decision 0019).
package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/wo658/redpact/internal/domain/stack"
)

// Reader runs `docker compose config`.
type Reader struct {
	// Run runs docker in dir and returns its stdout and stderr; nil runs
	// the docker command on PATH.
	Run func(ctx context.Context, dir string, args ...string) ([]byte, []byte, error)
}

// Read returns the services of the Compose file at path. root is the
// repository the file belongs to; bind mounts outside it are unsupported.
func (r Reader) Read(ctx context.Context, path, root string) (stack.ComposeFile, error) {
	run := r.Run
	if run == nil {
		run = runDocker
	}
	stdout, stderr, err := run(ctx, root, "compose", "-f", path, "config", "--format", "json")
	if err != nil {
		msg := strings.TrimSpace(string(stderr))
		if msg == "" {
			msg = err.Error()
		}
		return stack.ComposeFile{}, fmt.Errorf("docker compose config %s: %s", path, msg)
	}
	services, err := decode(stdout, root)
	if err != nil {
		return stack.ComposeFile{}, fmt.Errorf("docker compose config %s: %w", path, err)
	}
	return stack.ComposeFile{Services: services, Warnings: unsetVariables(stderr)}, nil
}

func runDocker(ctx context.Context, dir string, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

// ignored are keys that do not change what a test reaches: Redpact names,
// starts and orders containers itself.
var ignored = map[string]bool{
	"container_name": true, "depends_on": true, "restart": true, "labels": true,
	"stop_grace_period": true, "stop_signal": true, "pull_policy": true, "platform": true,
	"hostname": true,
}

type service struct {
	Image       string             `json:"image"`
	Build       json.RawMessage    `json:"build"`
	Command     []string           `json:"command"`
	Entrypoint  []string           `json:"entrypoint"`
	Environment map[string]*string `json:"environment"`
	Ports       []struct {
		Target int `json:"target"`
	} `json:"ports"`
	Healthcheck *struct {
		Test    []string `json:"test"`
		Disable bool     `json:"disable"`
	} `json:"healthcheck"`
	Volumes []struct {
		Type     string `json:"type"`
		Source   string `json:"source"`
		Target   string `json:"target"`
		ReadOnly bool   `json:"read_only"`
	} `json:"volumes"`
	Networks map[string]json.RawMessage `json:"networks"`
}

func decode(data []byte, root string) (map[string]stack.ComposeService, error) {
	var raw struct {
		Services map[string]json.RawMessage `json:"services"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	out := map[string]stack.ComposeService{}
	for name, msg := range raw.Services {
		var keys map[string]json.RawMessage
		if err := json.Unmarshal(msg, &keys); err != nil {
			return nil, fmt.Errorf("services.%s: %w", name, err)
		}
		var s service
		if err := json.Unmarshal(msg, &s); err != nil {
			return nil, fmt.Errorf("services.%s: %w", name, err)
		}
		out[name] = convert(s, keys, root)
	}
	return out, nil
}

func convert(s service, keys map[string]json.RawMessage, root string) stack.ComposeService {
	c := stack.ComposeService{Image: s.Image, Command: s.Command, Build: len(s.Build) > 0 && string(s.Build) != "null"}
	if len(s.Environment) > 0 {
		c.Env = map[string]string{}
		for k, v := range s.Environment {
			if v != nil {
				c.Env[k] = *v
				continue
			}
			c.Env[k] = ""
		}
	}
	for _, p := range s.Ports {
		c.Ports = append(c.Ports, p.Target)
	}
	if h := s.Healthcheck; h != nil && !h.Disable && len(h.Test) > 0 {
		switch h.Test[0] {
		case "CMD":
			c.Ready = h.Test[1:]
		case "CMD-SHELL":
			c.Ready = []string{"sh", "-c", strings.Join(h.Test[1:], " ")}
		}
	}
	names := make([]string, 0, len(keys))
	for k := range keys {
		names = append(names, k)
	}
	slices.Sort(names)
	for _, k := range names {
		switch k {
		case "image", "build", "command", "environment", "ports", "healthcheck":
		case "entrypoint":
			if len(s.Entrypoint) > 0 {
				c.Unsupported = append(c.Unsupported, "entrypoint: not supported")
			}
		case "networks":
			for _, n := range sortedKeys(s.Networks) {
				if n != "default" {
					c.Unsupported = append(c.Unsupported, "networks: "+n)
				}
			}
		case "volumes":
			for i, v := range s.Volumes {
				switch {
				case v.Type == "bind" && !inside(root, v.Source):
					c.Unsupported = append(c.Unsupported, "volumes["+strconv.Itoa(i)+"]: bind mount "+v.Source+" is outside the repository")
				case v.Type == "bind":
					c.Mounts = append(c.Mounts, stack.Mount{Source: v.Source, Target: v.Target, ReadOnly: v.ReadOnly})
				}
			}
		default:
			if !ignored[k] {
				c.Unsupported = append(c.Unsupported, k+": not supported")
			}
		}
	}
	return c
}

// inside reports whether path is in root, also through a symlinked root
// such as /tmp on macOS, which Compose prints resolved.
func inside(root, path string) bool {
	roots := []string{root}
	if real, err := filepath.EvalSymlinks(root); err == nil && real != root {
		roots = append(roots, real)
	}
	for _, r := range roots {
		if rel, err := filepath.Rel(r, path); err == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}

// unsetVariables picks Compose's warnings about variables without a value.
func unsetVariables(stderr []byte) []string {
	var out []string
	for _, line := range strings.Split(string(stderr), "\n") {
		if !strings.Contains(line, "variable is not set") {
			continue
		}
		msg := line
		if _, rest, ok := strings.Cut(line, `msg="`); ok {
			msg = strings.TrimSuffix(strings.TrimSpace(rest), `"`)
			msg = strings.ReplaceAll(msg, `\"`, `"`)
		}
		out = append(out, msg)
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
