package config

import (
	"path"
	"slices"
	"strings"
)

// Scope is what a run covers.
type Scope string

const (
	// ScopeChange runs the default tests the changes touch, narrowed where the
	// project says how.
	ScopeChange Scope = "change"
	// ScopeFull runs every default test whole; only a full run may be ready.
	ScopeFull Scope = "full"
	// ScopeNamed runs the tests asked for by name, whole.
	ScopeNamed Scope = "named"
)

// Escalation says why a change run became a full run.
type Escalation string

const (
	EscalationSettingsChanged Escalation = "settings_changed"
	EscalationUnmatchedChange Escalation = "unmatched_change"
	EscalationNoBase          Escalation = "no_base"
)

// Why a run left a test out.
const (
	// Unaffected: no changed file matched its paths.
	Unaffected = "unaffected"
	// NotDefault: a changed file matched its paths, but it is not among the
	// default tests, so only a run that names it covers that change.
	NotDefault = "not_default"
)

// SettingsFile is where a repository keeps its Redpact settings, relative to
// the worktree root.
const SettingsFile = ".redpact/settings.json"

// Skip is a test a run left out: a default test a change run did not need,
// or one the changes touch that is not a default test.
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
	// Settings is true when the settings are known to differ from those of
	// the worktree's last full run. Files cannot tell when people keep the
	// settings out of Git.
	Settings bool
}

// Selection is what a run will run.
type Selection struct {
	Scope     Scope
	Escalated Escalation
	// Tests run in this order; a narrowed one carries its change command.
	Tests   []Def
	Skipped []Skip
}

// Select picks a run's tests. Names win over the asked scope; a change run
// becomes full when picking would be a guess.
func Select(defs map[string]Def, defaults, names []string, asked Scope, ch Changes) (Selection, error) {
	if len(names) > 0 {
		tests, err := SelectTests(defs, defaults, names)
		return Selection{Scope: ScopeNamed, Tests: tests}, err
	}
	tests, err := SelectTests(defs, defaults, nil)
	if err != nil {
		return Selection{}, err
	}
	beyond := touchedBeyond(defs, tests, ch.Files)
	if asked != ScopeChange {
		return Selection{Scope: ScopeFull, Tests: tests, Skipped: beyond}, nil
	}
	if why := escalation(defs, ch); why != "" {
		return Selection{Scope: ScopeFull, Escalated: why, Tests: tests, Skipped: beyond}, nil
	}
	out := Selection{Scope: ScopeChange, Tests: []Def{}}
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
	out.Skipped = append(out.Skipped, beyond...)
	return out, nil
}

// touchedBeyond lists the tests whose paths a changed file matches but that
// are not among the default ones. No run without names covers them, full or
// not, so their changes would otherwise go untested without a word.
func touchedBeyond(defs map[string]Def, defaults []Def, files []string) []Skip {
	var out []Skip
	for _, name := range sortedKeys(defs) {
		if slices.ContainsFunc(defaults, func(d Def) bool { return d.Name == name }) {
			continue
		}
		if slices.ContainsFunc(files, func(f string) bool { return matchesAny(defs[name].Paths, f) }) {
			out = append(out, Skip{Name: name, Reason: NotDefault})
		}
	}
	return out
}

func escalation(defs map[string]Def, ch Changes) Escalation {
	if ch.Base == "" {
		return EscalationNoBase
	}
	if ch.Settings || slices.Contains(ch.Files, SettingsFile) {
		return EscalationSettingsChanged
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
			return EscalationUnmatchedChange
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
