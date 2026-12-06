package evidence

import "github.com/wo658/redpact/internal/domain/verdict"

// TreeVerdicts maps each tested tree to the verdict state of the newest
// finished run on it, given runs newest first (decision 0014). A run counts
// only when its code did not change under it. Because runs are matched by
// tree, a run on uncommitted changes counts for the commit made from them.
func TreeVerdicts(runs []Run) map[string]verdict.State {
	out := map[string]verdict.State{}
	for _, run := range runs {
		if run.Status != Finished || run.Source == nil || run.Source.Start == nil || run.Source.End == nil {
			continue
		}
		start, end := run.Source.Start.Tree, run.Source.End.Tree
		if end == "" || start != end {
			continue
		}
		if _, seen := out[end]; !seen {
			out[end] = run.Verdict.State
		}
	}
	return out
}
