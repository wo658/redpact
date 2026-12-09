package schema

import (
	"encoding/json"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
)

func TestNames(t *testing.T) {
	if got, want := Names(), []string{"config", "settings", "stack"}; !slices.Equal(got, want) {
		t.Fatalf("Names() = %v, want %v", got, want)
	}
}

func TestRead(t *testing.T) {
	tests := []struct {
		name  string
		title string
	}{
		{name: "settings", title: "Redpact settings"},
		{name: "config", title: "Redpact machine settings"},
		{name: "stack", title: "Redpact project service list"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := Read(tt.name)
			if err != nil {
				t.Fatal(err)
			}
			var doc map[string]any
			if err := json.Unmarshal(data, &doc); err != nil {
				t.Fatalf("not JSON: %v", err)
			}
			if doc["title"] != tt.title || doc["$schema"] != Dialect {
				t.Fatalf("title %v, $schema %v", doc["title"], doc["$schema"])
			}
			// Schemas are served by the runtime and printed by the CLI,
			// never published at an address of their own.
			if _, ok := doc["$id"]; ok || strings.Contains(string(data), "redpact.dev") {
				t.Fatalf("%s names a public address", tt.name)
			}
			// A file may keep a $schema line for editors; it stays valid.
			props, _ := doc["properties"].(map[string]any)
			if _, ok := props["$schema"]; !ok {
				t.Fatalf("%s does not accept a $schema property", tt.name)
			}
		})
	}
}

func TestReadUnknown(t *testing.T) {
	for _, name := range []string{"", "test-output", "settings.schema.json", "../go.mod"} {
		if _, err := Read(name); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Read(%q) = %v, want fs.ErrNotExist", name, err)
		}
	}
}
