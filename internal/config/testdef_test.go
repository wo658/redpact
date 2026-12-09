package config

import (
	"errors"
	"reflect"
	"testing"
)

func TestSelectTests(t *testing.T) {
	defs := map[string]Def{
		"unit":        {Name: "unit", Mode: ModeInProcess},
		"integration": {Name: "integration", Mode: ModeInProcess},
		"api":         {Name: "api", Mode: ModeOutOfProcess},
	}
	tests := []struct {
		name     string
		defaults []string
		names    []string
		want     []string
		wantErr  error
	}{
		{name: "all in-process tests when nothing is named", want: []string{"integration", "unit"}},
		{name: "default list when nothing is named", defaults: []string{"unit", "api"}, want: []string{"unit", "api"}},
		{name: "named tests win over defaults", defaults: []string{"unit"}, names: []string{"api"}, want: []string{"api"}},
		{name: "duplicates run once", names: []string{"unit", "unit"}, want: []string{"unit"}},
		{name: "unknown name", names: []string{"e2e"}, wantErr: ErrNoMatch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SelectTests(defs, tt.defaults, tt.names)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(names(got), tt.want) {
				t.Fatalf("selected = %v, want %v", names(got), tt.want)
			}
		})
	}
}

func TestSelectWithoutInProcessTests(t *testing.T) {
	defs := map[string]Def{"api": {Name: "api", Mode: ModeOutOfProcess}}
	if _, err := SelectTests(defs, nil, nil); !errors.Is(err, ErrNoMatch) {
		t.Fatalf("err = %v, want %v", err, ErrNoMatch)
	}
}

func names(defs []Def) []string {
	if defs == nil {
		return nil
	}
	out := make([]string, 0, len(defs))
	for _, d := range defs {
		out = append(out, d.Name)
	}
	return out
}
