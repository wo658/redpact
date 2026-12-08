package runner

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/domain/config"
)

type fakeLocals struct {
	values map[string]string
	err    error
	root   string
}

func (l *fakeLocals) Values(_ context.Context, root string) (map[string]string, error) {
	l.root = root
	return l.values, l.err
}

func TestTestAddsLocalValues(t *testing.T) {
	const withEnv = `{"tests": {"unit": {"mode": "in-process", "command": "go test",
	  "env": {"set": {"APP_ENV": "test"}}}}}`
	files := fakeFiles{root + "/" + config.SettingsFile: []byte(withEnv)}
	exec := &envExecutor{files: files}
	locals := &fakeLocals{values: map[string]string{"DATABASE_URL": "local", "APP_ENV": "local", "API_KEY": "k-123"}}
	s := Service{Worktree: fakeWorktree{root: root}, Files: files, Executor: exec, Locals: locals}

	env := []string{"PATH=/bin", "DATABASE_URL=shell", "EDITOR=vim"}
	if _, err := s.Test(context.Background(), Request{Dir: root, Env: env}); err != nil {
		t.Fatalf("Test: %v", err)
	}
	// Local values replace the caller's, env.set wins over both, and
	// Redpact's own variables come last.
	want := []string{"PATH=/bin", "API_KEY=k-123", "APP_ENV=test", "DATABASE_URL=local",
		"REDPACT_BASE=", "REDPACT_CHANGED_FILES=", "REDPACT_SCOPE=full"}
	if !reflect.DeepEqual(exec.env, want) {
		t.Fatalf("env = %v, want %v", exec.env, want)
	}
	if locals.root != root {
		t.Errorf("local values asked for %q, want %q", locals.root, root)
	}
}

func TestTestMasksLocalValues(t *testing.T) {
	files := fakeFiles{root + "/" + config.SettingsFile: []byte(unitSettings)}
	exec := &fakeExecutor{t: t, run: func(_, _ string, out io.Writer) int {
		_, _ = io.WriteString(out, "key=secret")
		_, _ = io.WriteString(out, "-123 done\n")
		_, _ = io.WriteString(out, "tail secret-1")
		return 1
	}}
	obs := &fakeObserver{}
	s := Service{Worktree: fakeWorktree{root: root}, Files: files, Executor: exec,
		Locals: &fakeLocals{values: map[string]string{"API_KEY": "secret-123"}}}
	if _, err := s.Test(context.Background(), Request{Dir: root, Observer: obs}); err != nil {
		t.Fatalf("Test: %v", err)
	}
	got := strings.ReplaceAll(obs.output.String(), "unit: ", "")
	if want := "key=*** done\ntail secret-1"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestTestFailsWhenLocalValuesCannotBeRead(t *testing.T) {
	files := fakeFiles{root + "/" + config.SettingsFile: []byte(unitSettings)}
	s := Service{Worktree: fakeWorktree{root: root}, Files: files, Executor: &fakeExecutor{t: t},
		Locals: &fakeLocals{err: errors.New("bad env.json")}}
	out, err := s.Test(context.Background(), Request{Dir: root})
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	if len(out.Tests) != 1 || out.Tests[0].Status != RunnerFailed || !strings.Contains(out.Tests[0].Detail, "bad env.json") {
		t.Fatalf("tests = %+v, want one runner_failed naming the error", out.Tests)
	}
}
