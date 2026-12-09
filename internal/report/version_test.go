package report

import (
	"reflect"
	"testing"
)

// twoVersions is a report through two versions: v1 on base b1, a change
// request, then v2 that answers it.
func twoVersions(t *testing.T) Report {
	t.Helper()
	r, err := Submit(Report{}, "first", FormatMarkdown, codeA, "b1", t1)
	if err != nil {
		t.Fatal(err)
	}
	if r, err = RequestChanges(r, "rename it", t2); err != nil {
		t.Fatal(err)
	}
	if r, err = Submit(r, "renamed", FormatMarkdown, codeB, "b2", t3); err != nil {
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
	r, _ = Submit(r, "third", FormatMarkdown, codeA, "b2", t3)
	if got := r.ChangeRequests[0].AnsweredBy; got == nil || *got != 2 {
		t.Fatalf("answeredBy = %v, want 2: a later version does not answer it again", got)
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
