package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseResults(t *testing.T) {
	tests := []struct {
		name    string
		results string
		want    *Results
		wantErr string
	}{
		{name: "junit files", results: `{"format": "junit", "path": "build/test-results/**/*.xml"}`,
			want: &Results{Format: JUnit, Path: "build/test-results/**/*.xml"}},
		{name: "go test -json output", results: `{"format": "go-json"}`, want: &Results{Format: GoJSON}},
		{name: "vitest json file", results: `{"format": "vitest-json", "path": "report.json"}`,
			want: &Results{Format: VitestJSON, Path: "report.json"}},
		{name: "unknown format", results: `{"format": "tap"}`, wantErr: `results.format: unknown format "tap"`},
		{name: "missing format", results: `{"path": "x.xml"}`, wantErr: "results.format is required"},
		{name: "junit needs a path", results: `{"format": "junit"}`, wantErr: "results.path is required for junit"},
		{name: "path outside the folder", results: `{"format": "junit", "path": "../x/*.xml"}`, wantErr: "results.path: invalid glob"},
		{name: "unknown key", results: `{"format": "junit", "path": "x.xml", "merge": true}`, wantErr: "unknown field"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := `{"tests": {"unit": {"mode": "in-process", "command": "x", "results": ` + tt.results + `}}}`
			got, _, err := Parse([]byte(data))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if !reflect.DeepEqual(got.Tests["unit"].Results, tt.want) {
				t.Fatalf("results = %+v, want %+v", got.Tests["unit"].Results, tt.want)
			}
		})
	}
}
