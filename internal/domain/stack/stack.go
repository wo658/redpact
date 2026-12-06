// Package stack parses a project's service list and resolves the services a
// test names (decision 0019).
package stack

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Kind is where a service's definition comes from.
type Kind string

const (
	// Inline services are defined in the list itself (decision 0008).
	Inline Kind = "inline"
	// Compose services are read from a Compose file in a repository.
	Compose Kind = "compose"
	// External services are addresses Redpact does not start.
	External Kind = "external"
	// App services are a repository's app.
	App Kind = "app"
)

// SourceKind says which code of another repository an app runs.
type SourceKind string

const (
	Base SourceKind = "base"
	Pin  SourceKind = "pin"
)

// Source is the code an app runs when a test of another repository names
// it. A test in the app's own repository always runs the worktree's code.
type Source struct {
	Kind SourceKind
	// Rev is the revision of a Pin.
	Rev string
}

// Use names a service, and for an external service one of its variants.
type Use struct {
	Name    string
	Variant string
}

func (u Use) String() string {
	if u.Variant == "" {
		return u.Name
	}
	return u.Name + "=" + u.Variant
}

// Variant is one alternative of an external service.
type Variant struct {
	Env     map[string]string
	Secrets []string
}

// Snapshot identifies a service volume and the repository script that prepares it.
type Snapshot struct {
	Volume  string `json:"volume"`
	Prepare string `json:"prepare"`
}

// Service is one entry of the list.
type Service struct {
	Snapshot *Snapshot
	Name     string
	Kind     Kind
	// Repo is the repository a Compose file or an app belongs to.
	Repo string
	// Path is the Compose file, relative to the repository root.
	Path string
	// ComposeService is the service's name inside the Compose file.
	ComposeService string
	// Provider, Image and Command define an inline or external service.
	Provider string
	Image    string
	Command  string
	// Env is the service's own environment, added on top of what the
	// source gives. An external service has no process, so its env is what
	// it exports.
	Env      map[string]string
	Variants map[string]Variant
	// VariantOrder lists the variants as the file does; the first is the
	// default.
	VariantOrder []string
	// Ports are the container ports an inline container publishes.
	Ports []int
	// Ready is a shell command run inside an inline container until it
	// exits 0.
	Ready string
	// Exports are what tests and apps that use the service get, with
	// {host}, {port} and {port:N} replaced once it runs.
	Exports map[string]string
	Source  Source
	// Uses are the services an app needs.
	Uses []Use
}

// List is a project: its repositories and one list of services.
type List struct {
	Name string
	// Repos maps a repository's name to where it is: a path on this machine
	// in a local list, a Git remote URL in a committed one.
	Repos    map[string]string
	Services map[string]Service
}

type fileList struct {
	Schema   string                 `json:"$schema"`
	Name     string                 `json:"name"`
	Repos    map[string]string      `json:"repos"`
	Services map[string]fileService `json:"services"`
}

type fileService struct {
	Snapshot *Snapshot         `json:"snapshot"`
	Provider string            `json:"provider"`
	Image    string            `json:"image"`
	Command  string            `json:"command"`
	From     string            `json:"from"`
	Service  string            `json:"service"`
	App      string            `json:"app"`
	Source   string            `json:"source"`
	Uses     []string          `json:"uses"`
	Env      map[string]string `json:"env"`
	Variants orderedVariants   `json:"variants"`
	Ports    []int             `json:"ports"`
	Ready    string            `json:"ready"`
	Exports  map[string]string `json:"exports"`
}

type fileVariant struct {
	Env     map[string]string `json:"env"`
	Secrets []string          `json:"secrets"`
}

// Parse decodes and validates a list. Unknown keys are rejected, so a key
// Redpact does not support yet is never silently ignored.
func Parse(data []byte) (List, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var raw fileList
	if err := dec.Decode(&raw); err != nil {
		return List{}, err
	}
	var problems []error
	if !validName(raw.Name) {
		problems = append(problems, fmt.Errorf("name %q must be lowercase letters, digits, - and _", raw.Name))
	}
	if len(raw.Repos) == 0 {
		problems = append(problems, errors.New("repos: at least one repository is required"))
	}
	for _, name := range sortedKeys(raw.Repos) {
		if !validName(name) {
			problems = append(problems, fmt.Errorf("repos: repository name %q must be lowercase letters, digits, - and _", name))
		}
		if raw.Repos[name] == "" {
			problems = append(problems, fmt.Errorf("repos.%q: location is required", name))
		}
	}

	list := List{Name: raw.Name, Repos: raw.Repos, Services: map[string]Service{}}
	for _, name := range sortedKeys(raw.Services) {
		svc, err := parseService(name, raw.Services[name], raw.Repos)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		list.Services[name] = svc
	}
	if len(problems) > 0 {
		return List{}, errors.Join(problems...)
	}
	for _, name := range sortedKeys(list.Services) {
		for _, u := range list.Services[name].Uses {
			if err := checkUse(list, u); err != nil {
				problems = append(problems, fmt.Errorf("services.%q: uses: %w", name, err))
			}
		}
	}
	if len(problems) > 0 {
		return List{}, errors.Join(problems...)
	}
	if cycle := findCycle(list); cycle != nil {
		return List{}, fmt.Errorf("services: uses form a cycle: %s", strings.Join(cycle, " → "))
	}
	return list, nil
}

