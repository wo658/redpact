package report

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/domain/history"
	domain "github.com/wo658/redpact/internal/domain/report"
	"github.com/wo658/redpact/internal/domain/verdict"
)

// twoVersions submits version 1 on c1 with main at b1, asks for a change, and submits version 2 on c2 with main at b2.
func twoVersions(t *testing.T) *harness {
	t.Helper()
	h := newHarness()
	ctx := context.Background()
	h.git.tips = map[string]string{"main^{commit}": "b1"}
	if _, err := h.Submit(ctx, root, "first", domain.Markdown); err != nil {
		t.Fatal(err)
	}
	if _, err := h.RequestChanges(ctx, id, "rename it"); err != nil {
		t.Fatal(err)
	}
	h.git.source = codeB
	h.git.tips["main^{commit}"] = "b2"
	h.clock.now = t0.Add(time.Hour)
	if _, err := h.Submit(ctx, root, "renamed", domain.Markdown); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestSubmitRecordsTheBase(t *testing.T) {
	h := twoVersions(t)
	r := h.store.reports[id]
	if len(r.Submissions) != 2 || r.Submissions[0].Base != "b1" || r.Submissions[1].Base != "b2" || r.Submissions[1].Head != "c2" {
		t.Fatalf("submissions = %+v, want each with the base it was written on", r.Submissions)
	}
}

func TestDiff(t *testing.T) {
	h := twoVersions(t)
	at := t0.Add(-time.Hour)
	h.git.ranged = []history.Commit{
		{SHA: "c2", Message: "rename", Author: "sora", At: at},
		{SHA: "k1", Message: "wip", Author: "sora", At: at},
	}
	h.git.stat = []domain.FileStat{{Path: "a.go", Insertions: 3, Deletions: 1}}
	h.git.tips["main^{commit}"] = "b3"
	h.git.counts = map[string]int{"b2..b3": 5}

	got, err := h.Diff(context.Background(), id, 2)
	if err != nil {
		t.Fatal(err)
	}
	ready := verdict.Ready
	two := 2
	want := domain.VersionDiff{
		ReportID: id,
		Version:  2,
		From:     domain.VersionPoint{Version: 1, Head: "c1", Base: "b1", SubmittedAt: t0},
		To:       domain.VersionPoint{Version: 2, Head: "c2", Base: "b2", SubmittedAt: t0.Add(time.Hour)},
		// The fake calls c1 no ancestor of c2.
		Rewritten: true,
		Commits: []domain.Commit{
			{SHA: "c2", Message: "rename", Author: "sora", At: at, Verdict: &ready},
			{SHA: "k1", Message: "wip", Author: "sora", At: at},
		},
		Files:          []domain.FileStat{{Path: "a.go", Insertions: 3, Deletions: 1}},
		Totals:         domain.Files{Changed: 1, Insertions: 3, Deletions: 1},
		Base:           &domain.BaseMove{Name: "main", From: "b2", To: "b3", Commits: 5},
		ChangeRequests: []domain.ChangeRequest{{ID: 1, Body: "rename it", At: t0, Version: 1, AnsweredBy: &two}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Diff =\n%+v\nwant\n%+v", got, want)
	}
	if h.git.rangedArgs != root+" c1 c2 51" || h.git.statArgs != root+" c1 c2" {
		t.Fatalf("read range %q and stat %q", h.git.rangedArgs, h.git.statArgs)
	}
}

func TestDiffTruncatesCommits(t *testing.T) {
	h := twoVersions(t)
	h.git.ranged = make([]history.Commit, domain.MaxCommits+1)
	got, err := h.Diff(context.Background(), id, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Commits) != domain.MaxCommits || !got.CommitsTruncated {
		t.Fatalf("%d commits, truncated %v; want %d and true", len(got.Commits), got.CommitsTruncated, domain.MaxCommits)
	}
}

func TestDiffWithoutABaseMove(t *testing.T) {
	h := twoVersions(t)
	// The base branch is gone: how far it moved is not known.
	delete(h.git.tips, "main^{commit}")
	got, err := h.Diff(context.Background(), id, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got.Base != nil {
		t.Fatalf("base = %+v, want nil", got.Base)
	}
}

func TestDiffRefusals(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		n       int
		break_  func(h *harness)
		wantErr error
	}{
		{name: "an unknown checkout", id: "bbbbbbbbbbbb", n: 2, wantErr: ErrNotFound},
		{name: "a version not submitted", id: id, n: 3, wantErr: ErrUnknownVersion},
		{name: "the first version", id: id, n: 1, wantErr: ErrFirstVersion},
		{name: "a log git cannot read", id: id, n: 2, break_: func(h *harness) { h.git.rangeErr = errBroken }, wantErr: errBroken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := twoVersions(t)
			if tt.break_ != nil {
				tt.break_(h)
			}
			if _, err := h.Diff(context.Background(), tt.id, tt.n); !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}
