package report

import (
	"fmt"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/verdict"
)

func TestFailureRequest(t *testing.T) {
	newCase := evidence.Case{Suite: "p", Name: "TestA", Status: evidence.CaseFailed, Message: "want 2", State: verdict.NewFailure}
	oldCase := evidence.Case{Name: "TestB", Status: evidence.CaseFailed, Message: "boom", State: verdict.BrokenOnBase}
	plain := evidence.Case{Name: "TestC", Status: evidence.CaseFailed}
	tests := []struct {
		name     string
		failures []Failure
		want     string
	}{
		{
			name: "cases with excerpts",
			failures: []Failure{
				{Test: "unit", Case: newCase, Log: "[redpact] failed case 1 of 2: p > TestA\n    a_test.go:9: want 2\n"},
				{Test: "unit", Case: oldCase},
				{Test: "lint", Case: plain},
			},
			want: "Fix these failing test cases:\n\n" +
				"1. unit: p > TestA (new failure; passes on main)\n" +
				"   want 2\n" +
				"   ```\n" +
				"       a_test.go:9: want 2\n" +
				"   ```\n" +
				"2. unit: TestB (fails on main too)\n" +
				"   boom\n" +
				"3. lint: TestC\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FailureRequest("main", tt.failures); got != tt.want {
				t.Fatalf("request =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestFailureRequestIsCapped(t *testing.T) {
	var failures []Failure
	long := strings.Repeat("line of output\n", 100)
	for i := range 60 {
		failures = append(failures, Failure{Test: "unit", Case: evidence.Case{Name: fmt.Sprintf("Test%d", i), Status: evidence.CaseFailed, Message: strings.Repeat("m", 500)}, Log: long})
	}
	got := FailureRequest("main", failures)
	if len(got) > MaxFailureRequest {
		t.Fatalf("request is %d bytes, want at most %d", len(got), MaxFailureRequest)
	}
	if !strings.Contains(got, "more failed cases left out") {
		t.Fatalf("request does not say cases were left out:\n%s", got[len(got)-200:])
	}
	if strings.Count(got, "line of output") > excerptLines*60 {
		t.Fatal("excerpts are not cut")
	}
}