func parseService(name string, f fileService, repos map[string]string) (Service, error) {
	var problems []error
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Errorf("services.%q: "+format, append([]any{name}, args...)...))
	}
	if !validName(name) {
		add("service name must be lowercase letters, digits, - and _")
	}
	sources := 0
	for _, set := range []bool{f.Provider != "", f.From != "", f.App != ""} {
		if set {
			sources++
		}
	}
	svc := Service{Name: name, Snapshot: f.Snapshot, Env: f.Env, Ports: f.Ports, Ready: f.Ready, Exports: f.Exports}
	switch {
	case sources != 1:
		add("set exactly one of provider, from or app")
	case f.From != "":
		svc.Kind = Compose
		repo, path, _ := strings.Cut(f.From, "/")
		if _, ok := repos[repo]; !ok {
			add("from: unknown repository %q", repo)
		}
		if path == "" || !filepath.IsLocal(path) {
			add("from: write <repository>/<path>, with a relative path inside the repository")
		}
		svc.Repo, svc.Path, svc.ComposeService = repo, path, name
		if f.Service != "" {
			svc.ComposeService = f.Service
		}
	case f.App != "":
		svc.Kind, svc.Repo = App, f.App
		if _, ok := repos[f.App]; !ok {
			add("app: unknown repository %q", f.App)
		}
		src, err := parseSource(f.Source)
		if err != nil {
			add("%v", err)
		}
		svc.Source = src
	default:
		svc.Provider, svc.Image, svc.Command = f.Provider, f.Image, f.Command
		switch f.Provider {
		case "container":
			svc.Kind = Inline
			if f.Image == "" {
				add("image is required for a container")
			}
		case "process":
			svc.Kind = Inline
			if f.Command == "" {
				add("command is required for a process")
			}
		case "external":
			svc.Kind = External
		default:
			add("unknown provider %q; use container, process or external", f.Provider)
		}
	}
	if seed := f.Snapshot; seed != nil {
		if f.From == "" && f.Provider != "container" {
			add("snapshot requires a container service")
		}
		if !path.IsAbs(seed.Volume) || path.Clean(seed.Volume) != seed.Volume || seed.Volume == "/" || strings.ContainsAny(seed.Volume, ",:\n") {
			add("snapshot.volume must be a clean absolute directory inside the container")
		}
		if !filepath.IsLocal(seed.Prepare) || filepath.Clean(seed.Prepare) != seed.Prepare || seed.Prepare == "." {
			add("snapshot.prepare must name a script inside the repository")
		}
	}
	if f.Service != "" && f.From == "" {
		add("service applies only to a service read with from")
	}
	if f.Source != "" && f.App == "" {
		add("source applies only to an app")
	}
	if len(f.Uses) > 0 && f.App == "" {
		add("uses: only an app uses other services")
	}
	for _, s := range f.Uses {
		u, err := ParseUse(s)
		if err != nil {
			add("uses: %v", err)
			continue
		}
		svc.Uses = append(svc.Uses, u)
	}
	if len(f.Variants.m) > 0 && f.Provider != "external" {
		add("variants apply only to an external service")
	}
	if len(f.Variants.m) > 0 {
		svc.Variants = map[string]Variant{}
		svc.VariantOrder = f.Variants.order
	}
	for _, v := range sortedKeys(f.Variants.m) {
		if !validName(v) {
			add("variants: name %q must be lowercase letters, digits, - and _", v)
		}
		checkEnvNames(f.Variants.m[v].Env, func(n string) { add("variants.%q.env: invalid variable name %q", v, n) })
		svc.Variants[v] = Variant{Env: f.Variants.m[v].Env, Secrets: f.Variants.m[v].Secrets}
	}
	checkEnvNames(f.Env, func(n string) { add("env: invalid variable name %q", n) })
	for _, err := range checkStartKeys(svc) {
		add("%v", err)
	}
	if len(problems) > 0 {
		return Service{}, errors.Join(problems...)
	}
	return svc, nil
}

func parseSource(s string) (Source, error) {
	switch {
	case s == "" || s == "base":
		return Source{Kind: Base}, nil
	case strings.HasPrefix(s, "pin:") && len(s) > len("pin:"):
		return Source{Kind: Pin, Rev: strings.TrimPrefix(s, "pin:")}, nil
	default:
		return Source{}, fmt.Errorf("source %q: use base or pin:<revision>", s)
	}
}

// ParseUse reads "name" or "name=variant".
func ParseUse(s string) (Use, error) {
	name, variant, hasVariant := strings.Cut(s, "=")
	if !validName(name) || (hasVariant && !validName(variant)) {
		return Use{}, fmt.Errorf("%q: write a service name, or name=variant", s)
	}
	return Use{Name: name, Variant: variant}, nil
}

