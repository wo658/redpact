package report

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

// twoVersions is a report through two versions: v1 on base b1, a change
// request, then v2 that answers it.
func twoVersions(t *testing.T) Report {
	t.Helper()
	r, err := Submit(Report{}, "first", Markdown, codeA, "b1", t1)
	if err != nil {
		t.Fatal(err)
	}
	if r, err = RequestChanges(r, "rename it", t2); err != nil {
		t.Fatal(err)
	}
	if r, err = Submit(r, "renamed", Markdown, codeB, "b2", t3); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestVersionHistoryIsKept(t *testing.T) {
	r := twoVersions(t)
	wantSubs := []Submission{
		{Version: 1, Head: "a", Base: "b1", At: t1, Summary: "first"},
		{Version: 2, Head: "b", Base: "b2", At: t3, Summary: "renamed"},
	}
	if !reflect.DeepEqual(r.Submissions, wantSubs) {
		t.Fatalf("submissions = %+v, want %+v", r.Submissions, wantSubs)
	}
	two := 2
	wantRequests := []ChangeRequest{{ID: 1, Body: "rename it", At: t2, Version: 1, AnsweredBy: &two}}
	if !reflect.DeepEqual(r.ChangeRequests, wantRequests) {
		t.Fatalf("change requests = %+v, want %+v", r.ChangeRequests, wantRequests)
	}
}

func TestAClosedRequestKeepsItsAnswer(t *testing.T) {
	r := twoVersions(t)
	r, _ = Submit(r, "third", Markdown, codeA, "b2", t3)
	if got := r.ChangeRequests[0].AnsweredBy; got == nil || *got != 2 {
		t.Fatalf("answeredBy = %v, want 2: a later version does not answer it again", got)
	}
}

func TestStepTo(t *testing.T) {
	r := twoVersions(t)
	tests := []struct {
		name    string
		r       Report
		n       int
		want    Step
		wantErr error
	}{
		{
			name: "the second version",
			r:    r, n: 2,
			want: Step{
				From:     Submission{Version: 1, Head: "a", Base: "b1", At: t1, Summary: "first"},
				To:       Submission{Version: 2, Head: "b", Base: "b2", At: t3, Summary: "renamed"},
				Answered: []ChangeRequest{r.ChangeRequests[0]},
			},
		},
		{name: "the first version has nothing before it", r: r, n: 1, wantErr: ErrFirstVersion},
		{name: "a version not submitted yet", r: r, n: 3, wantErr: ErrUnknownVersion},
		{name: "version zero", r: r, n: 0, wantErr: ErrUnknownVersion},
		{
			name: "stored before versions were kept",
			r:    Report{Version: 2, Summary: &Summary{Text: "s", At: t1, Source: codeA}},
			n:    2, wantErr: ErrUnknownVersion,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := StepTo(tt.r, tt.n)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("StepTo =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

func TestStepToAnswersOnlyItsOwnRequests(t *testing.T) {
	r := twoVersions(t)
	r, _ = Submit(r, "third", Markdown, codeA, "b3", t3.Add(time.Hour))
	got, err := StepTo(r, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got.Answered == nil || len(got.Answered) != 1 {
		t.Fatalf("answered = %+v", got.Answered)
	}
	third, _ := StepTo(r, 3)
	if third.Answered == nil || len(third.Answered) != 0 {
		t.Fatalf("step to 3 = %+v, want no answered requests", third)
	}
}

func TestNewDiff(t *testing.T) {
	r := twoVersions(t)
	step, err := StepTo(r, 2)
	if err != nil {
		t.Fatal(err)
	}
	files := make([]FileStat, MaxDiffFiles+1)
	for i := range files {
		files[i] = FileStat{Path: "f", Insertions: 2, Deletions: 1}
	}
	files[0].Binary, files[0].Insertions, files[0].Deletions = true, 0, 0
	base := &BaseMove{Name: "main", From: "b2", To: "b9", Commits: 4}

	got := NewDiff("816fc349d3fa", step, Range{Rewritten: true, Files: files}, base)
	if got.ReportID != "816fc349d3fa" || got.Version != 2 || !got.Rewritten || got.Base != base {
		t.Fatalf("diff = %+v", got)
	}
	wantFrom := VersionPoint{Version: 1, Head: "a", Base: "b1", SubmittedAt: t1}
	wantTo := VersionPoint{Version: 2, Head: "b", Base: "b2", SubmittedAt: t3}
	if got.From != wantFrom || got.To != wantTo {
		t.Fatalf("from %+v to %+v; want %+v and %+v", got.From, got.To, wantFrom, wantTo)
	}
	// Totals count every file; the list is capped.
	wantTotals := Files{Changed: MaxDiffFiles + 1, Insertions: 2 * MaxDiffFiles, Deletions: MaxDiffFiles}
	if got.Totals != wantTotals || len(got.Files) != MaxDiffFiles || !got.FilesTruncated {
		t.Fatalf("totals %+v, %d files, truncated %v; want %+v", got.Totals, len(got.Files), got.FilesTruncated, wantTotals)
	}
	if len(got.ChangeRequests) != 1 || got.ChangeRequests[0].Body != "rename it" {
		t.Fatalf("change requests = %+v", got.ChangeRequests)
	}

	// Lists are arrays in JSON even when empty.
	empty := NewDiff("816fc349d3fa", Step{}, Range{}, nil)
	if empty.Commits == nil || empty.Files == nil || empty.ChangeRequests == nil || empty.Base != nil {
		t.Fatalf("empty diff = %+v", empty)
	}
}

func TestViewListsVersions(t *testing.T) {
	r := twoVersions(t)
	v := NewView("816fc349d3fa", r, codeB, Facts{})
	want := []VersionView{
		{Version: 1, Head: "a", SubmittedAt: t1, Summary: "first"},
		{Version: 2, Head: "b", SubmittedAt: t3, Summary: "renamed"},
	}
	if !reflect.DeepEqual(v.Versions, want) {
		t.Fatalf("versions = %+v, want %+v", v.Versions, want)
	}
	// A report stored before the texts were kept knows only the current one.
	old := r
	old.Submissions = []Submission{{Version: 1, Head: "a", At: t1}, {Version: 2, Head: "b", At: t3}}
	if got := NewView("816fc349d3fa", old, codeB, Facts{}).Versions; got[0].Summary != "" || got[1].Summary != "renamed" {
		t.Fatalf("old versions = %+v, want v1 without text and v2 with the current one", got)
	}
	if empty := NewView("816fc349d3fa", Report{}, codeA, Facts{}); empty.Versions == nil {
		t.Fatal("versions of an empty report are null, want an empty list")
	}
}
