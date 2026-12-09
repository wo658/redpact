package git

import (
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

func TestJudge(t *testing.T) {
	commits := []Commit{{SHA: "c3"}, {SHA: "c2"}, {SHA: "c1"}, {SHA: "c0"}}
	trees := map[string]string{"c3": "t3", "c2": "t2", "c1": "t2"}
	verdicts := map[string]evidence.State{"t2": evidence.StateReady, "t9": evidence.StateBlocked}
	JudgeCommits(commits, trees, verdicts)

	want := []string{"", "ready", "ready", ""}
	for i, c := range commits {
		got := ""
		if c.Verdict != nil {
			got = string(*c.Verdict)
		}
		if got != want[i] {
			t.Errorf("%s verdict = %q, want %q", c.SHA, got, want[i])
		}
	}
	// Each commit has its own value, so changing one leaves the other.
	*commits[1].Verdict = evidence.StateStale
	if *commits[2].Verdict != evidence.StateReady {
		t.Fatal("commits share one verdict value")
	}
}
