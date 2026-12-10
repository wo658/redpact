package setup

import "time"

// Environment is the machine's state as the web UI's banner shows it
// (GET /api/v1/environment): the doctor's machine-wide checks, the Docker
// engine read from them, the runtime and the repositories not set up.
type Environment struct {
	// OK is true when nothing needs attention: no check is an error,
	// Docker answers and every known repository is set up.
	OK        bool      `json:"ok"`
	CheckedAt time.Time `json:"checkedAt"`
	Runtime   Runtime   `json:"runtime"`
	Docker    Engine    `json:"docker"`
	Checks    []Check   `json:"checks"`
	// Hint says what a person does next, in a sentence.
	Hint string `json:"hint"`
	// Unset are known repositories without .redpact/settings.json.
	Unset []Unset `json:"unset"`
}

// Runtime is the process answering the API.
type Runtime struct {
	Version   string    `json:"version"`
	OS        string    `json:"os"`
	Arch      string    `json:"arch"`
	PID       int       `json:"pid"`
	StartedAt time.Time `json:"startedAt"`
}

// Engine is whether a Docker engine answers: its address, or why none did
// and how to fix that.
type Engine struct {
	Reachable bool   `json:"reachable"`
	Addr      string `json:"addr"`
	Reason    string `json:"reason"`
	Fix       string `json:"fix"`
}

// Unset is a known repository that has no settings.
type Unset struct {
	RepoID string `json:"repoId"`
	Name   string `json:"name"`
	Path   string `json:"path"`
}

// NewEnvironment joins a machine report with what the runtime knows.
func NewEnvironment(r Report, rt Runtime, unset []Unset, at time.Time) Environment {
	e := Environment{
		CheckedAt: at,
		Runtime:   rt,
		Docker:    engine(r.Checks),
		Checks:    append([]Check{}, r.Checks...),
		Hint:      r.Hint,
		Unset:     append([]Unset{}, unset...),
	}
	e.OK = r.OK && e.Docker.Reachable && len(e.Unset) == 0
	return e
}

// engine reads the Docker check, so the banner says what `redpact doctor`
// says.
func engine(checks []Check) Engine {
	for _, c := range checks {
		if c.Kind != KindDocker {
			continue
		}
		if c.Level == LevelOK {
			return Engine{Reachable: true, Addr: c.Detail}
		}
		return Engine{Reason: c.Detail, Fix: c.Install}
	}
	return Engine{Reason: "not checked"}
}
