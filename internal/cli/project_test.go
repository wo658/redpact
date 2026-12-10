package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/wo658/redpact/internal/api"
)

// fakeProjects stands in for the runtime: it answers with out or fails
// with err.
type fakeProjects struct {
	out    api.ProjectOutput
	err    error
	called string
	scan   api.ProjectScanRequest
	check  api.ProjectCheckRequest
	apply  api.ProjectApplyRequest
	save   api.ProjectSaveRequest
}

func (f *fakeProjects) Scan(_ context.Context, req api.ProjectScanRequest) (api.ProjectOutput, error) {
	f.called, f.scan = "scan", req
	return f.out, f.err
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

// The runtime may run elsewhere than the shell, so the CLI sends the
// folders as absolute paths, the current one when none is named.
func TestProjectScanSendsAbsoluteFolders(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"relative and absolute", []string{"../../src/channel-api", "/src/web"}, []string{"/src/channel-api", "/src/web"}},
		{"none", nil, []string{"/repo/sub"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeProjects{out: api.ProjectOutput{OK: true, Draft: []byte(`{"name":"channel-api"}`), Next: &api.Next{Guide: "edit it"}}}
			code, out := runProject(t, Env{Projects: f}, append([]string{"project", "scan"}, tt.args...)...)
			if code != ExitPassed || f.called != "scan" || !slices.Equal(f.scan.Dirs, tt.want) {
				t.Fatalf("code %d, %s %v", code, f.called, f.scan.Dirs)
			}
			if out["draft"].(map[string]any)["name"] != "channel-api" || out["next"].(map[string]any)["guide"] != "edit it" {
				t.Fatalf("out = %v", out)
			}
		})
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
		{"a scan", []string{"project", "scan"}, api.ProjectOutput{OK: true, Draft: []byte(`{}`), Next: &api.Next{Guide: "edit it"}}, nil, "scan", ExitPassed},
		{"a scan outside a worktree", []string{"project", "scan"}, api.ProjectOutput{Error: &api.Problem{Code: "no_worktree", Message: "x"}, Next: &api.Next{Guide: "move"}}, nil, "scan", ExitInput},
		{"a scan with a broken disk", []string{"project", "scan"}, api.ProjectOutput{Error: &api.Problem{Code: "internal", Message: "disk"}}, nil, "scan", ExitEnv},
		{"a scan without a runtime", []string{"project", "scan"}, api.ProjectOutput{}, errors.New("no data folder"), "scan", ExitEnv},
		{"a check that passes", []string{"project", "check", "list.json"}, api.ProjectOutput{OK: true, State: "passed", Next: &api.Next{Guide: "keep it"}}, nil, "check", ExitPassed},
		{"a check that finds problems", []string{"project", "check", "list.json"}, api.ProjectOutput{OK: true, State: "broken", Next: &api.Next{Guide: "fix"}}, nil, "check", ExitFailed},
		{"apply", []string{"project", "apply", "list.json", "--replace"}, api.ProjectOutput{OK: true, Project: "community", Path: "/p", Next: &api.Next{Guide: "n"}}, nil, "apply", ExitPassed},
		{"save", []string{"project", "save", "community"}, api.ProjectOutput{OK: true, Project: "community", Path: "/p", Next: &api.Next{Guide: "n"}}, nil, "save", ExitPassed},
		{"a refusal", []string{"project", "apply", "list.json"}, api.ProjectOutput{Error: &api.Problem{Code: "not_checked", Message: "x"}, Next: &api.Next{Guide: "check"}}, nil, "apply", ExitInput},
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
		wantCode int
		wantErr  string
	}{
		{"unknown subcommand", []string{"project", "list"}, ExitInput, ""},
		{"check without a file", []string{"project", "check"}, ExitInput, ""},
		{"replace on check", []string{"project", "check", "list.json", "--replace"}, ExitInput, ""},
		{"replace on scan", []string{"project", "scan", "--replace"}, ExitInput, ""},
		{"unreadable file", []string{"project", "check", "missing.json"}, ExitInput, "proposal_unreadable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out := runProject(t, Env{Projects: &fakeProjects{}}, tt.args...)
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
