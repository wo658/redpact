package runner

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/wo658/redpact/internal/evidence"
)

type goEvent struct {
	Action  string
	Package string
	Test    string
	Elapsed float64
	Output  string
	// ImportPath and FailedBuild tie build errors to a package (Go 1.24).
	ImportPath  string
	FailedBuild string
}

type goTest struct {
	c      evidence.Case
	build  string
	output strings.Builder
}

// GoJSON parses the events `go test -json` prints, one per line. Lines that
// are not events, such as a build tool's own, are skipped. A package that
// failed without a failed test, as one that does not build, becomes one
// failed case named PackageCase. A test that never ended in a failed
// package failed when its own output says so, as one that panicked;
// otherwise it was cut short by another test, such as a parallel one that
// panicked, and is left out.
func GoJSON(data []byte) ([]evidence.Case, error) {
	tests := map[string]*goTest{}
	var order []string
	failedPkgs := map[string]bool{}
	pkgFailedTests := map[string]bool{}
	get := func(pkg, name string) *goTest {
		key := pkg + "\x00" + name
		t, ok := tests[key]
		if !ok {
			t = &goTest{c: evidence.Case{Suite: pkg, Name: name}}
			tests[key] = t
			order = append(order, key)
		}
		return t
	}
	builds := map[string]*strings.Builder{}
	events := 0
	for line := range strings.Lines(string(data)) {
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var e goEvent
		if err := json.Unmarshal([]byte(line), &e); err != nil || e.Action == "" {
			continue
		}
		events++
		if e.Action == "build-output" {
			if builds[e.ImportPath] == nil {
				builds[e.ImportPath] = &strings.Builder{}
			}
			builds[e.ImportPath].WriteString(e.Output)
			continue
		}
		if e.Test == "" {
			switch e.Action {
			case "output":
				get(e.Package, PackageCase).output.WriteString(e.Output)
			case "fail":
				failedPkgs[e.Package] = true
				if b := builds[e.FailedBuild]; b != nil {
					get(e.Package, PackageCase).build = b.String()
				}
			}
			continue
		}
		t := get(e.Package, e.Test)
		switch e.Action {
		case "output":
			t.output.WriteString(e.Output)
		case "pass":
			t.c.Status, t.c.DurationMs = evidence.CaseStatusPassed, millis(e.Elapsed)
		case "skip":
			t.c.Status, t.c.DurationMs = evidence.CaseStatusSkipped, millis(e.Elapsed)
		case "fail":
			t.c.Status, t.c.DurationMs = evidence.CaseStatusFailed, millis(e.Elapsed)
			pkgFailedTests[e.Package] = true
		}
	}
	if events == 0 {
		return nil, errors.New("no go test -json events; run go test with -json")
	}
	for _, key := range order {
		t := tests[key]
		if t.c.Status == "" && t.c.Name != PackageCase && failedPkgs[t.c.Suite] && ownFailure(t.output.String()) {
			t.c.Status = evidence.CaseStatusFailed
			pkgFailedTests[t.c.Suite] = true
		}
	}
	var out []evidence.Case
	for _, key := range order {
		t := tests[key]
		pkg := t.c.Suite
		if t.c.Name == PackageCase {
			if !failedPkgs[pkg] || pkgFailedTests[pkg] {
				continue
			}
			t.c.Status = evidence.CaseStatusFailed
		}
		if t.c.Status == "" {
			continue
		}
		if t.c.Status == evidence.CaseStatusFailed {
			t.c.Output = t.build + t.output.String()
			t.c.Message = firstLine(t.c.Output, "=== ", "--- FAIL", "--- PASS", "--- SKIP", "# ", "FAIL", "ok ")
		}
		out = append(out, t.c)
	}
	return out, nil
}

// ownFailure reports whether a test's output shows that the test itself
// failed.
func ownFailure(output string) bool {
	for line := range strings.Lines(output) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "panic:") || strings.HasPrefix(line, "--- FAIL") {
			return true
		}
	}
	return false
}
