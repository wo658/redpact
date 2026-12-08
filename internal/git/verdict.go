package git

import "github.com/wo658/redpact/internal/evidence"

// JudgeCommits fills each commit's verdict in place: trees names
// each commit's tree by SHA and verdicts the verdict state runs gave a
// tree. A commit whose tree no run tested keeps null.
func JudgeCommits(commits []Commit, trees map[string]string, verdicts map[string]evidence.State) {
	for i := range commits {
		tree, ok := trees[commits[i].SHA]
		if !ok {
			continue
		}
		if state, ok := verdicts[tree]; ok {
			commits[i].Verdict = &state
		}
	}
}
