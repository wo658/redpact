package runner

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"github.com/wo658/redpact/internal/evidence"
)

type vitestReport struct {
	// A pointer tells a report from any other JSON object.
	TestResults *[]vitestFile `json:"testResults"`
}

type vitestFile struct {
	Name             string            `json:"name"`
	Status           string            `json:"status"`
	Message          string            `json:"message"`
	AssertionResults []vitestAssertion `json:"assertionResults"`
}

type vitestAssertion struct {
	AncestorTitles  []string `json:"ancestorTitles"`
	Title           string   `json:"title"`
	FullName        string   `json:"fullName"`
	Status          string   `json:"status"`
	Duration        float64  `json:"duration"`
	FailureMessages []string `json:"failureMessages"`
}

// Vitest parses the report Vitest's json reporter writes, alone or among
// other output lines. Suites are test files relative to dir, so the same
// file matches across worktrees. A file that failed without a failed test,
// as one that does not load, becomes one failed case named FileCase.
func Vitest(data []byte, dir string) ([]evidence.Case, error) {
	report, ok := findReport(data)
	if !ok {
		return nil, errors.New("no Vitest JSON report; run vitest with --reporter=json")
	}
	dirs := []string{dir}
	// Vitest names files by their real path.
	if real, err := filepath.EvalSymlinks(dir); err == nil && real != dir {
		dirs = append(dirs, real)
	}
	var out []evidence.Case
	for _, f := range *report.TestResults {
		suite := relSuite(f.Name, dirs)
		failed := false
		for _, a := range f.AssertionResults {
			c := evidence.Case{Suite: suite, Name: a.FullName, DurationMs: millis(a.Duration / 1000)}
			if c.Name == "" {
				c.Name = strings.Join(append(append([]string{}, a.AncestorTitles...), a.Title), " ")
			}
			switch a.Status {
			case "passed":
				c.Status = evidence.CaseStatusPassed
			case "failed":
				c.Status = evidence.CaseStatusFailed
				c.Output = strings.Join(a.FailureMessages, "\n")
				c.Message = firstLine(c.Output)
				failed = true
			default:
				// skipped, pending, todo and disabled did not run.
				c.Status = evidence.CaseStatusSkipped
			}
			out = append(out, c)
		}
		if f.Status == "failed" && !failed {
			msg := strings.TrimSpace(f.Message)
			out = append(out, evidence.Case{Suite: suite, Name: FileCase, Status: evidence.CaseStatusFailed, Message: firstLine(msg), Output: msg})
		}
	}
	return out, nil
}

// relSuite is name relative to the first of dirs that holds it, or name
// itself when none does.
func relSuite(name string, dirs []string) string {
	if !filepath.IsAbs(name) {
		return name
	}
	for _, d := range dirs {
		if r, err := filepath.Rel(d, name); err == nil && !strings.HasPrefix(r, "..") {
			return filepath.ToSlash(r)
		}
	}
	return name
}

// findReport decodes the whole input as a report, or else the first line
// that starts one.
func findReport(data []byte) (vitestReport, bool) {
	var report vitestReport
	if err := json.Unmarshal(data, &report); err == nil && report.TestResults != nil {
		return report, true
	}
	for off := 0; off < len(data); {
		if data[off] == '{' {
			var r vitestReport
			if err := json.NewDecoder(bytes.NewReader(data[off:])).Decode(&r); err == nil && r.TestResults != nil {
				return r, true
			}
		}
		next := bytes.IndexByte(data[off:], '\n')
		if next < 0 {
			break
		}
		off += next + 1
	}
	return vitestReport{}, false
}
