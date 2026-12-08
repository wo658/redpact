package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/project"
)

type fakeProjects struct {
	scan    project.ScanResult
	check   project.CheckResult
	write   project.WriteResult
	err     error
	called  string
	dirs    []string
	replace bool
}

func (f *fakeProjects) Scan(_ context.Context, dirs []string) (project.ScanResult, error) {
	f.called, f.dirs = "scan", dirs
	return f.scan, f.err
}

func (f *fakeProjects) Check(_ context.Context, content []byte) (project.CheckResult, error) {
	f.called = "check " + string(content)
	return f.check, f.err
}

func (f *fakeProjects) Apply(_ context.Context, content []byte, replace bool) (project.WriteResult, error) {
	f.called, f.replace = "apply "+string(content), replace
	return f.write, f.err
}

func (f *fakeProjects) Save(_ context.Context, name, dir string, replace bool) (project.WriteResult, error) {
	f.called, f.replace = "save "+name+" "+dir, replace
	return f.write, f.err
}

func readList(path string) ([]byte, error) {
	if path == "/repo/sub/list.json" {
		return []byte(`{"name": "community"}`), nil
	}
	return nil, errors.New("no such file")
}

func runProject(t *testing.T, f *fakeProjects, args ...string) (int, map[string]any, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), args, Env{Dir: "/repo/sub", Stdout: &stdout, Stderr: &stderr, Projects: f, ReadFile: readList})
	var out map[string]any
	if stdout.Len() > 0 {
		if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
			t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
		}
	}
	return code, out, stderr.String()
}

func TestProjectScan(t *testing.T) {
	f := &fakeProjects{scan: project.ScanResult{
		Repos:      []project.ScannedRepo{{Name: "channel-api", Root: "/src/channel-api", Compose: []string{"docker-compose.yml"}}},
		Candidates: []project.Candidate{{Name: "mysql", From: "channel-api/docker-compose.yml", Image: "mysql:8.4"}},
		Draft:      []byte(`{"name": "channel-api"}`),
	}}
	code, out, _ := runProject(t, f, "project", "scan", "../../src/channel-api", "/src/web")
	if code != ExitPassed || f.called != "scan" || !slices.Equal(f.dirs, []string{"/src/channel-api", "/src/web"}) {
		t.Fatalf("code %d, called %q with %v", code, f.called, f.dirs)
	}
	if out["draft"].(map[string]any)["name"] != "channel-api" || len(out["candidates"].([]any)) != 1 || out["next"] == nil {
		t.Fatalf("out = %v", out)
	}
	if _, _, _ = runProject(t, f, "project", "scan"); !slices.Equal(f.dirs, []string{"/repo/sub"}) {
		t.Fatalf("scan without folders read %v, want the current one", f.dirs)
	}
}

func TestProjectCheck(t *testing.T) {
	passed := &fakeProjects{check: project.CheckResult{Name: "community", State: project.ListPassed,
		Repos:    []project.CheckedRepo{{Name: "web", Location: "/src/web"}},
		Services: []project.CheckedService{{Name: "mysql", Kind: config.KindCompose, Repo: "channel-api", Detail: "channel-api/docker-compose.yml"}},
		Tests:    []project.CheckedTest{{Repo: "web", Test: "e2e", Services: []string{"mysql named"}}},
	}}
	code, out, _ := runProject(t, passed, "project", "check", "list.json")
	if code != ExitPassed || passed.called != `check {"name": "community"}` {
		t.Fatalf("code %d, called %q", code, passed.called)
	}
	if out["state"] != "passed" || out["started"] != false || !strings.Contains(out["next"].(string), "redpact project apply list.json") {
		t.Fatalf("out = %v", out)
	}

	broken := &fakeProjects{check: project.CheckResult{Name: "community", State: project.ListBroken,
		Repos: []project.CheckedRepo{{Name: "web", Location: "/x", Problems: []string{"not a git repository"}}},
	}}
	code, out, _ = runProject(t, broken, "project", "check", "list.json")
	if code != ExitFailed || out["state"] != "broken" {
		t.Fatalf("broken: code %d, out %v", code, out)
	}
}

func TestProjectApplyAndSave(t *testing.T) {
	f := &fakeProjects{write: project.WriteResult{Path: "/data/stacks/community.json", Action: project.Created}}
	code, out, _ := runProject(t, f, "project", "apply", "list.json", "--replace")
	if code != ExitPassed || !f.replace || out["project"] != "community" || out["path"] != "/data/stacks/community.json" {
		t.Fatalf("apply: code %d, replace %v, out %v", code, f.replace, out)
	}
	f = &fakeProjects{write: project.WriteResult{Path: "/src/web/.redpact/config.json", Action: project.Created}}
	code, out, _ = runProject(t, f, "project", "save", "community")
	if code != ExitPassed || f.called != "save community /repo/sub" || f.replace || !strings.Contains(out["next"].(string), "commit") {
		t.Fatalf("save: code %d, called %q, out %v", code, f.called, out)
	}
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
		{"not checked", []string{"project", "apply", "list.json"}, &project.Error{Code: project.NotChecked, Err: errors.New("x")}, ExitInput, "not_checked"},
		{"no remote", []string{"project", "save", "community"}, &project.Error{Code: project.NoRemote, Err: errors.New("x")}, ExitInput, "no_remote"},
		{"internal", []string{"project", "scan"}, errors.New("disk"), ExitEnv, "internal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, _ := runProject(t, &fakeProjects{err: tt.err}, tt.args...)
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

func TestProjectOutputFollowsItsSchema(t *testing.T) {
	s := schema(t, "project-output.schema.json")
	f := &fakeProjects{
		scan: project.ScanResult{Repos: []project.ScannedRepo{{Name: "a", Root: "/a", Compose: []string{"compose.yml"}}},
			Candidates: []project.Candidate{{Name: "db", From: "a/compose.yml", Image: "x", Problem: "p"}}, Draft: []byte(`{}`), Warnings: []string{"w"}},
		check: project.CheckResult{Name: "p", State: project.ListBroken, Repos: []project.CheckedRepo{{Name: "a", Location: "/a", Problems: []string{"x"}}},
			Services: []project.CheckedService{{Name: "db", Kind: config.KindCompose, Repo: "a", Detail: "d", Problems: []string{"x"}}},
			Tests:    []project.CheckedTest{{Repo: "a", Test: "t", Services: []string{}, Problem: "x"}}},
		write: project.WriteResult{Path: "/p", Action: project.Created},
	}
	for _, args := range [][]string{
		{"project", "scan"}, {"project", "check", "list.json"}, {"project", "apply", "list.json"}, {"project", "save", "p"},
	} {
		_, out, _ := runProject(t, f, args...)
		declared(t, strings.Join(args, " "), s, out)
	}
	_, out, _ := runProject(t, &fakeProjects{err: &project.Error{Code: project.NoList, Err: errors.New("x")}}, "project", "save", "p")
	declared(t, "error", s, out)
}
