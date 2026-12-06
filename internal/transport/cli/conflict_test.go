package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/verdict"
)

// A run whose commands pass can still be blocked by a merge conflict; next
// says how to clear it and the exit code stays 0, since no test failed.
func TestRunTestOutputWithConflicts(t *testing.T) {
	run := passedRun()
	run.Verdict = evidence.Verdict{State: verdict.Blocked, Reasons: []verdict.Reason{verdict.Conflict}}
	run.Base = &evidence.BaseRef{Branch: "main", Commit: "b1"}
	run.Conflicts = []string{"a.txt", "dir/b.txt"}
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"test"}, Env{Stdout: &stdout, Stderr: &stderr, Tester: &fakeTester{run: run}})
	var out struct {
		Conflicts []string
		Next      string
	}
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
	}
	want := "Merging this branch into main conflicts in a.txt, dir/b.txt. Merge main into this branch, resolve the conflicts, commit and run `redpact test` again."
	if code != ExitPassed || out.Next != want || !reflect.DeepEqual(out.Conflicts, run.Conflicts) {
		t.Fatalf("exit %d, conflicts %v, next %q; want exit 0 and next %q", code, out.Conflicts, out.Next, want)
	}
}
