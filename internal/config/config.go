// Package config parses and validates a repository's .redpact/settings.json
// and the machine's config.json in the data folder, describes the test
// commands the settings declare, and decides which of them a run covers.
// It also parses a project's service list (ServiceList) and resolves the
// services a test names.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Settings is the validated content of .redpact/settings.json.
type Settings struct {
	Tests   map[string]Def
	Default []string
	// App is how the repository's app is built and started, nil when the
	// settings do not say.
	App *App
	// Report is how work reports are written; zero when unset.
	Report Report
	// Delivery is which way of delivering is offered first; zero when
	// unset.
	Delivery Delivery
	// Workspace runs the tests in a container; nil runs them on the host.
	Workspace *Workspace
}

// Workspace is the container a repository's tests run in.
type Workspace struct {
	Image   string
	Cache   []string
	Include []string
	Docker  bool
	// Keep says how long the containers live.
	Keep Keep
	// Idle is how long a session waits without a run before it stops.
	Idle time.Duration
}

// Keep is how long a workspace's containers live.
type Keep string

const (
	// KeepSession keeps a worktree's containers until its work is merged.
	KeepSession Keep = "session"
	// KeepRun removes them when each run ends.
	KeepRun Keep = "run"
)

// DefaultIdle is how long a session waits without a run before it stops:
// long enough to open a report, short enough that the databases of several
// worktrees do not pile up in memory.
const DefaultIdle = 10 * time.Minute

// MinIdle is the shortest idle a session may ask for. The runtime looks for
// idle sessions this often, so a shorter one would not be kept.
const MinIdle = 5 * time.Minute

// DefaultReadyTimeout is how long an app may take to accept connections.
const DefaultReadyTimeout = 60 * time.Second

// App is how Redpact builds and starts a repository's app, for a test that
// names it with uses.
type App struct {
	// Build runs before Command, in the same folder; empty skips it.
	Build   string
	Command string
	Dir     string
	// Env is set for both commands; {host} and {port} are filled in.
	Env map[string]string
	// ReadyPath is an HTTP path that must answer below 400; empty waits for
	// the port to accept connections.
	ReadyPath    string
	ReadyTimeout time.Duration
}

type fileSettings struct {
	// Schema lets editors find the JSON Schema; Redpact ignores it.
	Schema    string              `json:"$schema"`
	Tests     map[string]fileTest `json:"tests"`
	Default   []string            `json:"default"`
	App       *fileApp            `json:"app"`
	Report    *fileReport         `json:"report"`
	Delivery  *fileDelivery       `json:"delivery"`
	Workspace *fileWorkspace      `json:"workspace"`
}

type fileApp struct {
	Build   string            `json:"build"`
	Command string            `json:"command"`
	Dir     string            `json:"dir"`
	Env     map[string]string `json:"env"`
	Ready   struct {
		Path    string `json:"path"`
		Timeout string `json:"timeout"`
	} `json:"ready"`
}

type fileTest struct {
	Mode    string  `json:"mode"`
	Dir     string  `json:"dir"`
	Command string  `json:"command"`
	Env     fileEnv `json:"env"`
	Timeout string  `json:"timeout"`
	// Paths and ChangeCommand shape change runs.
	Paths         []string `json:"paths"`
	ChangeCommand string   `json:"changeCommand"`
	// Uses names services of the project's list.
	Uses []string `json:"uses"`
	// Results says where per-case results are.
	Results *fileResults `json:"results"`
}

type fileResults struct {
	Format string `json:"format"`
	Path   string `json:"path"`
}

type fileEnv struct {
	Passthrough []string          `json:"passthrough"`
	Set         map[string]string `json:"set"`
}

