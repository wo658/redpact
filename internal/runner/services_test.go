package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/config"
)

type fakeServices struct {
	exports      map[string]string
	err          error
	got          []string
	network, run string
	described    string
	stopped      bool
}

func (f *fakeServices) Start(_ context.Context, req ServiceRequest) (Started, func(), error) {
	f.got = append([]string{req.Root, fmt.Sprint(req.Locals)}, req.Uses...)
	f.network, f.run = req.Network, req.Run
	if f.err != nil {
		return Started{}, nil, f.err
	}
	_, _ = io.WriteString(req.Out, "redpact: mysql is ready\n")
	return Started{Env: f.exports}, func() { f.stopped = true }, nil
}

func (f *fakeServices) Describe(context.Context, string, []string) (string, error) {
	return f.described, nil
}

type svcExecutor struct {
	env []string
	ran bool
}

func (e *svcExecutor) Run(_ context.Context, _, _ string, env []string, _ io.Writer) (int, error) {
	e.env, e.ran = env, true
	return 0, nil
}

func TestRunStartsTheServicesATestUses(t *testing.T) {
	svc := &fakeServices{exports: map[string]string{"DB_URL": "mysql://x", "DB_USER": "redpact"}}
	exec := &svcExecutor{}
	obs := &fakeObserver{}
	s := Tester{Executor: exec, Services: svc, Locals: &fakeLocals{values: map[string]string{"TOKEN": "t"}}}
	def := config.Def{Name: "e2e", Command: "npm run e2e", Uses: []string{"mysql"}, Env: config.Env{Set: map[string]string{"DB_USER": "mine"}}}
	runs := s.RunIn(context.Background(), root, []config.Def{def}, nil, []string{"PATH=/bin"}, map[string]string{"REDPACT_SCOPE": "full"}, obs)
	if runs[0].Status != Passed {
		t.Fatalf("run = %+v", runs[0])
	}
	if !slices.Equal(svc.got, []string{root, "map[TOKEN:t]", "mysql"}) || !svc.stopped {
		t.Fatalf("services got %v, stopped %v", svc.got, svc.stopped)
	}
	if !slices.Contains(exec.env, "DB_URL=mysql://x") || !slices.Contains(exec.env, "DB_USER=mine") || !slices.Contains(exec.env, "REDPACT_SCOPE=full") {
		t.Fatalf("env = %v", exec.env)
	}
	if !strings.Contains(obs.output.String(), "mysql is ready") {
		t.Fatalf("output = %q", obs.output.String())
	}
}

func TestRunFailsWhenServicesCannotStart(t *testing.T) {
	tests := []struct {
		name     string
		services ServiceStarter
		want     string
	}{
		{"start fails", &fakeServices{err: errors.New("mysql: not ready after 1m0s")}, "cannot start the services this test uses: mysql: not ready after 1m0s"},
		{"no services", nil, "cannot start services"},
		{"no environment", &fakeServices{}, "needs the caller's environment"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exec := &svcExecutor{}
			s := Tester{Executor: exec, Services: tt.services}
			var env []string
			if tt.name != "no environment" {
				env = []string{}
			}
			runs := s.RunIn(context.Background(), root, []config.Def{{Name: "e2e", Command: "x", Uses: []string{"mysql"}}}, nil, env, nil, &fakeObserver{})
			if runs[0].Status != RunnerFailed || !strings.Contains(runs[0].Detail, tt.want) || exec.ran {
				t.Fatalf("run = %+v, command ran: %v", runs[0], exec.ran)
			}
		})
	}
}
