// Package schema holds the JSON Schemas of the files people and agents
// write: a repository's settings, the machine's config.json and a
// project's service list. The runtime serves them and `redpact schema`
// prints them; they are never published at an address of their own.
// Answers have no schema here: they are the Go structs in internal/api.
package schema

import (
	"embed"
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

// Dialect is the JSON Schema version every schema here is written in.
const Dialect = "https://json-schema.org/draft/2020-12/schema"

const suffix = ".schema.json"

//go:embed *.schema.json
var files embed.FS

// Names lists the schemas by name, sorted: config, settings and stack.
func Names() []string {
	entries, _ := fs.ReadDir(files, ".") // The embedded root always reads.
	var names []string
	for _, e := range entries {
		names = append(names, strings.TrimSuffix(e.Name(), suffix))
	}
	slices.Sort(names)
	return names
}

// Read returns the schema called name, or an error wrapping
// fs.ErrNotExist for a name Names does not list.
func Read(name string) ([]byte, error) {
	if !slices.Contains(Names(), name) {
		return nil, fmt.Errorf("no schema %q: %w", name, fs.ErrNotExist)
	}
	return files.ReadFile(name + suffix)
}