func checkUse(list List, u Use) error {
	svc, ok := list.Services[u.Name]
	if !ok {
		return fmt.Errorf("unknown service %q", u.Name)
	}
	if u.Variant == "" {
		return nil
	}
	if _, ok := svc.Variants[u.Variant]; !ok {
		return fmt.Errorf("service %q has no variant %q", u.Name, u.Variant)
	}
	return nil
}

// findCycle returns the names along a cycle of uses, or nil.
func findCycle(list List) []string {
	const (
		unseen = iota
		open
		done
	)
	state := map[string]int{}
	var path []string
	var visit func(name string) []string
	visit = func(name string) []string {
		switch state[name] {
		case open:
			start := slices.Index(path, name)
			return append(slices.Clone(path[start:]), name)
		case done:
			return nil
		}
		state[name] = open
		path = append(path, name)
		for _, u := range list.Services[name].Uses {
			if c := visit(u.Name); c != nil {
				return c
			}
		}
		path = path[:len(path)-1]
		state[name] = done
		return nil
	}
	for _, name := range sortedKeys(list.Services) {
		if c := visit(name); c != nil {
			return c
		}
	}
	return nil
}

// Resolved is one service a test gets.
type Resolved struct {
	Service Service
	// Variant is the external variant picked, empty for the default.
	Variant string
	// Named is true when the test names the service itself.
	Named bool
	// UsedBy lists the apps that need it, in the order they were reached.
	UsedBy []string
	// Self is true for an app of the test's own repository, which runs the
	// worktree's code rather than its Source.
	Self bool
}

func (r Resolved) String() string {
	s := Use{Name: r.Service.Name, Variant: r.Variant}.String()
	if r.Named {
		s += " named"
	} else {
		s += " used by " + strings.Join(r.UsedBy, ", ")
	}
	if r.Self {
		s += " self"
	}
	return s
}

// Resolve returns every service a test of repository self gets when it names
// uses: the named ones first, then what the named apps use, each once.
func Resolve(list List, uses []Use, self string) ([]Resolved, error) {
	var out []Resolved
	at := map[string]int{}
	queue := []string{}
	add := func(u Use, by string) error {
		if err := checkUse(list, u); err != nil {
			return err
		}
		if i, ok := at[u.Name]; ok {
			r := &out[i]
			if u.Variant != "" && r.Variant != "" && u.Variant != r.Variant {
				return fmt.Errorf("service %q is asked for with two variants, %q and %q", u.Name, r.Variant, u.Variant)
			}
			if u.Variant != "" {
				r.Variant = u.Variant
			}
			if by == "" {
				r.Named = true
			} else if !slices.Contains(r.UsedBy, by) {
				r.UsedBy = append(r.UsedBy, by)
			}
			return nil
		}
		svc := list.Services[u.Name]
		r := Resolved{Service: svc, Variant: u.Variant, Named: by == "", Self: svc.Kind == App && svc.Repo == self}
		if by != "" {
			r.UsedBy = []string{by}
		}
		at[u.Name] = len(out)
		out = append(out, r)
		queue = append(queue, u.Name)
		return nil
	}
	for _, u := range uses {
		if err := add(u, ""); err != nil {
			return nil, err
		}
	}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		for _, u := range list.Services[name].Uses {
			if err := add(u, name); err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	return out, nil
}

// ComposeService is what Redpact read from one service of a Compose file.
type ComposeService struct {
	Image string
	Env   map[string]string
	// Ports are the container ports the service publishes.
	Ports []int
	// Command replaces the image's command, empty to keep it.
	Command []string
	// Ready is the healthcheck command, empty when there is none.
	Ready []string
	// Mounts are the bind mounts, all inside the repository. Named volumes
	// are left out: each run starts from a fresh, empty volume.
	Mounts []Mount
	// Build is true when the service builds its image.
	Build bool
	// Unsupported lists keys Redpact cannot honour, each with its path.
	Unsupported []string
}

// Mount is a folder or file of a repository mounted into a container.
type Mount struct {
	Source, Target string
	ReadOnly       bool
}

// ComposeFile is what one Compose file defines.
type ComposeFile struct {
	Services map[string]ComposeService
	// Warnings are variables the file interpolates that have no value.
	// Compose replaces them with an empty string, which hides a missing
	// password or URL, so they count as problems.
	Warnings []string
}

// CheckCompose reports why a Compose service cannot be used, or nil.
func CheckCompose(c ComposeService) error {
	var problems []error
	if c.Build {
		problems = append(problems, errors.New("build: Redpact does not build images from Compose; publish an image or define the service inline"))
	}
	if c.Image == "" && !c.Build {
		problems = append(problems, errors.New("image is required"))
	}
	for _, u := range c.Unsupported {
		problems = append(problems, errors.New(u))
	}
	return errors.Join(problems...)
}

func validName(s string) bool {
	if s == "" {
		return false
	}
	for i, c := range s {
		ok := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || (i > 0 && (c == '-' || c == '_'))
		if !ok {
			return false
		}
	}
	return true
}

func checkEnvNames(env map[string]string, bad func(string)) {
	for _, n := range sortedKeys(env) {
		if !validEnvName(n) {
			bad(n)
		}
	}
}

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
