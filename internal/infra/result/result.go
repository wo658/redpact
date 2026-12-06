// Package result reads per-case test results: JUnit XML files, `go test
// -json` events and Vitest's JSON report (decision 0020).
package result

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/scope"
	"github.com/wo658/redpact/internal/domain/testdef"
)

// PackageCase names the case of a Go package that failed without a failed
// test, such as one that does not build.
const PackageCase = "(package)"

// FileCase names the case of a Vitest file that failed without a failed
// test, such as one that does not load.
const FileCase = "(file)"

// maxFile bounds one result file and maxTotal all of a test's; larger
// ones are not read.
const (
	maxFile  = 64 << 20
	maxTotal = 256 << 20
)

// Reader reads a test's results from files in its folder or from its
// output.
type Reader struct{}

// Start is called before the command runs and returns what reads the
// results after it. Files older than the start are another run's, so they
// are left out. dir is the folder the files are read from; ranIn is the
// folder the command ran in as it saw it, which suite names are relative
// to: the same as dir on the host, /workspace/... in a workspace container.
// output is what it printed.
func (Reader) Start(dir, ranIn string, spec testdef.Results) func(output []byte) ([]evidence.Case, error) {
	// File systems keep whole seconds at worst.
	since := time.Now().Truncate(time.Second)
	return func(output []byte) ([]evidence.Case, error) {
		if spec.Path == "" {
			return parse(spec.Format, output, ranIn)
		}
		return readFiles(dir, ranIn, spec, since)
	}
}

func readFiles(dir, ranIn string, spec testdef.Results, since time.Time) ([]evidence.Case, error) {
	files, older, err := find(dir, spec.Path, since, maxTotal)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 && older > 0 {
		return nil, fmt.Errorf("no result files written by this run match %s; %d older ones were left out", spec.Path, older)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no result files match %s", spec.Path)
	}
	var cases []evidence.Case
	var problems []error
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		got, err := parse(spec.Format, data, ranIn)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", rel(dir, f), err))
			continue
		}
		cases = append(cases, got...)
	}
	return cases, errors.Join(problems...)
}

func parse(format testdef.Format, data []byte, dir string) ([]evidence.Case, error) {
	switch format {
	case testdef.JUnit:
		return JUnit(bytes.NewReader(data))
	case testdef.GoJSON:
		return GoJSON(data)
	case testdef.VitestJSON:
		return Vitest(data, dir)
	default:
		return nil, fmt.Errorf("unknown results format %q", format)
	}
}

// find lists the regular files under dir that match pattern and were
// written since then, sorted, and counts the matching older ones. A pattern
// without wildcards names one file; any other is walked only below its
// leading folders, to keep out of the rest of the worktree. Folders that
// cannot be read are skipped. Files larger than maxFile, or than maxTotal
// together, are an error.
func find(dir, pattern string, since time.Time, maxTotal int64) (files []string, older int, err error) {
	var total int64
	add := func(p string, info fs.FileInfo) error {
		if info.ModTime().Before(since) {
			older++
			return nil
		}
		if info.Size() > maxFile {
			return fmt.Errorf("%s is larger than %d MiB", rel(dir, p), maxFile>>20)
		}
		total += info.Size()
		if total > maxTotal {
			return fmt.Errorf("the files matching %s are larger than %d MiB in all", pattern, maxTotal>>20)
		}
		files = append(files, p)
		return nil
	}
	if !strings.ContainsAny(pattern, wildcards) {
		p := filepath.Join(dir, filepath.FromSlash(pattern))
		info, err := os.Stat(p)
		if err != nil || !info.Mode().IsRegular() {
			// A missing file is reported as matching nothing.
			return nil, 0, nil
		}
		return files, older, add(p, info)
	}
	start := filepath.Join(dir, filepath.FromSlash(literalPrefix(pattern)))
	walkErr := filepath.WalkDir(start, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			// A folder that cannot be read holds no results we can read.
			if p == start {
				return fs.SkipAll
			}
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !scope.Match(pattern, rel(dir, p)) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		return add(p, info)
	})
	slices.Sort(files)
	return files, older, walkErr
}

// wildcards are the characters that make a path a pattern.
const wildcards = `*?[`

// literalPrefix is the leading folders of a glob that hold no pattern.
func literalPrefix(pattern string) string {
	elems := strings.Split(pattern, "/")
	var out []string
	for _, e := range elems[:len(elems)-1] {
		if strings.ContainsAny(e, wildcards) {
			break
		}
		out = append(out, e)
	}
	return path.Join(out...)
}

func rel(dir, p string) string {
	r, err := filepath.Rel(dir, p)
	if err != nil {
		return p
	}
	return filepath.ToSlash(r)
}

// millis converts seconds to whole milliseconds.
func millis(seconds float64) int64 {
	return int64(math.Round(seconds * 1000))
}

// firstLine is the first line of s that says something, skipping lines
// that only frame a test's output.
func firstLine(s string, skip ...string) string {
	for line := range strings.Lines(s) {
		line = strings.TrimSpace(line)
		if line == "" || slices.ContainsFunc(skip, func(p string) bool { return strings.HasPrefix(line, p) }) {
			continue
		}
		return line
	}
	return ""
}
