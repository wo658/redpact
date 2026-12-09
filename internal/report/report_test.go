package report

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/evidence"
)

var (
	t1 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t2 = t1.Add(time.Hour)
	t3 = t2.Add(time.Hour)

	codeA = evidence.SourceState{Commit: "a", Tree: "ta"}
	codeB = evidence.SourceState{Commit: "b", Tree: "tb"}
	// committedA is codeA's uncommitted changes committed as they are.
	committedA = evidence.SourceState{Commit: "c", Tree: "ta"}
	// editedA is commit a with changes made after it, not committed.
	editedA = evidence.SourceState{Commit: "a", Changes: "e", Tree: "te"}
)

func TestStateOf(t *testing.T) {
	summary := &Summary{Text: "done", At: t1, Source: codeA}
	tests := []struct {
		name string
		r    Report
		now  evidence.SourceState
		want evidence.ReportState
	}{
		{name: "nothing stored", r: Report{}, now: codeA, want: evidence.ReportStateDraft},
		{name: "a change request before any summary", r: Report{ChangeRequests: []ChangeRequest{{ID: 1, Body: "x", Open: true}}}, now: codeA, want: evidence.ReportStateDraft},
		{name: "a summary", r: Report{Version: 1, Summary: summary}, now: codeA, want: evidence.ReportStateReview},
		{name: "a summary on other code is still for review", r: Report{Version: 1, Summary: summary}, now: codeB, want: evidence.ReportStateReview},
		{
			name: "an open change request",
			r:    Report{Version: 1, Summary: summary, ChangeRequests: []ChangeRequest{{ID: 1, Body: "x", Open: true}}},
			now:  codeA, want: evidence.ReportStateDraft,
		},
		{
			name: "closed change requests do not count",
			r:    Report{Version: 2, Summary: summary, ChangeRequests: []ChangeRequest{{ID: 1, Body: "x"}}},
			now:  codeA, want: evidence.ReportStateReview,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StateOf(tt.r, tt.now); got != tt.want {
				t.Fatalf("StateOf = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSubmit(t *testing.T) {
	first, err := Submit(Report{}, "  what and why\n", FormatMarkdown, codeA, "", t1)
	if err != nil {
		t.Fatal(err)
	}
	want := Report{
		Version: 1, Summary: &Summary{Text: "what and why", Format: FormatMarkdown, At: t1, Source: codeA},
		Submissions: []Submission{{Version: 1, Head: "a", At: t1, Summary: "what and why"}},
		SubmittedAt: t1, UpdatedAt: t1,
	}
	if !reflect.DeepEqual(first, want) {
		t.Fatalf("first submit = %+v, want %+v", first, want)
	}

	asked, err := RequestChanges(first, "rename it", t2)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Submit(asked, "renamed", FormatMarkdown, codeB, "", t3)
	if err != nil {
		t.Fatal(err)
	}
	if second.Version != 2 || second.Summary.Text != "renamed" || second.Summary.Source != codeB || second.SubmittedAt != t3 || second.UpdatedAt != t3 {
		t.Fatalf("second submit = %+v", second)
	}
	if len(second.ChangeRequests) != 1 || second.ChangeRequests[0].Open {
		t.Fatalf("change requests = %+v, want the one closed", second.ChangeRequests)
	}
	// The earlier value is not changed through a shared slice.
	if !asked.ChangeRequests[0].Open {
		t.Fatal("Submit changed the report it was given")
	}

	if _, err := Submit(first, "s", FormatMarkdown, editedA, "", t2); !errors.Is(err, ErrUncommitted) {
		t.Fatalf("Submit on uncommitted changes error = %v, want ErrUncommitted", err)
	}

	for _, text := range []string{"", " \n\t"} {
		if _, err := Submit(first, text, FormatMarkdown, codeA, "", t2); !errors.Is(err, ErrEmpty) {
			t.Fatalf("Submit(%q) error = %v, want ErrEmpty", text, err)
		}
	}
}

func TestRequestChanges(t *testing.T) {
	submitted, _ := Submit(Report{}, "s", FormatMarkdown, codeA, "", t1)
	got, err := RequestChanges(submitted, " rename it ", t3)
	if err != nil {
		t.Fatal(err)
	}
	if got.UpdatedAt != t3 || got.Version != 1 || StateOf(got, codeA) != evidence.ReportStateDraft {
		t.Fatalf("after a change request: %+v; want a draft at the same version", got)
	}
	want := []ChangeRequest{{ID: 1, Body: "rename it", At: t3, Open: true, Version: 1}}
	if !reflect.DeepEqual(got.ChangeRequests, want) {
		t.Fatalf("change requests = %+v, want %+v", got.ChangeRequests, want)
	}
	again, _ := RequestChanges(got, "and test it", t3)
	if len(again.ChangeRequests) != 2 || again.ChangeRequests[1].ID != 2 || len(got.ChangeRequests) != 1 {
		t.Fatalf("second request = %+v", again.ChangeRequests)
	}
	if _, err := RequestChanges(submitted, "  ", t3); !errors.Is(err, ErrEmpty) {
		t.Fatalf("empty body error = %v, want ErrEmpty", err)
	}
}

func TestOpenRequests(t *testing.T) {
	r := Report{ChangeRequests: []ChangeRequest{{ID: 1, Body: "a"}, {ID: 2, Body: "b", Open: true}, {ID: 3, Body: "c", Open: true}}}
	if got := r.OpenRequests(); !reflect.DeepEqual(got, []string{"b", "c"}) {
		t.Fatalf("OpenRequests = %v", got)
	}
	if got := (Report{}).OpenRequests(); got == nil || len(got) != 0 {
		t.Fatalf("OpenRequests of an empty report = %#v, want an empty list", got)
	}
}

// A report nobody wrote to is none; anything stored makes it one.
func TestReportIsZero(t *testing.T) {
	asked, _ := RequestChanges(Report{}, "rename it", t1)
	submitted, _ := Submit(Report{}, "s", FormatMarkdown, codeA, "", t1)
	tests := []struct {
		name string
		r    Report
		want bool
	}{
		{name: "nothing stored", r: Report{}, want: true},
		{name: "a change request before any summary", r: asked},
		{name: "a summary", r: submitted},
		{name: "a delivery", r: Report{Delivery: &evidence.Delivery{State: evidence.DeliveryStateQueued}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.r.IsZero(); got != tt.want {
				t.Fatalf("IsZero = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestView(t *testing.T) {
	submitted, _ := Submit(Report{}, "s", FormatMarkdown, codeA, "", t1)

	v := NewView("816fc349d3fa", submitted, codeB, Facts{Branch: "feature"})
	if v.ID != "816fc349d3fa" || v.CheckoutID != v.ID || v.Version != 1 || v.State != evidence.ReportStateReview || v.Facts.Branch != "feature" {
		t.Fatalf("view = %+v", v)
	}
	if v.Summary == nil || !v.Summary.Stale || v.Summary.Text != "s" || !v.Summary.At.Equal(t1) {
		t.Fatalf("summary = %+v, want stale on other code", v.Summary)
	}
	if v.SubmittedAt == nil || !v.SubmittedAt.Equal(t1) || v.UpdatedAt == nil || !v.UpdatedAt.Equal(t1) {
		t.Fatalf("times = %v, %v", v.SubmittedAt, v.UpdatedAt)
	}
	if same := NewView("816fc349d3fa", submitted, committedA, Facts{}); same.Summary.Stale || same.State != evidence.ReportStateReview {
		t.Fatalf("on the same tree: stale %v, state %q", same.Summary.Stale, same.State)
	}
	if edited := NewView("816fc349d3fa", submitted, editedA, Facts{}); edited.Summary.Stale || edited.State != evidence.ReportStateReview {
		t.Fatalf("with edits not committed: stale %v, state %q", edited.Summary.Stale, edited.State)
	}

	empty := NewView("816fc349d3fa", Report{}, codeA, Facts{})
	if empty.State != evidence.ReportStateDraft || empty.Version != 0 || empty.Summary != nil || empty.SubmittedAt != nil || empty.UpdatedAt != nil {
		t.Fatalf("empty view = %+v", empty)
	}
	// Lists are never null in JSON.
	if empty.ChangeRequests == nil || empty.Facts.Commits == nil || empty.Facts.NewFailures == nil || empty.Facts.Conflicts == nil || empty.Facts.Verdict != nil {
		t.Fatalf("empty view lists = %+v", empty)
	}
}

func TestRef(t *testing.T) {
	if ref := Ref("816fc349d3fa", Report{}, codeA); ref != nil {
		t.Fatalf("Ref without a summary = %+v, want nil", ref)
	}
	asked, _ := RequestChanges(Report{}, "x", t1)
	if ref := Ref("816fc349d3fa", asked, codeA); ref != nil {
		t.Fatalf("Ref with only a change request = %+v, want nil", ref)
	}
	submitted, _ := Submit(Report{}, "s", FormatMarkdown, codeA, "", t1)
	ref := Ref("816fc349d3fa", submitted, codeA)
	if ref == nil || ref.ID != "816fc349d3fa" || ref.State != "review" || !ref.SubmittedAt.Equal(t1) || ref.OpenRequests != 0 {
		t.Fatalf("Ref = %+v", ref)
	}
	changes, _ := RequestChanges(submitted, "fix it", t2)
	if ref := Ref("816fc349d3fa", changes, codeA); ref == nil || ref.State != "draft" || ref.OpenRequests != 1 {
		t.Fatalf("Ref with an open request = %+v", ref)
	}
}
