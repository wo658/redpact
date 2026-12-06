package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/domain/diagram"
)

type fakeDiagrams struct {
	err  error
	dir  string
	page string
}

func (f *fakeDiagrams) SubmitDiagram(_ context.Context, dir string, page []byte) (SubmittedDiagram, error) {
	f.dir, f.page = dir, string(page)
	if f.err != nil {
		return SubmittedDiagram{}, f.err
	}
	return SubmittedDiagram{
		Diagram: diagram.Diagram{ProjectID: "community", UpdatedAt: time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC), Bytes: len(page)},
		Link:    "http://127.0.0.1:7357/api/projects/community/diagram/page?v=1",
	}, nil
}

func readPage(path string) ([]byte, error) {
	switch path {
	case "/repo/sub/arch.html":
		return []byte("<!doctype html><svg></svg>"), nil
	case "/repo/sub/huge.html":
		return bytes.Repeat([]byte("a"), diagram.MaxBytes+1), nil
	}
	return nil, errors.New("no such file")
}

func runDiagram(t *testing.T, f *fakeDiagrams, args ...string) (int, map[string]any) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	env := Env{Dir: "/repo/sub", Stdout: &stdout, Stderr: &stderr, ReadFile: readPage}
	if f != nil {
		env.Diagrams = f
	}
	code := Run(context.Background(), append([]string{"project", "diagram"}, args...), env)
	var out map[string]any
	if stdout.Len() > 0 {
		if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
			t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
		}
	}
	return code, out
}

func TestProjectDiagram(t *testing.T) {
	f := &fakeDiagrams{}
	code, out := runDiagram(t, f, "arch.html")
	if code != ExitPassed || f.dir != "/repo/sub" || f.page != "<!doctype html><svg></svg>" {
		t.Fatalf("code %d, submitted %q from %q", code, f.page, f.dir)
	}
	if out["ok"] != true || out["project"] != "community" || out["updatedAt"] != "2026-12-04T09:00:00Z" || out["bytes"] != float64(26) ||
		out["link"] != "http://127.0.0.1:7357/api/projects/community/diagram/page?v=1" || out["next"] == nil {
		t.Fatalf("out = %v", out)
	}
}

func TestProjectDiagramErrors(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		f        *fakeDiagrams
		wantExit int
		wantCode string
		// wantSent is whether the page reached the runtime.
		wantSent bool
	}{
		{"no file", nil, &fakeDiagrams{}, ExitInput, "", false},
		{"two files", []string{"a.html", "b.html"}, &fakeDiagrams{}, ExitInput, "", false},
		{"a flag", []string{"arch.html", "--replace"}, &fakeDiagrams{}, ExitInput, "", false},
		{"an unreadable file", []string{"missing.html"}, &fakeDiagrams{}, ExitInput, "page_unreadable", false},
		{"a page over the limit", []string{"huge.html"}, &fakeDiagrams{}, ExitInput, "too_large", false},
		{"an empty page", []string{"arch.html"}, &fakeDiagrams{err: codedError{code: "invalid_request", message: "the page is empty"}}, ExitInput, "invalid_request", true},
		{"outside a worktree", []string{"arch.html"}, &fakeDiagrams{err: &runner.Error{Code: runner.NoWorktree, Err: errors.New("not a git repository")}}, ExitInput, "no_worktree", true},
		{"git missing", []string{"arch.html"}, &fakeDiagrams{err: &runner.Error{Code: runner.GitMissing, Err: errors.New("no git")}}, ExitEnv, "git_missing", true},
		{"an old runtime", []string{"arch.html"}, &fakeDiagrams{err: codedError{code: "runtime_mismatch", message: "old"}}, ExitEnv, "runtime_mismatch", true},
		{"a code the command does not know", []string{"arch.html"}, &fakeDiagrams{err: codedError{code: "shutting_down", message: "x"}}, ExitEnv, "internal", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out := runDiagram(t, tt.f, tt.args...)
			if code != tt.wantExit {
				t.Fatalf("exit = %d, want %d (%v)", code, tt.wantExit, out)
			}
			if sent := tt.f.page != ""; sent != tt.wantSent {
				t.Fatalf("page sent = %v, want %v", sent, tt.wantSent)
			}
			if tt.wantCode == "" {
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

func TestProjectDiagramWithoutDataFolder(t *testing.T) {
	code, out := runDiagram(t, nil, "arch.html")
	if code != ExitEnv || out["error"].(map[string]any)["code"] != "internal" {
		t.Fatalf("exit %d, out %v", code, out)
	}
}

func TestProjectDiagramOutputFollowsItsSchema(t *testing.T) {
	s := schema(t, "project-output.schema.json")
	_, out := runDiagram(t, &fakeDiagrams{}, "arch.html")
	declared(t, "project diagram", s, out)
	codes := s["properties"].(map[string]any)["error"].(map[string]any)["properties"].(map[string]any)["code"].(map[string]any)["enum"].([]any)
	for _, code := range diagramCodes {
		if !slices.Contains(codes, any(code)) {
			t.Errorf("project diagram: error code %q is not in the schema", code)
		}
	}
	if !strings.Contains(s["description"].(string), "diagram") {
		t.Errorf("the schema's description does not name `redpact project diagram`")
	}
}
