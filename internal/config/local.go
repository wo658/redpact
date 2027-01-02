package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// Local is the validated content of config.json in the data folder: settings
// of this machine rather than of a repository.
type Local struct {
	// DockerHost, when set, is the only Docker engine Redpact uses.
	DockerHost string
	// Secrets are values by name, such as the agent token.
	// Nil when config.json has none.
	Secrets map[string]string
	// RuntimePort is runtime.port; zero when config.json does not set it.
	RuntimePort int
	// BaseAppPorts are the ports base branch apps are reached at, by the
	// path of the repository's main worktree.
	BaseAppPorts map[string]int
	// Report is this person's choice of how work reports are written;
	// a repository's settings win over it.
	Report Report
	// Delivery is this person's choice of the way of delivering offered
	// first; a repository's settings win over it.
	Delivery Delivery
	// Agent is which coding agent CLI Redpact starts on this machine.
	Agent Agent
}

// Agent is the coding agent CLI Redpact starts for merge, ask and setup
// roles on this machine.
type Agent struct {
	CLI string
}

type fileLocal struct {
	Schema   string            `json:"$schema"`
	Docker   fileDocker        `json:"docker"`
	Secrets  map[string]string `json:"secrets"`
	Runtime  fileRuntime       `json:"runtime"`
	BaseApps fileBaseApps      `json:"baseApps"`
	Report   *fileReport       `json:"report"`
	Delivery *fileDelivery     `json:"delivery"`
	Agent    *fileAgent        `json:"agent"`
}

type fileAgent struct {
	CLI string `json:"cli"`
}

type fileRuntime struct {
	Port *int `json:"port"`
}

type fileBaseApps struct {
	Ports map[string]int `json:"ports"`
}

type fileDocker struct {
	Host string `json:"host"`
}

// DefaultPort is where the runtime and its web UI listen unless config.json
// sets runtime.port. It is unassigned by IANA with no assigned port within
// 20 of it, unused by common development servers and databases, and below
// Kubernetes NodePorts (30000) and the ephemeral ranges of Linux (32768) and
// macOS (49152), so outgoing connections never take it.
const DefaultPort = 23357

// ListenPort returns the port the runtime listens on and whether the user
// chose it. Only the default may give way to a free port when it is taken.
func (l Local) ListenPort() (port int, fixed bool) {
	if l.RuntimePort != 0 {
		return l.RuntimePort, true
	}
	return DefaultPort, false
}

// ParseLocal decodes and validates config.json. Unknown keys are rejected, as
// in settings.json.
func ParseLocal(data []byte) (Local, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var raw fileLocal
	if err := dec.Decode(&raw); err != nil {
		return Local{}, err
	}
	host := raw.Docker.Host
	if host != "" && !strings.HasPrefix(host, "unix://") && !strings.HasPrefix(host, "tcp://") {
		return Local{}, errors.New("docker.host must start with unix:// or tcp://")
	}
	for name, value := range raw.Secrets {
		if !envName(name) {
			return Local{}, fmt.Errorf("secrets: name %q must match [A-Z_][A-Z0-9_]*", name)
		}
		if value == "" {
			return Local{}, fmt.Errorf("secrets: %s is empty", name)
		}
	}
	local := Local{DockerHost: host}
	if p := raw.Runtime.Port; p != nil {
		if *p < 1 || *p > 65535 {
			return Local{}, errors.New("runtime.port must be between 1 and 65535")
		}
		local.RuntimePort = *p
	}
	ports, err := parseBaseAppPorts(raw.BaseApps.Ports)
	if err != nil {
		return Local{}, err
	}
	local.BaseAppPorts = ports
	if len(raw.Secrets) > 0 {
		local.Secrets = raw.Secrets
	}
	report, err := parseReport(raw.Report)
	if err != nil {
		return Local{}, err
	}
	local.Report = report
	delivery, err := parseDelivery(raw.Delivery)
	if err != nil {
		return Local{}, err
	}
	local.Delivery = delivery
	agent, err := parseAgent(raw.Agent)
	if err != nil {
		return Local{}, err
	}
	local.Agent = agent
	return local, nil
}

func parseAgent(raw *fileAgent) (Agent, error) {
	if raw == nil || raw.CLI == "" {
		return Agent{}, nil
	}
	switch raw.CLI {
	case "claude", "codex", "agy":
		return Agent{CLI: raw.CLI}, nil
	default:
		return Agent{}, fmt.Errorf("agent.cli must be claude, codex or agy, not %q", raw.CLI)
	}
}

// parseBaseAppPorts checks the ports of base apps and cleans their paths.
// Two apps cannot share a port, so that is refused here rather than when
// the second one starts.
func parseBaseAppPorts(raw map[string]int) (map[string]int, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	ports := map[string]int{}
	repos := map[int]string{}
	for _, key := range sortedKeys(raw) {
		if !filepath.IsAbs(key) {
			return nil, fmt.Errorf("baseApps.ports: %q must be the absolute path of a repository", key)
		}
		repo, port := filepath.Clean(key), raw[key]
		if port < 1 || port > 65535 {
			return nil, fmt.Errorf("baseApps.ports: %s must be between 1 and 65535", repo)
		}
		if _, ok := ports[repo]; ok {
			return nil, fmt.Errorf("baseApps.ports: %s is set twice", repo)
		}
		if other, ok := repos[port]; ok {
			return nil, fmt.Errorf("baseApps.ports: %s and %s both use %d", other, repo, port)
		}
		ports[repo], repos[port] = port, repo
	}
	return ports, nil
}

// envName reports whether name is an environment-style name, so a secret
// can be passed as a variable of the same name.
func envName(name string) bool {
	if name == "" {
		return false
	}
	for i, c := range name {
		switch {
		case c == '_', c >= 'A' && c <= 'Z':
		case c >= '0' && c <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}
