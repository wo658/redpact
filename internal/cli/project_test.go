package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/api"
	"github.com/wo658/redpact/internal/setup"
)

type fakeProjectScanner struct {
	scan setup.ProjectScanResult
	err  error
	dirs []string
}

func (f *fakeProjectScanner) Scan(_ context.Context, dirs []string) (setup.ProjectScanResult, error) {
	f.dirs = dirs
	return f.scan, f.err
}

// fakeProjects stands in for the runtime: it answers with out or fails
// with err.
type fakeProjects struct {
	out    api.ProjectOutput
	err    error
	called string
	check  api.ProjectCheckRequest
	apply  api.ProjectApplyRequest
	save   api.ProjectSaveRequest
}

func (f *fakeProjects) Check(_ context.Context, req api.ProjectCheckRequest) (api.ProjectOutput, error) {
	f.called, f.check = "check", req
	return f.out, f.err
}

func (f *fakeProjects) Apply(_ context.Context, req api.ProjectApplyRequest) (api.ProjectOutput, error) {
	f.called, f.apply = "apply", req
	return f.out, f.err
}

func (f *fakeProjects) Save(_ context.Context, req api.ProjectSaveRequest) (api.ProjectOutput, error) {
	f.called, f.save = "save", req
	return f.out, f.err
}

func readList(path string) ([]byte, error) {
	if path == "/repo/sub/list.json" {
		return []byte(`{"name": "community"}`), nil
	}
	return nil, errors.New("no such file")
}

func runProject(t *testing.T, env Env, args ...string) (int, map[string]any) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	env.Dir, env.Stdout, env.Stderr, env.ReadFile = "/repo/sub", &stdout, &stderr, readList
	code := Run(context.Background(), args, env)
	var out map[string]any
	if stdout.Len() > 0 {
		if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
			t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
		}
	}
	return code, out
}

func TestProjectScan(t *testing.T) {
	f := &fakeProjectScanner{scan: setup.ProjectScanResult{
		Repos:      []setup.ScannedRepo{{Name: "channel-api", Root: "/src/channel-api", Compose: []string{"docker-compose.yml"}}},
		Candidates: []setup.Candidate{{Name: "mysql", From: "channel-api/docker-compose.yml", Image: "mysql:8.4"}},
		Draft:      []byte(`{"name": "channel-api"}`),
	}}
	code, out := runProject(t, Env{ProjectScanner: f}, "project", "scan", "../../src/channel-api", "/src/web")
	if code != ExitPassed || !slices.Equal(f.dirs, []string{"/src/channel-api", "/src/web"}) {
		t.Fatalf("code %d, scanned %v", code, f.dirs)
	}
	if out["draft"].(map[string]any)["name"] != "channel-api" || len(out["candidates"].([]any)) != 1 || out["next"] == nil {
		t.Fatalf("out = %v", out)
	}
	if _, _ = runProject(t, Env{ProjectScanner: f}, "project", "scan"); !slices.Equal(f.dirs, []string{"/repo/sub"}) {
		t.Fatalf("scan without folders read %v, want the current one", f.dirs)
	}
}

