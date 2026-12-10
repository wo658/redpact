package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/wo658/redpact/internal/api"
)

// fakeDiagrams stands in for the runtime: it answers with out or fails
// with err.
type fakeDiagrams struct {
	out  api.ProjectOutput
	err  error
	sent *api.DiagramRequest
}

func (f *fakeDiagrams) Diagram(_ context.Context, req api.DiagramRequest) (api.ProjectOutput, error) {
	f.sent = &req
	return f.out, f.err
}

func readPage(path string) ([]byte, error) {
	if path == "/repo/sub/arch.html" {
		return []byte("<!doctype html><svg></svg>"), nil
	}
	return nil, errors.New("no such file")
}

func runDiagram(t *testing.T, f *fakeDiagrams, args ...string) (int, map[string]any) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	env := Env{Dir: "/repo/sub", Stdout: &stdout, Stderr: &stderr, ReadFile: readPage, Diagrams: f}
	code := Run(context.Background(), append([]string{"project", "diagram"}, args...), env)
	var out map[string]any
	if stdout.Len() > 0 {
		if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
			t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
		}
	}
	return code, out
}

// The CLI reads the page, which lives in the caller's sandbox, sends its
// bytes and prints the runtime's answer as it is.
func TestProjectDiagram(t *testing.T) {
	kept := api.ProjectOutput{OK: true, Project: "community", Bytes: 26, Link: "http://127.0.0.1:7357/x", Next: &api.Next{Guide: api.GuideSetupDiagram}}
	tests := []struct {
		name     string
		args     []string
		f        *fakeDiagrams
		wantExit int
		// wantCode is the printed error code, "" for none or no JSON.
		wantCode string
		wantSent bool
	}{
		{"a page kept", []string{"arch.html"}, &fakeDiagrams{out: kept}, ExitPassed, "", true},
		{"no file", nil, &fakeDiagrams{}, ExitInput, "", false},
		{"two files", []string{"a.html", "b.html"}, &fakeDiagrams{}, ExitInput, "", false},
		{"a flag", []string{"arch.html", "--replace"}, &fakeDiagrams{}, ExitInput, "", false},
		{"an unreadable file", []string{"missing.html"}, &fakeDiagrams{}, ExitInput, "page_unreadable", false},
		{"a refusal", []string{"arch.html"}, &fakeDiagrams{out: api.ProjectOutput{Error: &api.Problem{Code: "too_large", Message: "x"}, Next: &api.Next{Guide: api.GuideSetupErrors}}}, ExitInput, "too_large", true},
		{"outside a worktree", []string{"arch.html"}, &fakeDiagrams{out: api.ProjectOutput{Error: &api.Problem{Code: "no_worktree", Message: "x"}, Next: &api.Next{Guide: api.GuideSetupErrors}}}, ExitInput, "no_worktree", true},
		{"git missing", []string{"arch.html"}, &fakeDiagrams{out: api.ProjectOutput{Error: &api.Problem{Code: "git_missing", Message: "x"}, Next: &api.Next{Guide: api.GuideSetupErrors}}}, ExitEnv, "git_missing", true},
		{"an old runtime", []string{"arch.html"}, &fakeDiagrams{err: &api.Error{Code: "runtime_mismatch", Message: "old"}}, ExitEnv, "runtime_mismatch", true},
		{"no runtime", []string{"arch.html"}, &fakeDiagrams{err: errors.New("no data folder")}, ExitEnv, "internal", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out := runDiagram(t, tt.f, tt.args...)
			if code != tt.wantExit {
				t.Fatalf("exit = %d, want %d (%v)", code, tt.wantExit, out)
			}
			if sent := tt.f.sent != nil; sent != tt.wantSent {
				t.Fatalf("page sent = %v, want %v", sent, tt.wantSent)
			}
			if tt.wantSent {
				want := api.DiagramRequest{Dir: "/repo/sub", HTML: "<!doctype html><svg></svg>", File: tt.args[0]}
				if *tt.f.sent != want {
					t.Fatalf("sent %+v, want %+v", *tt.f.sent, want)
				}
			}
			if tt.wantCode == "" {
				if tt.wantExit == ExitPassed && (out["ok"] != true || out["link"] != kept.Link || out["next"] == nil) {
					t.Fatalf("out = %v", out)
				}
				return
			}
			e, _ := out["error"].(map[string]any)
			if out["ok"] != false || e["code"] != tt.wantCode {
				t.Fatalf("out = %v, want error %s", out, tt.wantCode)
			}
			if tt.wantCode != "internal" && out["next"] == nil {
				t.Fatalf("out = %v, want next", out)
			}
		})
	}
}
