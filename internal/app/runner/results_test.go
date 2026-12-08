package runner

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/scope"
	"github.com/wo658/redpact/internal/domain/testdef"
)

type fakeResults struct {
	dir    string
	ranIn  string
	spec   testdef.Results
	output string
	cases  []evidence.Case
	err    error
}

func (f *fakeResults) Start(dir, ranIn string, spec testdef.Results) func([]byte) ([]evidence.Case, error) {
	f.dir, f.ranIn, f.spec = dir, ranIn, spec
	return func(output []byte) ([]evidence.Case, error) {
		f.output = string(output)
		return f.cases, f.err
	}
}

// logObserver keeps a test's log as the recorder would.
type logObserver struct {
	log      bytes.Buffer
	finished TestRun
}

func (o *logObserver) TestStarted(string, string)    {}
func (o *logObserver) TestOutput(_ string, p []byte) { o.log.Write(p) }
func (o *logObserver) TestFinished(run TestRun)      { o.finished = run }

func TestRunReadsResults(t *testing.T) {
	failing := []evidence.Case{
		{Suite: "pkg", Name: "TestOK", Status: evidence.CasePassed},
		{Suite: "pkg", Name: "TestBad", Status: evidence.CaseFailed, Message: "got secret-1", Output: "bad line 1\nbad line 2 secret-1"},
		{Suite: "pkg", Name: "TestWorse", Status: evidence.CaseFailed, Message: "no output"},
	}
	tests := []struct {
		name        string
		results     string
		exit        int
		cases       []evidence.Case
		readErr     error
		wantStatus  Status
		wantRead    bool
		wantNote    string
		wantOutput  string
		wantRanges  []string
		wantMessage string
	}{
		{
			name:       "failed cases are written into the log",
			results:    `{"format": "go-json"}`,
			exit:       1,
			cases:      failing,
			wantStatus: Failed, wantRead: true,
			wantOutput: "line one\nline two",
			wantRanges: []string{
				"",
				"[redpact] failed case 1 of 2: pkg > TestBad\nbad line 1\nbad line 2 ***\n",
				"[redpact] failed case 2 of 2: pkg > TestWorse\nno output\n",
			},
			wantMessage: "got ***",
		},
		{
			name:       "the exit code still decides",
			results:    `{"format": "go-json"}`,
			exit:       0,
			cases:      failing,
			wantStatus: Passed, wantRead: true,
			wantOutput: "line one\nline two",
			wantRanges: []string{
				"",
				"[redpact] failed case 1 of 2: pkg > TestBad\nbad line 1\nbad line 2 ***\n",
				"[redpact] failed case 2 of 2: pkg > TestWorse\nno output\n",
			},
			wantMessage: "got ***",
		},
		{
			name:       "files are read without the output",
			results:    `{"format": "junit", "path": "build/*.xml"}`,
			exit:       1,
			readErr:    errors.New("no result files match build/*.xml"),
			wantStatus: Failed,
			wantNote:   "cannot read the results: no result files match build/*.xml",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings := `{"tests": {"unit": {"mode": "in-process", "dir": "svc", "command": "go test -json", "results": ` + tt.results + `}}}`
			files := fakeFiles{root + "/" + scope.SettingsFile: []byte(settings)}
			exec := &fakeExecutor{t: t, run: func(_, _ string, out io.Writer) int {
				_, _ = io.WriteString(out, "line one\nline two")
				return tt.exit
			}}
			results := &fakeResults{cases: tt.cases, err: tt.readErr}
			obs := &logObserver{}
			s := Service{Worktree: fakeWorktree{root: root}, Files: files, Executor: exec, Results: results,
				Locals: &fakeLocals{values: map[string]string{"TOKEN": "secret-1"}}}
			if _, err := s.Test(context.Background(), Request{Dir: root, Observer: obs}); err != nil {
				t.Fatalf("Test: %v", err)
			}
			run := obs.finished
			if run.Status != tt.wantStatus || run.CasesRead != tt.wantRead || run.ResultsNote != tt.wantNote {
				t.Fatalf("run = status %s, read %v, note %q; want %s, %v, %q", run.Status, run.CasesRead, run.ResultsNote, tt.wantStatus, tt.wantRead, tt.wantNote)
			}
			if results.dir != root+"/svc" {
				t.Errorf("results read in %q, want %q", results.dir, root+"/svc")
			}
			if results.output != tt.wantOutput {
				t.Errorf("results got output %q, want %q", results.output, tt.wantOutput)
			}
			if len(run.Cases) != len(tt.wantRanges) {
				t.Fatalf("cases = %+v, want %d", run.Cases, len(tt.wantRanges))
			}
			for i, c := range run.Cases {
				got := ""
				if c.Log != nil {
					got = string(evidence.Lines(obs.log.Bytes(), *c.Log))
				}
				if got != tt.wantRanges[i] {
					t.Errorf("case %d log = %q, want %q (log %q)", i, got, tt.wantRanges[i], obs.log.String())
				}
			}
			if len(run.Cases) > 1 && run.Cases[1].Message != tt.wantMessage {
				t.Errorf("message = %q, want %q", run.Cases[1].Message, tt.wantMessage)
			}
			if strings.Contains(obs.log.String(), "secret-1") {
				t.Errorf("log shows a local value: %q", obs.log.String())
			}
		})
	}
}

func TestRunReadsNoResultsWithoutASetting(t *testing.T) {
	files := fakeFiles{root + "/" + scope.SettingsFile: []byte(unitSettings)}
	exec := &fakeExecutor{t: t, run: func(string, string, io.Writer) int { return 1 }}
	results := &fakeResults{}
	obs := &logObserver{}
	s := Service{Worktree: fakeWorktree{root: root}, Files: files, Executor: exec, Results: results}
	if _, err := s.Test(context.Background(), Request{Dir: root, Observer: obs}); err != nil {
		t.Fatalf("Test: %v", err)
	}
	if results.dir != "" || obs.finished.CasesRead || obs.finished.ResultsNote != "" {
		t.Fatalf("results read in %q, run %+v; want nothing read", results.dir, obs.finished)
	}
}
