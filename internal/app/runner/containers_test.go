package runner

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/scope"
	"github.com/wo658/redpact/internal/domain/testdef"
)

type fakeContainers struct {
	opened  int
	fresh   bool
	ws      config.Workspace
	run     string
	openErr error
	session *fakeSession
}

func (f *fakeContainers) Open(_ context.Context, root string, ws config.Workspace, o OpenOptions, out io.Writer) (Session, error) {
	f.opened++
	f.ws, f.fresh, f.run = ws, o.Fresh, o.Run
	if f.openErr != nil {
		return nil, f.openErr
	}
	_, _ = io.WriteString(out, "redpact: workspace synced\n")
	return f.session, nil
}

type fakeSession struct {
	dirs, lines []string
	env         []string
	exit        int
	collected   []string
	closed      bool
}

func (s *fakeSession) Run(_ context.Context, dir, line string, env []string, out io.Writer) (int, error) {
	s.dirs, s.lines, s.env = append(s.dirs, dir), append(s.lines, line), env
	_, _ = io.WriteString(out, "ran in container\n")
	return s.exit, nil
}

func (s *fakeSession) Collect(_ context.Context, dir, glob, into string) error {
	s.collected = append(s.collected, dir+"|"+glob+"|"+into)
	return nil
}

func (s *fakeSession) Network() string { return "redpact-home" }

func (s *fakeSession) Scratch(name string) string { return "/tmp/session/" + name }

func (s *fakeSession) Close() { s.closed = true }

type runIDObserver struct{ fakeObserver }

func (runIDObserver) RunID() string { return "20261204-abc" }

const workspaceSettings = `{"tests": {"u": {"mode": "in-process", "command": "./gradlew test"}},
 "workspace": {"image": "eclipse-temurin:21-jdk", "cache": ["/root/.gradle"]}}`

func TestRunInWorkspaceContainer(t *testing.T) {
	session := &fakeSession{}
	containers := &fakeContainers{session: session}
	host := &svcExecutor{}
	svc := &fakeServices{exports: map[string]string{"DB_HOST": "redpact-x1"}}
	s := Service{
		Executor: host, Services: svc, Containers: containers,
		Files: fakeFiles{filepath.Join(root, scope.SettingsFile): []byte(workspaceSettings)},
	}
	defs := []testdef.Def{
		{Name: "unit", Command: "./gradlew test", Dir: "server", Env: testdef.Env{Passthrough: []string{"CI"}}},
		{Name: "e2e", Command: "./gradlew e2e", Uses: []string{"postgres"}},
	}
	obs := &runIDObserver{}
	runs := s.Run(context.Background(), root, defs, []string{"PATH=/opt/homebrew/bin", "CI=true"}, map[string]string{"REDPACT_SCOPE": "change"}, obs)

	for _, r := range runs {
		if r.Status != Passed {
			t.Fatalf("run %s = %+v", r.Name, r)
		}
	}
	if host.ran {
		t.Fatal("a command ran on the host")
	}
	if containers.opened != 1 || !session.closed {
		t.Fatalf("opened %d sessions, closed %v; want one for the run, closed at its end", containers.opened, session.closed)
	}
	if containers.ws.Image != "eclipse-temurin:21-jdk" || containers.fresh || containers.run != "20261204-abc" {
		t.Fatalf("opened with %+v fresh=%v run=%q", containers.ws, containers.fresh, containers.run)
	}
	if !slices.Equal(session.dirs, []string{"server", ""}) || !slices.Equal(session.lines, []string{"./gradlew test", "./gradlew e2e"}) {
		t.Fatalf("ran %q in %q", session.lines, session.dirs)
	}
	if svc.network != "redpact-home" || svc.run != "20261204-abc" {
		t.Fatalf("services got network %q run %q", svc.network, svc.run)
	}
	// The host's PATH stays out; what the test asked for comes in.
	if slices.Contains(session.env, "PATH=/opt/homebrew/bin") || !slices.Contains(session.env, "DB_HOST=redpact-x1") || !slices.Contains(session.env, "REDPACT_SCOPE=change") {
		t.Fatalf("env = %q", session.env)
	}
	if !strings.Contains(obs.output.String(), "ran in container") || !strings.Contains(obs.output.String(), "workspace synced") {
		t.Fatalf("output = %q", obs.output.String())
	}
}