// Parse decodes and validates settings. Warnings point out settings that work
// but should be written differently.
func Parse(data []byte) (Settings, []string, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	// Unknown keys are rejected so a setting Redpact does not support yet is
	// never silently ignored.
	dec.DisallowUnknownFields()
	var raw fileSettings
	if err := dec.Decode(&raw); err != nil {
		return Settings{}, nil, err
	}
	if len(raw.Tests) == 0 {
		return Settings{}, nil, errors.New("tests: at least one test is required")
	}

	var problems []error
	var warnings []string
	out := Settings{Tests: map[string]Def{}, Default: raw.Default}
	for _, name := range sortedKeys(raw.Tests) {
		def, warning, err := parseTest(name, raw.Tests[name])
		if err != nil {
			problems = append(problems, err)
			continue
		}
		if warning != "" {
			warnings = append(warnings, warning)
		}
		out.Tests[name] = def
	}
	if raw.App != nil {
		app, err := parseApp(*raw.App)
		if err != nil {
			problems = append(problems, err)
		}
		out.App = app
	}
	if raw.Workspace != nil {
		w, err := parseWorkspace(*raw.Workspace)
		if err != nil {
			problems = append(problems, err)
		}
		out.Workspace = w
	}
	if r, err := parseReport(raw.Report); err != nil {
		problems = append(problems, err)
	} else {
		out.Report = r
	}
	if d, err := parseDelivery(raw.Delivery); err != nil {
		problems = append(problems, err)
	} else {
		out.Delivery = d
	}
	for _, name := range raw.Default {
		if _, ok := raw.Tests[name]; !ok {
			problems = append(problems, fmt.Errorf("default names unknown test %q", name))
		}
	}
	if len(problems) > 0 {
		return Settings{}, nil, errors.Join(problems...)
	}
	return out, warnings, nil
}

func parseTest(name string, t fileTest) (Def, string, error) {
	var problems []error
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Errorf("tests.%q: "+format, append([]any{name}, args...)...))
	}

	var warning string
	mode := Mode(t.Mode)
	switch mode {
	case "":
		mode = ModeInProcess
		warning = fmt.Sprintf("tests.%q: mode is not set; assuming in-process. Write the mode explicitly.", name)
	case ModeInProcess, ModeOutOfProcess:
	default:
		add("unknown mode %q", t.Mode)
	}
	if t.Command == "" {
		add("command is required")
	}
	if t.Dir != "" && !filepath.IsLocal(t.Dir) {
		add("dir must be a relative path inside the worktree")
	}
	for _, v := range t.Env.Passthrough {
		if !validEnvName(v) {
			add("env.passthrough: invalid variable name %q", v)
		}
	}
	for _, v := range sortedKeys(t.Env.Set) {
		if !validEnvName(v) {
			add("env.set: invalid variable name %q", v)
		}
	}
	timeout := DefaultTimeout
	if t.Timeout != "" {
		d, err := time.ParseDuration(t.Timeout)
		switch {
		case err != nil:
			add("timeout: invalid duration %q; write it like \"10m\"", t.Timeout)
		case d <= 0:
			add("timeout must be positive")
		default:
			timeout = d
		}
	}
	if t.Paths != nil && len(t.Paths) == 0 {
		add("paths must list at least one glob; leave it out to run the test for every change")
	}
	for _, p := range t.Paths {
		if !ValidPattern(p) {
			add("paths: invalid glob %q; write it relative to the worktree root with / between folders", p)
		}
	}
	for _, u := range t.Uses {
		if _, err := ParseUse(u); err != nil {
			add("uses: %v", err)
		}
	}
	var results *Results
	if t.Results != nil {
		results = &Results{Format: Format(t.Results.Format), Path: t.Results.Path}
		for _, err := range checkResults(*results) {
			add("%v", err)
		}
	}
	if len(problems) > 0 {
		return Def{}, "", errors.Join(problems...)
	}
	return Def{
		Name:    name,
		Mode:    mode,
		Dir:     t.Dir,
		Command: t.Command,
		Env:     Env{Passthrough: t.Env.Passthrough, Set: t.Env.Set},
		Timeout: timeout,
		Paths:   t.Paths,

		ChangeCommand: t.ChangeCommand,
		Uses:          t.Uses,
		Results:       results,
	}, warning, nil
}

