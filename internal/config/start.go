package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// orderedVariants keeps the variants in the order the file lists them, since
// the first is the default.
type orderedVariants struct {
	m     map[string]fileVariant
	order []string
}

func (v *orderedVariants) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok != json.Delim('{') {
		return errors.New("variants must be an object")
	}
	v.m = map[string]fileVariant{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		name, _ := tok.(string)
		var fv fileVariant
		if err := dec.Decode(&fv); err != nil {
			return fmt.Errorf("variants.%q: %w", name, err)
		}
		if _, dup := v.m[name]; !dup {
			v.order = append(v.order, name)
		}
		v.m[name] = fv
	}
	_, err = dec.Token()
	return err
}

var placeholder = regexp.MustCompile(`\{[a-z]+(?::[0-9]+)?\}`)

// checkStartKeys reports keys that do not fit the service's kind, and
// placeholders that can never be filled in.
func checkStartKeys(svc Service) []error {
	var problems []error
	add := func(format string, args ...any) { problems = append(problems, fmt.Errorf(format, args...)) }
	container := svc.Kind == ServiceKindInline && svc.Provider == "container"
	if len(svc.Ports) > 0 && !container {
		add("ports apply only to a container")
	}
	if svc.Ready != "" && !container {
		add("ready applies only to a container")
	}
	for _, p := range svc.Ports {
		if p < 1 || p > 65535 {
			add("ports: %d is not a port", p)
		}
	}
	if svc.Kind == ServiceKindExternal {
		if len(svc.Exports) > 0 {
			add("exports: an external service exports its env and its variants' env")
		}
		for _, env := range append([]map[string]string{svc.Env}, variantEnvs(svc)...) {
			for _, k := range sortedKeys(env) {
				if placeholder.MatchString(env[k]) {
					add("env.%s: an external service has no host or port to fill in", k)
				}
			}
		}
		return problems
	}
	checkEnvNames(svc.Exports, func(n string) { add("exports: invalid variable name %q", n) })
	for _, k := range sortedKeys(svc.Exports) {
		for _, ph := range placeholder.FindAllString(svc.Exports[k], -1) {
			name, port, hasPort := strings.Cut(strings.Trim(ph, "{}"), ":")
			switch {
			case name == "host" && !hasPort, name == "port" && !hasPort:
			case name == "port":
				n, _ := strconv.Atoi(port)
				if svc.Kind != ServiceKindCompose && !slices.Contains(svc.Ports, n) {
					add("exports.%s: %s is not in ports", k, ph)
				}
			default:
				add("exports.%s: unknown placeholder %s; use {host}, {port} or {port:N}", k, ph)
			}
		}
	}
	return problems
}

func variantEnvs(svc Service) []map[string]string {
	var out []map[string]string
	for _, v := range sortedKeys(svc.Variants) {
		out = append(out, svc.Variants[v].Env)
	}
	return out
}

// Order returns the resolved services so that every service comes after the
// ones it uses, keeping the given order otherwise.
func Order(resolved []Resolved) []Resolved {
	at := map[string]int{}
	for i, r := range resolved {
		at[r.Service.Name] = i
	}
	seen := map[string]bool{}
	out := make([]Resolved, 0, len(resolved))
	var visit func(i int)
	visit = func(i int) {
		r := resolved[i]
		if seen[r.Service.Name] {
			return
		}
		seen[r.Service.Name] = true
		for _, u := range r.Service.Uses {
			if j, ok := at[u.Name]; ok {
				visit(j)
			}
		}
		out = append(out, r)
	}
	for i := range resolved {
		visit(i)
	}
	return out
}

// Endpoint is where a started service listens.
type Endpoint struct {
	Host string
	// Port is the port of an app or a process.
	Port int
	// Ports maps a container's ports to the host ports they are published on.
	Ports map[int]int
}

// main is the port {port} stands for: an app's port, or the lowest
// container port's host port.
func (e Endpoint) main() int {
	if e.Port != 0 {
		return e.Port
	}
	keys := make([]int, 0, len(e.Ports))
	for k := range e.Ports {
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return 0
	}
	return e.Ports[slices.Min(keys)]
}

// Expand replaces {host}, {port} and {port:N} in s.
func Expand(s string, ep Endpoint) (string, error) {
	var problems []error
	out := placeholder.ReplaceAllStringFunc(s, func(ph string) string {
		name, port, hasPort := strings.Cut(strings.Trim(ph, "{}"), ":")
		switch {
		case name == "host" && !hasPort:
			return ep.Host
		case name == "port" && !hasPort:
			if p := ep.main(); p != 0 {
				return strconv.Itoa(p)
			}
			problems = append(problems, errors.New("{port}: the service publishes no port"))
		case name == "port":
			n, _ := strconv.Atoi(port)
			if p, ok := ep.Ports[n]; ok {
				return strconv.Itoa(p)
			}
			problems = append(problems, fmt.Errorf("%s: the service does not publish port %d", ph, n))
		default:
			problems = append(problems, fmt.Errorf("unknown placeholder %s", ph))
		}
		return ph
	})
	return out, errors.Join(problems...)
}

// PickVariant returns the variant a use asked for, or the service's first.
func PickVariant(svc Service, asked string) string {
	if asked != "" || len(svc.VariantOrder) == 0 {
		return asked
	}
	return svc.VariantOrder[0]
}

// EnvPrefix is the start of the variables Redpact exports for a service:
// its name in capitals with - as _.
func EnvPrefix(name string) string {
	return strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
}

// Exports returns what tests and apps that use a running service get: the
// service's address under its own prefix, then its exports filled in. An
// external service gives its env and its variant's.
func Exports(svc Service, variant string, ep Endpoint) (map[string]string, error) {
	out := map[string]string{}
	if svc.Kind == ServiceKindExternal {
		for k, v := range svc.Env {
			out[k] = v
		}
		for k, v := range svc.Variants[PickVariant(svc, variant)].Env {
			out[k] = v
		}
		return out, nil
	}
	prefix := EnvPrefix(svc.Name)
	out[prefix+"_HOST"] = ep.Host
	if p := ep.main(); p != 0 {
		out[prefix+"_PORT"] = strconv.Itoa(p)
	}
	if ep.Port != 0 {
		out[prefix+"_URL"] = "http://" + ep.Host + ":" + strconv.Itoa(ep.Port)
	}
	for c, h := range ep.Ports {
		out[prefix+"_PORT_"+strconv.Itoa(c)] = strconv.Itoa(h)
	}
	var problems []error
	for _, k := range sortedKeys(svc.Exports) {
		v, err := Expand(svc.Exports[k], ep)
		if err != nil {
			problems = append(problems, fmt.Errorf("exports.%s: %w", k, err))
		}
		out[k] = v
	}
	return out, errors.Join(problems...)
}
