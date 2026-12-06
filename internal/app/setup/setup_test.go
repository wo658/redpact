package setup

import (
	"context"
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/app/runner"
	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/testdef"
	"github.com/wo658/redpact/internal/domain/toolchain"
)

type fakeWorktree struct{ root string }

func (w fakeWorktree) Root(context.Context, string) (string, error) {
	if w.root == "" {
		return "", errors.New("not a git repository")
	}
	return w.root, nil
}

type fakeFiles map[string][]byte

func (f fakeFiles) ReadFile(path string) ([]byte, error) {
	data, ok := f[path]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return data, nil
}

func (f fakeFiles) WriteFile(path string, data []byte) error {
	f[path] = data
	return nil
}

type fakeScanner struct{ snap toolchain.Snapshot }

func (s fakeScanner) Scan(string) (toolchain.Snapshot, error) { return s.snap, nil }

// fakeRunner answers each test by name and writes its output to the observer.
type fakeRunner struct {
	results map[string]runner.TestRun
	output  map[string]string
	ran     []testdef.Def
	ws      *config.Workspace
}

func (r *fakeRunner) RunIn(_ context.Context, _ string, defs []testdef.Def, ws *config.Workspace, _ []string, _ map[string]string, obs runner.Observer) []runner.TestRun {
	r.ran, r.ws = defs, ws
	var out []runner.TestRun
	for _, d := range defs {
		obs.TestStarted(d.Name, d.Command)
		obs.TestOutput(d.Name, []byte(r.output[d.Name]))
		run := r.results[d.Name]
		run.Name, run.Command = d.Name, d.Command
		obs.TestFinished(run)
		out = append(out, run)
	}
	return out
}

type fakeChecks map[string][]byte

func (c fakeChecks) SaveCheck(root string, data []byte) error {
	c[root] = data
	return nil
}

func (c fakeChecks) LoadCheck(root string) ([]byte, error) {
	data, ok := c[root]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return data, nil
}

type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC) }

const (
	root         = "/repo"
	settingsPath = "/repo/.redpact/settings.json"
	proposal     = `{"tests": {
		"unit": {"mode": "in-process", "command": "go test ./..."},
		"web": {"mode": "in-process", "dir": "web", "command": "npm test"}},
		"default": ["unit", "web"]}`
)

func service(files fakeFiles, r *fakeRunner, checks fakeChecks) Service {
	return Service{
		Worktree: fakeWorktree{root: root},
		Files:    files,
		Scanner:  fakeScanner{snap: toolchain.Snapshot{Folders: []toolchain.Folder{{Files: []string{"go.mod"}}}}},
		Runner:   r,
		Checks:   checks,
		Clock:    fixedClock{},
	}
}

func passing(names ...string) map[string]runner.TestRun {
	m := map[string]runner.TestRun{}
	for _, n := range names {
		m[n] = runner.TestRun{Status: runner.Passed}
	}
	return m
}

