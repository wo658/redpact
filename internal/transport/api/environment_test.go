package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/domain/prereq"
)

// fakeEnvironment answers a fixed state and remembers whether each call
// asked for a fresh one.
type fakeEnvironment struct {
	fresh []bool
}

func (f *fakeEnvironment) State(_ context.Context, fresh bool) prereq.Environment {
	f.fresh = append(f.fresh, fresh)
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	report := prereq.Report{OK: true, Checks: []prereq.Check{{Name: "docker", Kind: prereq.KindDocker, Level: prereq.Warning, Detail: "no Docker host answered", Install: "Start Docker."}}}
	return prereq.NewEnvironment(report, prereq.Runtime{Version: "1.2.3", OS: "darwin", Arch: "arm64", PID: 7, StartedAt: at}, nil, at)
}

func TestEnvironmentFollowsItsSchema(t *testing.T) {
	schema, output := schemaAndOutput(t, "environment-output.schema.json", (&fakeEnvironment{}).State(context.Background(), false))
	sameKeys(t, "environment", schema, output)
	props := schema["properties"].(map[string]any)
	for _, key := range []string{"runtime", "docker"} {
		sameKeys(t, key, props[key].(map[string]any), output[key].(map[string]any))
	}
}

// schemaAndOutput reads a schema at the repository root and an output as
// the API writes it.
func schemaAndOutput(t *testing.T, name string, v any) (schema, output map[string]any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "schema", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out, &output); err != nil {
		t.Fatal(err)
	}
	return schema, output
}

// sameKeys checks that an output object has exactly the keys its schema
// declares and requires, so a field added to one is added to the other.
func sameKeys(t *testing.T, where string, schema, output map[string]any) {
	t.Helper()
	var props, required, keys []string
	for key := range schema["properties"].(map[string]any) {
		props = append(props, key)
	}
	for _, key := range schema["required"].([]any) {
		required = append(required, key.(string))
	}
	for key := range output {
		keys = append(keys, key)
	}
	slices.Sort(props)
	slices.Sort(required)
	slices.Sort(keys)
	if !reflect.DeepEqual(keys, props) || !reflect.DeepEqual(keys, required) {
		t.Errorf("%s: output keys %v, schema declares %v and requires %v", where, keys, props, required)
	}
}

func TestEnvironment(t *testing.T) {
	tests := []struct {
		name      string
		path      string
		wantFresh []bool
	}{
		{name: "polled", path: "/api/environment", wantFresh: []bool{false}},
		{name: "checked anew", path: "/api/environment?fresh=1", wantFresh: []bool{true}},
		{name: "fresh=0 reads the cache", path: "/api/environment?fresh=0", wantFresh: []bool{false}},
		{name: "fresh=true checks anew", path: "/api/environment?fresh=true", wantFresh: []bool{true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			resp := s.do(t, "GET", tt.path, "", nil)
			body := readBody(t, resp)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d: %s", resp.StatusCode, body)
			}
			if !reflect.DeepEqual(s.environ.fresh, tt.wantFresh) {
				t.Fatalf("fresh = %v, want %v", s.environ.fresh, tt.wantFresh)
			}
			var got map[string]any
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"ok", "checkedAt", "runtime", "docker", "checks", "next", "unset"} {
				if _, ok := got[key]; !ok {
					t.Errorf("environment has no %q: %s", key, body)
				}
			}
			wantDocker := map[string]any{"reachable": false, "addr": "", "reason": "no Docker host answered", "fix": "Start Docker."}
			if !reflect.DeepEqual(got["docker"], wantDocker) || got["ok"] != false {
				t.Fatalf("environment = %s", body)
			}
		})
	}
}
