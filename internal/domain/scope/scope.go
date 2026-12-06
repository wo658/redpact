// Package scope decides which tests a run covers: the ones a worktree's
// changes touch, or every default test (decision 0016).
package scope

import (
	"path"
	"slices"
	"strings"

	"github.com/wo658/redpact/internal/domain/testdef"
)

// Scope is what a run covers.
type Scope string

const (
	// Change runs the default tests the changes touch, narrowed where the
	// project says how.
	Change Scope = "change"
	// Full runs every default test whole; only a full run may be ready.
	Full Scope = "full"
	// Named runs the tests asked for by name, whole.
	Named Scope = "named"
)

// Escalation says why a change run became a full run.
type Escalation string

const (
	SettingsChanged Escalation = "settings_changed"
	UnmatchedChange Escalation = "unmatched_change"
	NoBase          Escalation = "no_base"
)

// Unaffected is the reason a test was skipped: no changed file matched its
// paths.
const Unaffected = "unaffected"

// SettingsFile is where a repository keeps its Redpact settings, relative to
// the worktree root.
const SettingsFile = ".redpact/settings.json"

// Skip is a default test a change run left out.
type Skip struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// Changes are the files a worktree changed since it left its base.
type Changes struct {
	// Base is the merge base's commit; empty when there is none.
	Base string
	// Files are slash-separated paths relative to the worktree root.
	Files []string
}

// Selection is what a run will run.
type Selection struct {
	Scope     Scope
	Escalated Escalation
	// Tests run in this order; a narrowed one carries its change command.
	Tests   []testdef.Def
	Skipped []Skip
}

// Select picks a run's tests. Names win over the asked scope; a change run
// becomes full when picking would be a guess.
func Select(defs map[string]testdef.Def, defaults, names []string, asked Scope, ch Changes) (Selection, error) {
	if len(names) > 0 {
		tests, err := testdef.Select(defs, defaults, names)
		return Selection{Scope: Named, Tests: tests}, err
	}
	tests, err := testdef.Select(defs, defaults, nil)
	if err != nil {
		return Selection{}, err
	}
	if asked != Change {
		return Selection{Scope: Full, Tests: tests}, nil
	}
	if why := escalation(defs, ch); why != "" {
		return Selection{Scope: Full, Escalated: why, Tests: tests}, nil
	}
	out := Selection{Scope: Change, Tests: []testdef.Def{}}
	for _, def := range tests {
		if len(def.Paths) > 0 && !slices.ContainsFunc(ch.Files, func(f string) bool { return matchesAny(def.Paths, f) }) {
			out.Skipped = append(out.Skipped, Skip{Name: def.Name, Reason: Unaffected})
			continue
		}
		if def.ChangeCommand != "" {
			def.Command = def.ChangeCommand
			def.Narrowed = true
		}
		out.Tests = append(out.Tests, def)
	}
	return out, nil
}

func escalation(defs map[string]testdef.Def, ch Changes) Escalation {
	if ch.Base == "" {
		return NoBase
	}
	if slices.Contains(ch.Files, SettingsFile) {
		return SettingsChanged
	}
	var claimed [][]string
	for _, def := range defs {
		if len(def.Paths) > 0 {
			claimed = append(claimed, def.Paths)
		}
	}
	// Without any paths nothing is skipped, so nothing can be missed.
	if len(claimed) == 0 {
		return ""
	}
	for _, f := range ch.Files {
		if !slices.ContainsFunc(claimed, func(paths []string) bool { return matchesAny(paths, f) }) {
			return UnmatchedChange
		}
	}
	return ""
}

func matchesAny(patterns []string, file string) bool {
	return slices.ContainsFunc(patterns, func(p string) bool { return Match(p, file) })
}

// Match reports whether a slash-separated path matches a glob: `*`, `?` and
// `[...]` within one path element, and `**` for any number of elements.
func Match(pattern, name string) bool {
	return match(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func match(pattern, name []string) bool {
	for len(pattern) > 0 {
		if pattern[0] == "**" {
			// `**` at the end needs at least one element: web/** is the
			// files under web, not web itself.
			if len(pattern) == 1 {
				return len(name) > 0
			}
			for i := range len(name) + 1 {
				if match(pattern[1:], name[i:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		if ok, err := path.Match(pattern[0], name[0]); err != nil || !ok {
			return false
		}
		pattern, name = pattern[1:], name[1:]
	}
	return len(name) == 0
}

// ValidPattern reports whether a glob can be used in paths: relative,
// slash-separated, without empty, . or .. elements, and well formed.
func ValidPattern(pattern string) bool {
	if pattern == "" || strings.Contains(pattern, `\`) {
		return false
	}
	for _, elem := range strings.Split(pattern, "/") {
		if elem == "" || elem == "." || elem == ".." {
			return false
		}
		if _, err := path.Match(elem, ""); err != nil {
			return false
		}
	}
	return true
}