func TestProjectAsksTheRuntime(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		out      api.ProjectOutput
		err      error
		wantCall string
		wantCode int
	}{
		{"a check that passes", []string{"project", "check", "list.json"}, api.ProjectOutput{OK: true, State: "passed", Next: "keep it"}, nil, "check", ExitPassed},
		{"a check that finds problems", []string{"project", "check", "list.json"}, api.ProjectOutput{OK: true, State: "broken", Next: "fix"}, nil, "check", ExitFailed},
		{"apply", []string{"project", "apply", "list.json", "--replace"}, api.ProjectOutput{OK: true, Project: "community", Path: "/p", Next: "n"}, nil, "apply", ExitPassed},
		{"save", []string{"project", "save", "community"}, api.ProjectOutput{OK: true, Project: "community", Path: "/p", Next: "n"}, nil, "save", ExitPassed},
		{"a refusal", []string{"project", "apply", "list.json"}, api.ProjectOutput{Error: &api.Problem{Code: "not_checked", Message: "x"}, Next: "check"}, nil, "apply", ExitInput},
		{"a broken disk", []string{"project", "save", "community"}, api.ProjectOutput{Error: &api.Problem{Code: "internal", Message: "disk"}}, nil, "save", ExitEnv},
		{"the runtime cannot be reached", []string{"project", "check", "list.json"}, api.ProjectOutput{}, errors.New("cannot reach the runtime"), "check", ExitEnv},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeProjects{out: tt.out, err: tt.err}
			code, out := runProject(t, Env{Projects: f}, tt.args...)
			if code != tt.wantCode || f.called != tt.wantCall {
				t.Fatalf("code %d, called %q", code, f.called)
			}
			want := tt.out
			if tt.err != nil {
				want = api.ProjectOutput{Error: &api.Problem{Code: "internal", Message: tt.err.Error()}}
			}
			data, _ := json.Marshal(want)
			var wantOut map[string]any
			_ = json.Unmarshal(data, &wantOut)
			got, _ := json.Marshal(out)
			if string(got) != string(mustJSON(t, wantOut)) {
				t.Fatalf("printed %s, want %s", got, data)
			}
			switch f.called {
			case "check":
				if f.check.List != `{"name": "community"}` || f.check.File != "list.json" {
					t.Errorf("check request %+v", f.check)
				}
			case "apply":
				if f.apply.List != `{"name": "community"}` || f.apply.Replace != slices.Contains(tt.args, "--replace") {
					t.Errorf("apply request %+v", f.apply)
				}
			case "save":
				if f.save != (api.ProjectSaveRequest{Name: "community", Dir: "/repo/sub"}) {
					t.Errorf("save request %+v", f.save)
				}
			}
		})
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestProjectErrors(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		err      error
		wantCode int
		wantErr  string
	}{
		{"unknown subcommand", []string{"project", "list"}, nil, ExitInput, ""},
		{"check without a file", []string{"project", "check"}, nil, ExitInput, ""},
		{"replace on check", []string{"project", "check", "list.json", "--replace"}, nil, ExitInput, ""},
		{"unreadable file", []string{"project", "check", "missing.json"}, nil, ExitInput, "proposal_unreadable"},
		{"scan outside a worktree", []string{"project", "scan"}, &setup.ProjectError{Code: setup.ProjectNoWorktree, Err: errors.New("x")}, ExitInput, "no_worktree"},
		{"scan with a broken disk", []string{"project", "scan"}, errors.New("disk"), ExitEnv, "internal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out := runProject(t, Env{ProjectScanner: &fakeProjectScanner{err: tt.err}, Projects: &fakeProjects{}}, tt.args...)
			if code != tt.wantCode {
				t.Fatalf("code = %d, want %d", code, tt.wantCode)
			}
			if tt.wantErr == "" {
				return
			}
			e, _ := out["error"].(map[string]any)
			if e["code"] != tt.wantErr || out["ok"] != false {
				t.Fatalf("out = %v, want error %s", out, tt.wantErr)
			}
			if tt.wantErr != "internal" && out["next"] == nil {
				t.Fatalf("out = %v, want next", out)
			}
		})
	}
}

func TestProjectScanOutputFollowsItsSchema(t *testing.T) {
	s := schema(t, "project-output.schema.json")
	f := &fakeProjectScanner{scan: setup.ProjectScanResult{Repos: []setup.ScannedRepo{{Name: "a", Root: "/a", Compose: []string{"compose.yml"}}},
		Candidates: []setup.Candidate{{Name: "db", From: "a/compose.yml", Image: "x", Problem: "p"}}, Draft: []byte(`{}`), Warnings: []string{"w"}}}
	_, out := runProject(t, Env{ProjectScanner: f}, "project", "scan")
	declared(t, "project scan", s, out)
	if !strings.Contains(s["description"].(string), "scan") {
		t.Errorf("the schema's description does not name `redpact project scan`")
	}
}
