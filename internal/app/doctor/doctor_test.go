package doctor

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/prereq"
	"github.com/wo658/redpact/internal/domain/testdef"
)

func TestCheckGathersFacts(t *testing.T) {
	sys := fakeSystem{
		paths: map[string]string{
			"git":   "/usr/bin/git",
			"go":    "/usr/local/go/bin/go",
			"brew":  "/opt/homebrew/bin/brew",
			"codex": "/bin/codex",
		},
		outputs: map[string]string{"git version": "git version 2.43.0\n"},
	}
	settings := fakeSettings{loaded: runner.Loaded{Settings: config.Settings{Tests: map[string]testdef.Def{
		"unit": {Command: "go test ./..."},
		"web":  {Command: "cd web && npm test"},
	}}}}
	svc := Service{System: sys, Settings: settings, Docker: fakeDocker{addr: "unix:///docker.sock"}, OS: "darwin"}

	got := svc.Check(context.Background(), "/repo")
	want := prereq.Report{Checks: []prereq.Check{
		{Name: "git", Kind: prereq.KindGit, Level: prereq.OK, Version: "2.43.0", Path: "/usr/bin/git"},
		{Name: "go", Kind: prereq.KindTool, Level: prereq.OK, Path: "/usr/local/go/bin/go", UsedBy: []string{"unit"}},
		{Name: "npm", Kind: prereq.KindTool, Level: prereq.Error, Detail: "not found on PATH", UsedBy: []string{"web"}, Install: "brew install node"},
		{Name: "docker", Kind: prereq.KindDocker, Level: prereq.OK, Detail: "unix:///docker.sock"},
		{Name: "agent", Kind: prereq.KindAgent, Level: prereq.OK, Detail: "codex"},
	}, Next: "Install what is marked error, then run `redpact doctor` again."}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Check =\n%+v\nwant\n%+v", got, want)
	}
}

func TestCheckWithoutGitOrSettings(t *testing.T) {
	svc := Service{
		System:   fakeSystem{},
		Settings: fakeSettings{err: &runner.Error{Code: runner.GitMissing, Err: errors.New("git is not installed")}},
		Docker:   fakeDocker{err: errors.New("no Docker host answered")},
		OS:       "linux",
	}
	got := svc.Check(context.Background(), "/repo")
	if got.OK || got.Checks[0].Detail != "not found on PATH" || len(got.Checks) != 3 {
		t.Fatalf("Check = %+v, want a failed git check and no tool checks", got)
	}
}

func TestCheckReportsGitThatCannotRun(t *testing.T) {
	svc := Service{
		System:   fakeSystem{paths: map[string]string{"git": "/usr/bin/git"}, errs: map[string]error{"git version": errors.New("xcrun: error: invalid active developer path")}},
		Settings: fakeSettings{},
		Docker:   fakeDocker{},
		OS:       "darwin",
	}
	got := svc.Check(context.Background(), "/repo")
	want := prereq.Check{Name: "git", Kind: prereq.KindGit, Level: prereq.Error, Path: "/usr/bin/git", Detail: "cannot run: xcrun: error: invalid active developer path", Install: "xcode-select --install"}
	if !reflect.DeepEqual(got.Checks[0], want) {
		t.Fatalf("git check = %+v, want %+v", got.Checks[0], want)
	}
}

type fakeSystem struct {
	paths   map[string]string
	outputs map[string]string
	errs    map[string]error
}

func (f fakeSystem) LookPath(name string) (string, error) {
	if p, ok := f.paths[name]; ok {
		return p, nil
	}
	return "", errors.New("not found")
}

func (f fakeSystem) Output(_ context.Context, name string, args ...string) (string, error) {
	key := name
	for _, a := range args {
		key += " " + a
	}
	return f.outputs[key], f.errs[key]
}

type fakeSettings struct {
	loaded runner.Loaded
	err    error
}

func (f fakeSettings) Settings(context.Context, string) (runner.Loaded, error) {
	return f.loaded, f.err
}

type fakeDocker struct {
	addr string
	err  error
}

func (f fakeDocker) Addr(context.Context) (string, error) { return f.addr, f.err }