func TestScan(t *testing.T) {
	s := service(fakeFiles{}, &fakeRunner{}, fakeChecks{})
	got, err := s.Scan(context.Background(), "/repo/sub")
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	want := ScanResult{Root: root, SettingsPath: settingsPath, Candidates: []toolchain.Test{{Name: "unit", Command: "go test ./..."}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Scan() = %+v, want %+v", got, want)
	}
}

func TestCheck(t *testing.T) {
	tests := []struct {
		name      string
		content   string
		results   map[string]runner.TestRun
		wantState State
		wantCode  Code
	}{
		{name: "every test passes", content: proposal, results: passing("unit", "web"), wantState: Passed},
		{
			name:    "a test fails",
			content: proposal,
			results: map[string]runner.TestRun{
				"unit": {Status: runner.Passed},
				"web":  {Status: runner.Failed, ExitCode: 1},
			},
			wantState: Failing,
		},
		{
			name:    "a command is not found",
			content: proposal,
			results: map[string]runner.TestRun{
				"unit": {Status: runner.RunnerFailed, ExitCode: 127},
				"web":  {Status: runner.Passed},
			},
			wantState: Broken,
		},
		{
			name:    "a command times out",
			content: proposal,
			results: map[string]runner.TestRun{
				"unit": {Status: runner.RunnerFailed, Detail: "timed out"},
				"web":  {Status: runner.Passed},
			},
			wantState: Broken,
		},
		{name: "invalid settings", content: `{"tests": {}}`, wantCode: SettingsInvalid},
		{
			name:     "out-of-process tests cannot run yet",
			content:  `{"tests": {"api": {"mode": "out-of-process", "command": "./gradlew apiTest"}}}`,
			wantCode: NotSupported,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &fakeRunner{results: tt.results, output: map[string]string{"web": strings.Repeat("x", 5000) + "FAIL web"}}
			checks := fakeChecks{}
			s := service(fakeFiles{}, r, checks)
			got, err := s.Check(context.Background(), CheckRequest{Dir: "/repo/sub", Content: []byte(tt.content)})
			if tt.wantCode != "" {
				var serr *Error
				if !errors.As(err, &serr) || serr.Code != tt.wantCode {
					t.Fatalf("Check() error = %v, want %s", err, tt.wantCode)
				}
				if len(checks) != 0 {
					t.Errorf("a refused check was recorded")
				}
				return
			}
			if err != nil {
				t.Fatalf("Check() error = %v", err)
			}
			if got.State != tt.wantState || got.Root != root || len(got.Tests) != 2 {
				t.Fatalf("Check() = %+v", got)
			}
			web := got.Tests[1]
			if web.Name != "web" || len(web.LogTail) != LogTail || !strings.HasSuffix(web.LogTail, "FAIL web") {
				t.Errorf("web log tail has %d bytes, ending %q", len(web.LogTail), web.LogTail[max(0, len(web.LogTail)-10):])
			}
			if len(checks[root]) == 0 {
				t.Errorf("check was not recorded")
			}
		})
	}
}

func TestApply(t *testing.T) {
	failing := map[string]runner.TestRun{"unit": {Status: runner.Passed}, "web": {Status: runner.Failed, ExitCode: 1}}
	broken := map[string]runner.TestRun{"unit": {Status: runner.RunnerFailed}, "web": {Status: runner.Passed}}
	tests := []struct {
		name         string
		checked      map[string]runner.TestRun // nil means no check ran
		checkContent string
		files        fakeFiles
		req          ApplyRequest
		wantCode     Code
		wantAction   Action
	}{
		{name: "checked and passed", checked: passing("unit", "web"), files: fakeFiles{}, wantAction: Created},
		{name: "never checked", files: fakeFiles{}, wantCode: NotChecked},
		{
			name: "checked a different file", checked: passing("unit", "web"),
			checkContent: strings.Replace(proposal, "npm test", "npm run test", 1), files: fakeFiles{}, wantCode: NotChecked,
		},
		{name: "failing without consent", checked: failing, files: fakeFiles{}, wantCode: CheckFailed},
		{name: "failing with consent", checked: failing, files: fakeFiles{}, req: ApplyRequest{AcceptFailed: true}, wantAction: Created},
		{name: "broken even with consent", checked: broken, files: fakeFiles{}, req: ApplyRequest{AcceptFailed: true}, wantCode: CheckFailed},
		{name: "existing settings are kept", checked: passing("unit", "web"), files: fakeFiles{settingsPath: []byte("{}")}, wantCode: SettingsExist},
		{
			name: "replace on request", checked: passing("unit", "web"), files: fakeFiles{settingsPath: []byte("{}")},
			req: ApplyRequest{Replace: true}, wantAction: Replaced,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checks := fakeChecks{}
			files := tt.files
			s := service(files, &fakeRunner{results: tt.checked}, checks)
			if tt.checked != nil {
				content := tt.checkContent
				if content == "" {
					content = proposal
				}
				if _, err := s.Check(context.Background(), CheckRequest{Dir: root, Content: []byte(content)}); err != nil {
					t.Fatal(err)
				}
			}
			before := string(files[settingsPath])
			req := tt.req
			req.Dir, req.Content = "/repo/sub", []byte(proposal)
			got, err := s.Apply(context.Background(), req)
			if tt.wantCode != "" {
				var serr *Error
				if !errors.As(err, &serr) || serr.Code != tt.wantCode {
					t.Fatalf("Apply() error = %v, want %s", err, tt.wantCode)
				}
				if string(files[settingsPath]) != before {
					t.Errorf("a refused apply changed the settings")
				}
				return
			}
			if err != nil {
				t.Fatalf("Apply() error = %v", err)
			}
			if got.Action != tt.wantAction || got.Path != settingsPath || (got.Action == Replaced && string(files[settingsPath]) != proposal) {
				t.Errorf("Apply() = %+v, file %q", got, files[settingsPath])
			}
		})
	}
}