func TestRunInWorkspaceContainerFresh(t *testing.T) {
	containers := &fakeContainers{session: &fakeSession{}}
	s := Service{Executor: &svcExecutor{}, Containers: containers,
		Files: fakeFiles{filepath.Join(root, scope.SettingsFile): []byte(workspaceSettings)}}
	s.Run(context.Background(), root, []testdef.Def{{Name: "u", Command: "x"}}, []string{}, map[string]string{"REDPACT_SCOPE": "full"}, nil)
	if !containers.fresh {
		t.Fatal("a full run must start from a new workspace volume")
	}
}

func TestRunInWorkspaceContainerCannotOpen(t *testing.T) {
	containers := &fakeContainers{openErr: errors.New("pull eclipse-temurin:21-jdk: denied")}
	host := &svcExecutor{}
	s := Service{Executor: host, Containers: containers,
		Files: fakeFiles{filepath.Join(root, scope.SettingsFile): []byte(workspaceSettings)}}
	runs := s.Run(context.Background(), root, []testdef.Def{{Name: "a", Command: "x"}, {Name: "b", Command: "y"}}, []string{}, nil, nil)
	for _, r := range runs {
		if r.Status != RunnerFailed || !strings.Contains(r.Detail, "cannot start the workspace container: pull eclipse-temurin:21-jdk: denied") {
			t.Fatalf("run %s = %+v", r.Name, r)
		}
	}
	if containers.opened != 1 || host.ran {
		t.Fatalf("opened %d times, host ran %v; want one try and no host fallback", containers.opened, host.ran)
	}
}

func TestRunInWorkspaceContainerReadsCollectedResults(t *testing.T) {
	session := &fakeSession{exit: 1}
	results := &fakeResults{cases: []evidence.Case{{Suite: "S", Name: "t", Status: evidence.CaseFailed}}}
	s := Service{Executor: &svcExecutor{}, Containers: &fakeContainers{session: session}, Results: results,
		Files: fakeFiles{filepath.Join(root, scope.SettingsFile): []byte(workspaceSettings)}}
	def := testdef.Def{Name: "u", Command: "x", Dir: "server", Results: &testdef.Results{Format: testdef.JUnit, Path: "build/test-results/**/*.xml"}}
	runs := s.Run(context.Background(), root, []testdef.Def{def}, []string{}, nil, nil)
	if runs[0].Status != Failed || !runs[0].CasesRead {
		t.Fatalf("run = %+v", runs[0])
	}
	if len(session.collected) != 1 || !strings.HasPrefix(session.collected[0], "server|build/test-results/**/*.xml|") {
		t.Fatalf("collected %q", session.collected)
	}
	into := strings.SplitN(session.collected[0], "|", 3)[2]
	if results.dir != into {
		t.Fatalf("results read from %q, want the folder results were collected into, %q", results.dir, into)
	}
	if results.ranIn != "/workspace/server" {
		t.Fatalf("ranIn = %q; Vitest names files by the container's paths", results.ranIn)
	}
}

func TestRunWithoutWorkspaceStaysOnTheHost(t *testing.T) {
	containers := &fakeContainers{session: &fakeSession{}}
	host := &svcExecutor{}
	s := Service{Executor: host, Containers: containers,
		Files: fakeFiles{filepath.Join(root, scope.SettingsFile): []byte(`{"tests": {"u": {"mode": "in-process", "command": "go test ./..."}}}`)}}
	s.Run(context.Background(), root, []testdef.Def{{Name: "u", Command: "go test ./..."}}, []string{}, nil, nil)
	if containers.opened != 0 || !host.ran {
		t.Fatalf("opened %d, host ran %v", containers.opened, host.ran)
	}
}

func TestRunInUsesTheGivenWorkspace(t *testing.T) {
	containers := &fakeContainers{session: &fakeSession{}}
	host := &svcExecutor{}
	// The settings on disk have no workspace; the proposal being checked does.
	s := Service{Executor: host, Containers: containers,
		Files: fakeFiles{filepath.Join(root, scope.SettingsFile): []byte(`{"tests": {"u": {"mode": "in-process", "command": "x"}}}`)}}
	ws := &config.Workspace{Image: "node:24-slim"}
	s.RunIn(context.Background(), root, []testdef.Def{{Name: "u", Command: "x"}}, ws, []string{}, nil, nil)
	if containers.opened != 1 || containers.ws.Image != "node:24-slim" || host.ran {
		t.Fatalf("opened %d with %+v, host ran %v", containers.opened, containers.ws, host.ran)
	}
	containers.opened = 0
	s.RunIn(context.Background(), root, []testdef.Def{{Name: "u", Command: "x"}}, nil, []string{}, nil, nil)
	if containers.opened != 0 || !host.ran {
		t.Fatalf("a nil workspace must run on the host: opened %d, host ran %v", containers.opened, host.ran)
	}
}