func checkResults(r Results) []error {
	var problems []error
	switch r.Format {
	case "":
		problems = append(problems, errors.New("results.format is required: junit, go-json or vitest-json"))
	case JUnit:
		if r.Path == "" {
			problems = append(problems, errors.New("results.path is required for junit: a glob of the XML files"))
		}
	case GoJSON, VitestJSON:
	default:
		problems = append(problems, fmt.Errorf("results.format: unknown format %q; use junit, go-json or vitest-json", r.Format))
	}
	if r.Path != "" && !ValidPattern(r.Path) {
		problems = append(problems, fmt.Errorf("results.path: invalid glob %q; write it relative to the test's folder with / between folders", r.Path))
	}
	return problems
}

// validEnvName accepts the portable shell variable names.
func validEnvName(name string) bool {
	if name == "" {
		return false
	}
	for i, c := range name {
		letter := c == '_' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
		if !letter && (i == 0 || c < '0' || c > '9') {
			return false
		}
	}
	return true
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func parseApp(f fileApp) (*App, error) {
	var problems []error
	add := func(format string, args ...any) { problems = append(problems, fmt.Errorf("app."+format, args...)) }
	app := &App{Build: f.Build, Command: f.Command, Dir: f.Dir, Env: f.Env, ReadyPath: f.Ready.Path, ReadyTimeout: DefaultReadyTimeout}
	if f.Command == "" {
		add("command is required")
	}
	if f.Dir != "" && !filepath.IsLocal(f.Dir) {
		add("dir must be a relative path inside the repository")
	}
	for _, k := range sortedKeys(f.Env) {
		if !validEnvName(k) {
			add("env: invalid variable name %q", k)
			continue
		}
		// An app has one port, so {port:N} can never be filled in.
		if _, err := Expand(f.Env[k], Endpoint{Host: "h", Port: 1}); err != nil {
			add("env.%s: %v; an app has {host} and {port}", k, err)
		}
	}
	if f.Ready.Path != "" && !strings.HasPrefix(f.Ready.Path, "/") {
		add("ready.path must start with /")
	}
	if f.Ready.Timeout != "" {
		d, err := time.ParseDuration(f.Ready.Timeout)
		if err != nil || d <= 0 {
			add("ready.timeout: write a positive duration like \"90s\"")
		} else {
			app.ReadyTimeout = d
		}
	}
	if len(problems) > 0 {
		return nil, errors.Join(problems...)
	}
	return app, nil
}

type fileWorkspace struct {
	Image   string   `json:"image"`
	Cache   []string `json:"cache"`
	Include []string `json:"include"`
	Docker  bool     `json:"docker"`
	Keep    string   `json:"keep"`
	Idle    string   `json:"idle"`
}

// WorkspaceDir is where the workspace volume is mounted in the container.
const WorkspaceDir = "/workspace"

func parseWorkspace(f fileWorkspace) (*Workspace, error) {
	var problems []error
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Errorf("workspace."+format, args...))
	}
	if f.Image == "" {
		add("image is required")
	}
	for _, p := range f.Cache {
		clean := path.Clean(p)
		if !path.IsAbs(p) || clean == "/" || clean == WorkspaceDir || strings.HasPrefix(clean, WorkspaceDir+"/") {
			add("cache: %q must be an absolute path outside %s", p, WorkspaceDir)
		}
	}
	for _, p := range f.Include {
		if p == "" || path.IsAbs(p) || !filepath.IsLocal(p) {
			add("include: %q must be a relative path inside the repository", p)
		}
	}
	keep := Keep(f.Keep)
	switch keep {
	case "":
		keep = KeepSession
	case KeepSession, KeepRun:
	default:
		add("keep: %q must be session or run", f.Keep)
	}
	idle := DefaultIdle
	if f.Idle != "" {
		d, err := time.ParseDuration(f.Idle)
		if err != nil || d < MinIdle {
			add("idle: %q must be a duration of at least %.0fm", f.Idle, MinIdle.Minutes())
		}
		idle = d
	}
	if len(problems) > 0 {
		return nil, errors.Join(problems...)
	}
	return &Workspace{Image: f.Image, Cache: f.Cache, Include: f.Include, Docker: f.Docker, Keep: keep, Idle: idle}, nil
}