func TestCheckRunsTestsThatUseServices(t *testing.T) {
	r := &fakeRunner{results: map[string]runner.TestRun{"api": {Status: runner.Passed}}}
	s := service(fakeFiles{}, r, fakeChecks{})
	got, err := s.Check(context.Background(), CheckRequest{Dir: "/repo", Content: []byte(`{"tests": {"api": {"mode": "in-process", "command": "./gradlew apiTest", "uses": ["mysql"]}}}`)})
	if err != nil {
		t.Fatal(err)
	}
	if got.State != Passed || len(r.ran) != 1 || r.ran[0].Uses[0] != "mysql" {
		t.Fatalf("state %s, ran %+v", got.State, r.ran)
	}
}

func TestCheckRunsInTheProposedWorkspace(t *testing.T) {
	r := &fakeRunner{results: map[string]runner.TestRun{"unit": {Status: runner.Passed}}}
	s := service(fakeFiles{}, r, fakeChecks{})
	_, err := s.Check(context.Background(), CheckRequest{Dir: "/repo", Content: []byte(`{"tests": {"unit": {"mode": "in-process", "command": "./gradlew test"}},
 "workspace": {"image": "eclipse-temurin:21-jdk"}}`)})
	if err != nil {
		t.Fatal(err)
	}
	if r.ws == nil || r.ws.Image != "eclipse-temurin:21-jdk" {
		t.Fatalf("ran in %+v; want the proposal's workspace, not the one on disk", r.ws)
	}
}

func TestOmittedWorkspaceRunsInContainer(t *testing.T) {
	r := &fakeRunner{results: passing("unit", "web")}
	files := fakeFiles{}
	s := service(files, r, fakeChecks{})
	if _, err := s.Check(t.Context(), CheckRequest{Dir: root, Content: []byte(proposal)}); err != nil {
		t.Fatal(err)
	}
	if r.ws == nil || r.ws.Image == "" {
		t.Fatal("setup ran an omitted workspace on the host")
	}
	if _, err := s.Apply(t.Context(), ApplyRequest{Dir: root, Content: []byte(proposal)}); err != nil {
		t.Fatal(err)
	}
	settings, _, err := config.Parse(files[settingsPath])
	if err != nil || settings.Workspace == nil || settings.Workspace.Image != r.ws.Image {
		t.Fatalf("applied workspace = %+v, error %v; checked %+v", settings.Workspace, err, r.ws)
	}
}

func TestExplicitHostAndLegacySettings(t *testing.T) {
	for _, tc := range []struct {
		name    string
		files   fakeFiles
		content string
	}{
		{"explicit host", fakeFiles{}, `{"workspace":null,"tests":{"test":{"command":"true"}}}`},
		{"existing host repository", fakeFiles{settingsPath: []byte(proposal)}, proposal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &fakeRunner{results: passing("test", "unit", "web")}
			s := service(tc.files, r, fakeChecks{})
			if _, err := s.Check(t.Context(), CheckRequest{Dir: root, Content: []byte(tc.content)}); err != nil || r.ws != nil {
				t.Fatalf("workspace = %+v, error %v; want host", r.ws, err)
			}
		})
	}
}
