package git

import (
	"context"
	"strconv"
	"strings"

	"github.com/wo658/redpact/internal/domain/history"
	"github.com/wo658/redpact/internal/domain/report"
)

// Range returns up to limit commits that to has and from lacks, in the
// repository that contains dir, newest first.
func (CLI) Range(ctx context.Context, dir, from, to string, limit int) ([]history.Commit, error) {
	out, err := output(ctx, dir, "log", "-z", logFormat, "-n", strconv.Itoa(limit), "--end-of-options", from+".."+to, "--")
	if err != nil {
		return nil, err
	}
	return parseCommits(out)
}

// Count counts the commits that to has and from lacks.
func (CLI) Count(ctx context.Context, dir, from, to string) (int, error) {
	out, err := output(ctx, dir, "rev-list", "--count", "--end-of-options", from+".."+to, "--")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(out))
}

// RangeStat lists the files that differ between two commits, in path
// order, with the lines each gained and lost.
func (CLI) RangeStat(ctx context.Context, dir, from, to string) ([]report.FileStat, error) {
	out, err := output(ctx, dir, "diff", "--numstat", "-z", "--no-renames", "--no-ext-diff", "--no-textconv", "--end-of-options", from, to, "--")
	if err != nil {
		return nil, err
	}
	files := []report.FileStat{}
	for _, rec := range strings.Split(out, "\x00") {
		// "<insertions>\t<deletions>\t<path>", with "-" for a binary file.
		f := strings.SplitN(rec, "\t", 3)
		if len(f) != 3 {
			continue
		}
		stat := report.FileStat{Path: f[2], Binary: f[0] == "-"}
		stat.Insertions, _ = strconv.Atoi(f[0])
		stat.Deletions, _ = strconv.Atoi(f[1])
		files = append(files, stat)
	}
	return files, nil
}
