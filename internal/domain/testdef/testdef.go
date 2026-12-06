// Package testdef describes the test commands a project declares.
package testdef

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// Mode says whether the tests call the app in-process or reach a running app
// from outside.
type Mode string

const (
	InProcess    Mode = "in-process"
	OutOfProcess Mode = "out-of-process"
)

// Env is what a test adds to the environment the caller allows.
type Env struct {
	// Passthrough names extra variables taken from the caller.
	Passthrough []string
	// Set fixes values regardless of the caller.
	Set map[string]string
}

// DefaultTimeout stops a test command that runs longer.
const DefaultTimeout = 30 * time.Minute

// Def is one named test command. Its exit code says whether it passed.
type Def struct {
	Name string
	Mode Mode
	// Dir is the folder the command runs in, relative to the worktree root;
	// empty means the root.
	Dir     string
	Command string
	Env     Env
	// Timeout stops the command and its child processes.
	Timeout time.Duration
	// Paths are globs of the files the test checks; a change run skips the
	// test when no changed file matches one. Empty means every file.
	Paths []string
	// ChangeCommand replaces Command in a change run; the project's own tool
	// narrows the cases with it (decision 0016).
	ChangeCommand string
	// Uses names the services the test needs from the project's list
	// (decision 0019), as "name" or "name=variant".
	Uses []string
	// Narrowed is true when Command is the change command.
	Narrowed bool
	// Results says where the command writes per-case results; nil when it
	// does not (decision 0020).
	Results *Results
}

// Format is how a test's per-case results are written.
type Format string

const (
	// JUnit is JUnit XML as Gradle, Maven Surefire and many others write it.
	JUnit Format = "junit"
	// GoJSON is the event stream of `go test -json`.
	GoJSON Format = "go-json"
	// VitestJSON is what Vitest's json reporter writes.
	VitestJSON Format = "vitest-json"
)

// Results says where a test's per-case results are. They refine a failure;
// the exit code still decides it.
type Results struct {
	Format Format
	// Path is a glob relative to the test's folder; empty means the
	// command's own output, which only the JSON formats allow.
	Path string
}

// ErrNoMatch means the selection resolved to no tests.
var ErrNoMatch = errors.New("no tests matched")

// Select picks the tests to run: the named ones, else the default list, else
// every in-process test. The result is in a stable order.
func Select(defs map[string]Def, defaults, names []string) ([]Def, error) {
	if len(names) == 0 {
		names = defaults
	}
	if len(names) == 0 {
		return inProcess(defs)
	}
	var out []Def
	seen := map[string]bool{}
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		def, ok := defs[name]
		if !ok {
			return nil, fmt.Errorf("%w: unknown test %q", ErrNoMatch, name)
		}
		out = append(out, def)
	}
	return out, nil
}

func inProcess(defs map[string]Def) ([]Def, error) {
	var out []Def
	for _, def := range defs {
		if def.Mode == InProcess {
			out = append(out, def)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: no in-process tests and no default list", ErrNoMatch)
	}
	slices.SortFunc(out, func(a, b Def) int {
		if a.Name < b.Name {
			return -1
		}
		if a.Name > b.Name {
			return 1
		}
		return 0
	})
	return out, nil
}
