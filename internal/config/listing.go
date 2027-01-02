package config

import (
	"maps"
	"slices"
)

// Listing is a repository's settings as the runtime API shows them: whether
// the file is there and usable, and the tests it declares.
type Listing struct {
	// Found is false when .redpact/settings.json is missing.
	Found bool `json:"found"`
	// Valid is false when the file cannot be used; Error says why.
	Valid    bool         `json:"valid"`
	Error    string       `json:"error,omitempty"`
	Tests    []TestListed `json:"tests"`
	Warnings []string     `json:"warnings"`
	// The keys below are left out when the settings do not set them.
	App       *AppListed       `json:"app,omitempty"`
	Workspace *WorkspaceListed `json:"workspace,omitempty"`
	Report    *ReportListed    `json:"report,omitempty"`
	Delivery  *DeliveryListed  `json:"delivery,omitempty"`
}

// TestListed is one declared test.
type TestListed struct {
	Name    string `json:"name"`
	Mode    Mode   `json:"mode"`
	Dir     string `json:"dir,omitempty"`
	Command string `json:"command"`
	// Timeout is a duration such as "30m0s".
	Timeout string `json:"timeout"`
	// Default is true when `redpact test` runs it without names.
	Default       bool           `json:"default"`
	ChangeCommand string         `json:"changeCommand,omitempty"`
	Paths         []string       `json:"paths,omitempty"`
	Uses          []string       `json:"uses,omitempty"`
	Results       *ResultsListed `json:"results,omitempty"`
	Env           *EnvListed     `json:"env,omitempty"`
}

// ResultsListed is where a test writes per-case results.
type ResultsListed struct {
	Format string `json:"format"`
	Path   string `json:"path,omitempty"`
}

// EnvListed is what a test adds to the allowed environment. Set values come
// from the committed settings file, so they are no secret.
type EnvListed struct {
	Passthrough []string          `json:"passthrough,omitempty"`
	Set         map[string]string `json:"set,omitempty"`
}

// AppListed is how Redpact builds and starts the repository's app.
type AppListed struct {
	Build        string            `json:"build,omitempty"`
	Command      string            `json:"command"`
	Dir          string            `json:"dir,omitempty"`
	Env          map[string]string `json:"env,omitempty"`
	ReadyPath    string            `json:"readyPath,omitempty"`
	ReadyTimeout string            `json:"readyTimeout"`
	// RebuildOnCommit: a commit rebuilds a worktree's running app.
	RebuildOnCommit bool `json:"rebuildOnCommit,omitempty"`
}

// WorkspaceListed is the container the tests run in.
type WorkspaceListed struct {
	Image   string   `json:"image"`
	Cache   []string `json:"cache,omitempty"`
	Include []string `json:"include,omitempty"`
	Docker  bool     `json:"docker"`
}

// ReportListed is how work reports are written; empty fields are not set.
type ReportListed struct {
	Language string `json:"language,omitempty"`
	Format   string `json:"format,omitempty"`
	Style    string `json:"style,omitempty"`
}

// DeliveryListed is how work is delivered; empty fields are not set.
type DeliveryListed struct {
	How       How       `json:"how,omitempty"`
	Conflicts Conflicts `json:"conflicts,omitempty"`
}

// AgentListed is which coding agent CLI Redpact starts; empty fields are not set.
type AgentListed struct {
	CLI string `json:"cli,omitempty"`
}

// MachineListing is the machine's config.json as the runtime API shows it.
// Secrets are named, never shown.
type MachineListing struct {
	Port int `json:"port"`
	// PortFixed is false when Port is the default, which gives way to a
	// free port when it is taken.
	PortFixed  bool            `json:"portFixed"`
	DockerHost string          `json:"dockerHost,omitempty"`
	Secrets    []string        `json:"secrets"`
	Report     *ReportListed   `json:"report,omitempty"`
	Delivery   *DeliveryListed `json:"delivery,omitempty"`
	Agent      *AgentListed    `json:"agent,omitempty"`
}

// Missing is the listing of a repository without settings.
func Missing() Listing {
	return Listing{Tests: []TestListed{}, Warnings: []string{}}
}

// List parses settings into a listing, tests in name order. Settings that
// cannot be used are listed as found but not valid.
func List(data []byte) Listing {
	out := Missing()
	out.Found = true
	settings, warnings, err := Parse(data)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	out.Valid = true
	out.Warnings = append(out.Warnings, warnings...)
	run := map[string]bool{}
	// Selecting without names fails only when no test is in-process.
	if defs, err := SelectTests(settings.Tests, settings.Default, nil); err == nil {
		for _, d := range defs {
			run[d.Name] = true
		}
	}
	for _, name := range sortedKeys(settings.Tests) {
		d := settings.Tests[name]
		out.Tests = append(out.Tests, listTest(d, run[name]))
	}
	out.App = listApp(settings.App)
	if w := settings.Workspace; w != nil {
		out.Workspace = &WorkspaceListed{Image: w.Image, Cache: w.Cache, Include: w.Include, Docker: w.Docker}
	}
	out.Report = listReport(settings.Report)
	out.Delivery = listDelivery(settings.Delivery)
	return out
}

// ListMachine lists the machine's settings, naming its secrets only.
func ListMachine(l Local) MachineListing {
	port, fixed := l.ListenPort()
	return MachineListing{
		Port: port, PortFixed: fixed, DockerHost: l.DockerHost,
		Secrets:  append([]string{}, slices.Sorted(maps.Keys(l.Secrets))...),
		Report:   listReport(l.Report),
		Delivery: listDelivery(l.Delivery),
		Agent:    listAgent(l.Agent),
	}
}

func listAgent(a Agent) *AgentListed {
	if a == (Agent{}) {
		return nil
	}
	return &AgentListed{CLI: a.CLI}
}

func listTest(d Def, isDefault bool) TestListed {
	out := TestListed{
		Name: d.Name, Mode: d.Mode, Dir: d.Dir, Command: d.Command,
		Timeout: d.Timeout.String(), Default: isDefault,
		ChangeCommand: d.ChangeCommand, Paths: d.Paths, Uses: d.Uses,
	}
	if d.Results != nil {
		out.Results = &ResultsListed{Format: string(d.Results.Format), Path: d.Results.Path}
	}
	if len(d.Env.Passthrough) > 0 || len(d.Env.Set) > 0 {
		out.Env = &EnvListed{Passthrough: d.Env.Passthrough, Set: d.Env.Set}
	}
	return out
}

func listApp(a *App) *AppListed {
	if a == nil {
		return nil
	}
	return &AppListed{
		Build: a.Build, Command: a.Command, Dir: a.Dir, Env: a.Env,
		ReadyPath: a.ReadyPath, ReadyTimeout: a.ReadyTimeout.String(),
		RebuildOnCommit: a.RebuildOnCommit,
	}
}

func listReport(r Report) *ReportListed {
	if r == (Report{}) {
		return nil
	}
	return &ReportListed{Language: r.Language, Format: r.Format, Style: r.Style}
}

func listDelivery(d Delivery) *DeliveryListed {
	if d == (Delivery{}) {
		return nil
	}
	return &DeliveryListed{How: d.How, Conflicts: d.Conflicts}
}
