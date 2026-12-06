package git

import (
	"context"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/domain/report"
)

func TestRangeAndCount(t *testing.T) {
	repo, wt, sha := historyRepo(t)
	ctx := context.Background()
	write(t, repo, "d.txt", "dee\n")
	commit(t, repo, "third")
	third := head(t, repo)

	tests := []struct {
		name     string
		from, to string
		limit    int
		want     []string
	}{
		{name: "two commits on main", from: sha["first"], to: third, limit: 10, want: []string{third, sha["second"]}},
		{name: "capped", from: sha["first"], to: third, limit: 1, want: []string{third}},
		{name: "nothing new", from: third, to: sha["second"], limit: 10, want: []string{}},
		{name: "across branches", from: sha["second"], to: sha["f1"], limit: 10, want: []string{sha["f1"]}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			commits, err := CLI{}.Range(ctx, wt, tt.from, tt.to, tt.limit)
			if err != nil {
				t.Fatalf("Range: %v", err)
			}
			got := []string{}
			for _, c := range commits {
				got = append(got, c.SHA)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Range = %v, want %v", got, tt.want)
			}
			n, err := CLI{}.Count(ctx, wt, tt.from, tt.to)
			if err != nil || (tt.limit == 10 && n != len(tt.want)) {
				t.Fatalf("Count = %d, %v; want %d", n, err, len(tt.want))
			}
		})
	}
	if _, err := (CLI{}).Range(ctx, wt, "0123456789abcdef0123456789abcdef01234567", third, 10); err == nil {
		t.Fatal("Range from a missing commit: no error")
	}
}

func TestRangeStat(t *testing.T) {
	_, wt, sha := historyRepo(t)
	got, err := CLI{}.RangeStat(context.Background(), wt, sha["f1"], sha["second"])
	if err != nil {
		t.Fatalf("RangeStat: %v", err)
	}
	// f1 added new.txt and deleted b.txt; second edited a.txt and added a
	// binary file.
	want := []report.FileStat{
		{Path: "a.txt", Insertions: 1, Deletions: 1},
		{Path: "b.txt", Insertions: 1},
		{Path: "bin.dat", Binary: true},
		{Path: "new.txt", Deletions: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("RangeStat =\n%+v\nwant\n%+v", got, want)
	}
}
