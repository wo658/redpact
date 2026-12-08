package config

import "fmt"

// State is whether runs can use a service now.
type State string

const (
	Ready    State = "ready"
	Starting State = "starting"
	Down     State = "down"
)

// Health is a service's state and, when it is not ready, why.
type Health struct {
	State  State  `json:"state"`
	Detail string `json:"detail"`
}

// HealthOf tells a service's health from whether the Docker engine answers
// and how many of its instances are starting.
// Down comes first: nothing can start until the engine answers.
func HealthOf(svc Service, engineUp bool, starting int) Health {
	if NeedsEngine(svc) && !engineUp {
		return Health{State: Down, Detail: "Docker is not reachable"}
	}
	switch {
	case starting == 1:
		return Health{State: Starting, Detail: "Starting for 1 worktree"}
	case starting > 1:
		return Health{State: Starting, Detail: fmt.Sprintf("Starting for %d worktrees", starting)}
	}
	return Health{State: Ready}
}

// NeedsEngine reports whether the service runs in a container: an inline
// container or a Compose service. Processes, apps and external services do
// not.
func NeedsEngine(svc Service) bool {
	return svc.Kind == KindCompose || (svc.Kind == KindInline && svc.Provider == "container")
}
