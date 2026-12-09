package runner

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
)

const gradleXML = `<?xml version="1.0" encoding="UTF-8"?>
<testsuite name="com.example.OrderTest" tests="3" skipped="1" failures="1" errors="0" time="0.5">
  <testcase name="createsOrder()" classname="com.example.OrderTest" time="0.25"/>
  <testcase name="rejectsEmptyCart()" classname="com.example.OrderTest" time="0.125">
    <failure message="expected: &lt;400&gt; but was: &lt;200&gt;" type="org.opentest4j.AssertionFailedError">org.opentest4j.AssertionFailedError: expected: &lt;400&gt; but was: &lt;200&gt;
	at com.example.OrderTest.rejectsEmptyCart(OrderTest.java:42)</failure>
    <system-out>creating order</system-out>
  </testcase>
  <testcase name="later()" classname="com.example.OrderTest" time="0">
    <skipped/>
  </testcase>
  <system-out><![CDATA[]]></system-out>
</testsuite>`

const surefireXML = `<testsuites>
  <testsuite name="pkg.A">
    <testcase name="errs" classname="pkg.A" time="1.5"><error message="boom"/></testcase>
    <testcase name="noMessage"><failure>line one
line two</failure></testcase>
  </testsuite>
</testsuites>`

func TestJUnit(t *testing.T) {
	tests := []struct {
		name    string
		xml     string
		want    []evidence.Case
		wantErr string
	}{
		{
			name: "gradle",
			xml:  gradleXML,
			want: []evidence.Case{
				{Suite: "com.example.OrderTest", Name: "createsOrder()", Status: evidence.CaseStatusPassed, DurationMs: 250},
				{Suite: "com.example.OrderTest", Name: "rejectsEmptyCart()", Status: evidence.CaseStatusFailed, DurationMs: 125,
					Message: "expected: <400> but was: <200>",
					Output:  "org.opentest4j.AssertionFailedError: expected: <400> but was: <200>\n\tat com.example.OrderTest.rejectsEmptyCart(OrderTest.java:42)\ncreating order"},
				{Suite: "com.example.OrderTest", Name: "later()", Status: evidence.CaseStatusSkipped},
			},
		},
		{
			name: "surefire with errors and a suite name for the class",
			xml:  surefireXML,
			want: []evidence.Case{
				{Suite: "pkg.A", Name: "errs", Status: evidence.CaseStatusFailed, DurationMs: 1500, Message: "boom"},
				{Suite: "pkg.A", Name: "noMessage", Status: evidence.CaseStatusFailed, Message: "line one", Output: "line one\nline two"},
			},
		},
		{name: "not junit", xml: `<html></html>`, wantErr: "not JUnit XML"},
		{name: "broken", xml: `<testsuite><testcase`, wantErr: "XML"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := JUnit(strings.NewReader(tt.xml))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("JUnit: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("cases =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

const goJSON = `{"Action":"start","Package":"example.com/m/a"}
{"Action":"run","Package":"example.com/m/a","Test":"TestOK"}
{"Action":"output","Package":"example.com/m/a","Test":"TestOK","Output":"=== RUN   TestOK\n"}
{"Action":"pass","Package":"example.com/m/a","Test":"TestOK","Elapsed":0.01}
{"Action":"run","Package":"example.com/m/a","Test":"TestBad"}
{"Action":"output","Package":"example.com/m/a","Test":"TestBad","Output":"=== RUN   TestBad\n"}
{"Action":"output","Package":"example.com/m/a","Test":"TestBad","Output":"    a_test.go:9: got 1, want 2\n"}
{"Action":"output","Package":"example.com/m/a","Test":"TestBad","Output":"--- FAIL: TestBad (0.02s)\n"}
{"Action":"fail","Package":"example.com/m/a","Test":"TestBad","Elapsed":0.02}
{"Action":"skip","Package":"example.com/m/a","Test":"TestLater","Elapsed":0}
{"Action":"fail","Package":"example.com/m/a","Elapsed":0.5}
not json: some stray line
{"Action":"output","Package":"example.com/m/b","Output":"# example.com/m/b\n"}
{"Action":"output","Package":"example.com/m/b","Output":"b.go:3:1: syntax error\n"}
{"Action":"fail","Package":"example.com/m/b","Elapsed":0}
`

func TestGoJSON(t *testing.T) {
	got, err := GoJSON([]byte(goJSON))
	if err != nil {
		t.Fatalf("GoJSON: %v", err)
	}
	want := []evidence.Case{
		{Suite: "example.com/m/a", Name: "TestOK", Status: evidence.CaseStatusPassed, DurationMs: 10},
		{Suite: "example.com/m/a", Name: "TestBad", Status: evidence.CaseStatusFailed, DurationMs: 20,
			Message: "a_test.go:9: got 1, want 2",
			Output:  "=== RUN   TestBad\n    a_test.go:9: got 1, want 2\n--- FAIL: TestBad (0.02s)\n"},
		{Suite: "example.com/m/a", Name: "TestLater", Status: evidence.CaseStatusSkipped},
		{Suite: "example.com/m/b", Name: PackageCase, Status: evidence.CaseStatusFailed,
			Message: "b.go:3:1: syntax error", Output: "# example.com/m/b\nb.go:3:1: syntax error\n"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cases =\n%+v\nwant\n%+v", got, want)
	}
}

// Since Go 1.24 build errors come as build-output events of an import
// path that the package's fail event names.
func TestGoJSONBuildFailure(t *testing.T) {
	const out = `{"ImportPath":"example.com/gj/b [example.com/gj/b.test]","Action":"build-output","Output":"# example.com/gj/b [example.com/gj/b.test]\n"}
{"ImportPath":"example.com/gj/b [example.com/gj/b.test]","Action":"build-output","Output":"b/b.go:3:23: cannot use \"x\" (untyped string constant) as int value in return statement\n"}
{"ImportPath":"example.com/gj/b [example.com/gj/b.test]","Action":"build-fail"}
{"Action":"start","Package":"example.com/gj/b"}
{"Action":"output","Package":"example.com/gj/b","Output":"FAIL\texample.com/gj/b [build failed]\n"}
{"Action":"fail","Package":"example.com/gj/b","Elapsed":0,"FailedBuild":"example.com/gj/b [example.com/gj/b.test]"}
`
	got, err := GoJSON([]byte(out))
	if err != nil {
		t.Fatalf("GoJSON: %v", err)
	}
	want := []evidence.Case{{Suite: "example.com/gj/b", Name: PackageCase, Status: evidence.CaseStatusFailed,
		Message: `b/b.go:3:23: cannot use "x" (untyped string constant) as int value in return statement`,
		Output:  "# example.com/gj/b [example.com/gj/b.test]\nb/b.go:3:23: cannot use \"x\" (untyped string constant) as int value in return statement\nFAIL\texample.com/gj/b [build failed]\n"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cases =\n%+v\nwant\n%+v", got, want)
	}
}

// testdata/parallel-panic.jsonl is real `go test -json` output, paths
// shortened: TestB panics while the parallel TestA is still running, so
// TestA never ends.
func TestGoJSONUnfinishedTests(t *testing.T) {
	parallel, err := os.ReadFile(filepath.Join("testdata", "parallel-panic.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	const unfinishedPanic = `{"Action":"run","Package":"p","Test":"TestP"}
{"Action":"output","Package":"p","Test":"TestP","Output":"=== RUN   TestP\n"}
{"Action":"output","Package":"p","Test":"TestP","Output":"panic: nil map\n"}
{"Action":"run","Package":"p","Test":"TestQ"}
{"Action":"output","Package":"p","Test":"TestQ","Output":"=== RUN   TestQ\n"}
{"Action":"fail","Package":"p","Elapsed":0.1}
`
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{name: "a parallel test that never ended is dropped", in: string(parallel), want: []string{"TestB failed: panic: boom [recovered, repanicked]"}},
		{name: "an unfinished test that panicked failed", in: unfinishedPanic, want: []string{"TestP failed: panic: nil map"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cases, err := GoJSON([]byte(tt.in))
			if err != nil {
				t.Fatalf("GoJSON: %v", err)
			}
			var got []string
			for _, c := range cases {
				got = append(got, c.Name+" "+string(c.Status)+": "+c.Message)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("cases = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGoJSONWithoutEvents(t *testing.T) {
	if _, err := GoJSON([]byte("ok  \texample.com/m\t0.1s\n")); err == nil {
		t.Fatal("GoJSON accepted output with no test events")
	}
}

const vitestJSON = `{"numTotalTests":3,"testResults":[
 {"name":"/w/web/src/a.test.ts","status":"failed","message":"","assertionResults":[
  {"ancestorTitles":["math"],"fullName":"math adds","title":"adds","status":"passed","duration":3,"failureMessages":[]},
  {"ancestorTitles":["math"],"fullName":"math divides","title":"divides","status":"failed","duration":4.6,
   "failureMessages":["AssertionError: expected 1 to be 2\n    at a.test.ts:8:5"]},
  {"ancestorTitles":[],"fullName":"todo one","title":"todo one","status":"todo","failureMessages":[]}
 ]},
 {"name":"/w/web/src/b.test.ts","status":"failed","message":"Failed to load b.test.ts","assertionResults":[]}
]}`

func TestVitest(t *testing.T) {
	want := []evidence.Case{
		{Suite: "src/a.test.ts", Name: "math adds", Status: evidence.CaseStatusPassed, DurationMs: 3},
		{Suite: "src/a.test.ts", Name: "math divides", Status: evidence.CaseStatusFailed, DurationMs: 5,
			Message: "AssertionError: expected 1 to be 2", Output: "AssertionError: expected 1 to be 2\n    at a.test.ts:8:5"},
		{Suite: "src/a.test.ts", Name: "todo one", Status: evidence.CaseStatusSkipped},
		{Suite: "src/b.test.ts", Name: FileCase, Status: evidence.CaseStatusFailed,
			Message: "Failed to load b.test.ts", Output: "Failed to load b.test.ts"},
	}
	tests := []struct {
		name string
		data string
	}{
		{name: "file", data: vitestJSON},
		{name: "output with other lines around", data: "\n RUN  v1.6.0 /w/web\n" + vitestJSON + "\nDone in 2s\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Vitest([]byte(tt.data), "/w/web")
			if err != nil {
				t.Fatalf("Vitest: %v", err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("cases =\n%+v\nwant\n%+v", got, want)
			}
		})
	}
	if _, err := Vitest([]byte("no json here"), "/w"); err == nil {
		t.Fatal("Vitest accepted output with no report")
	}
}

// Vitest names files by their real path, which differs from the test's
// folder when that folder is reached through a symbolic link.
func TestVitestThroughASymlink(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(root, "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	report := `{"testResults":[{"name":` + strconv.Quote(filepath.Join(real, "src", "a.test.ts")) + `,"status":"failed","message":"boom","assertionResults":[]}]}`
	got, err := Vitest([]byte(report), link)
	if err != nil {
		t.Fatalf("Vitest: %v", err)
	}
	if len(got) != 1 || got[0].Suite != "src/a.test.ts" {
		t.Fatalf("cases = %+v, want one in suite src/a.test.ts", got)
	}
}

func TestReaderReadsFilesTheCommandWrote(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) string {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	old := write("build/test-results/test/TEST-old.xml", surefireXML)
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	spec := config.Results{Format: config.JUnit, Path: "build/test-results/**/*.xml"}

	read := Reader{}.Start(dir, dir, spec)
	if _, err := read(nil); err == nil || !strings.Contains(err.Error(), "older") {
		t.Fatalf("err = %v, want one saying only older files match", err)
	}

	write("build/test-results/test/TEST-a.xml", gradleXML)
	write("build/test-results/test/notes.txt", "not xml")
	got, err := read(nil)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(got) != 3 || got[1].Name != "rejectsEmptyCart()" {
		t.Fatalf("cases = %+v, want the three of the new file only", got)
	}
}

func TestReaderReadsOutput(t *testing.T) {
	dir := t.TempDir()
	read := Reader{}.Start(dir, dir, config.Results{Format: config.GoJSON})
	got, err := read([]byte(goJSON))
	if err != nil || len(got) != 4 {
		t.Fatalf("read = %d cases, %v; want 4", len(got), err)
	}

	read = Reader{}.Start(dir, dir, config.Results{Format: config.JUnit, Path: "*.xml"})
	if _, err := read(nil); err == nil || !strings.Contains(err.Error(), "no result files match") {
		t.Fatalf("err = %v, want one saying nothing matched", err)
	}
}

func TestFind(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"report.xml", "out/a.xml", "out/b.xml", "locked/x.xml", "out/locked/y.xml"} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("12345"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Folders the walk cannot read are skipped, not fatal.
	for _, d := range []string{"locked", "out/locked"} {
		p := filepath.Join(dir, filepath.FromSlash(d))
		if err := os.Chmod(p, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(p, 0o755) })
	}
	since := time.Now().Add(-time.Hour)
	tests := []struct {
		name     string
		pattern  string
		maxTotal int64
		want     []string
		wantErr  string
	}{
		{name: "a plain path is read without a walk", pattern: "report.xml", maxTotal: 100, want: []string{"report.xml"}},
		{name: "a plain path that is missing", pattern: "missing.xml", maxTotal: 100},
		{name: "a walk skips unreadable folders", pattern: "out/**/*.xml", maxTotal: 100, want: []string{"out/a.xml", "out/b.xml"}},
		{name: "files larger in all than the cap", pattern: "out/*.xml", maxTotal: 8, wantErr: "larger than"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files, _, err := find(dir, tt.pattern, since, tt.maxTotal)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("find: %v", err)
			}
			var got []string
			for _, f := range files {
				got = append(got, rel(dir, f))
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("files = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReaderNamesSuitesByWhereTheCommandRan(t *testing.T) {
	// In a workspace container the command ran in /workspace/web while the
	// files are read on the host.
	data := `{"testResults":[{"name":"/workspace/web/src/a.test.ts","status":"failed","assertionResults":[{"fullName":"a","status":"failed"}]}]}`
	read := Reader{}.Start(t.TempDir(), "/workspace/web", config.Results{Format: config.VitestJSON})
	got, err := read([]byte(data))
	if err != nil || len(got) != 1 || got[0].Suite != "src/a.test.ts" {
		t.Fatalf("read = %+v, %v; want suite src/a.test.ts", got, err)
	}
}
