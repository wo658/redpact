package checkout

import (
	"context"
	"errors"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

// fakeReports answers a report whose state is the tree the worktree holds,
// for the checkouts it knows.
type fakeReports map[string]bool

func (f fakeReports) Ref(id string, now func() evidence.SourceState) (*evidence.ReportRef, evidence.Delivery) {
	if !f[id] {
		return nil, evidence.NoDelivery()
	}
	return &evidence.ReportRef{ID: id, State: evidence.ReportState("on " + now().Tree), SubmittedAt: t0}, evidence.Delivery{State: evidence.DeliveryStateMerged, Into: "main"}
}

type sourceCounter struct {
	*fakeGit
	sources int
}

func (g *sourceCounter) Source(ctx context.Context, dir string) (evidence.SourceState, error) {
	g.sources++
	return g.fakeGit.Source(ctx, dir)
}

// A checkout carries its report as of the code its worktree holds now.
func TestReportFollowsTheWorktree(t *testing.T) {
	tests := []struct {
		name      string
		reports   fakeReports
		sourceErr error
		want      string
		// wantSources is how often the worktree is read per checkout read.
		wantSources int
	}{
		{name: "a report", reports: fakeReports{"aaaaaaaaaaaa": true}, want: "on t1", wantSources: 1},
		{name: "no report", reports: fakeReports{}, wantSources: 1},
		{name: "a worktree that cannot be read", reports: fakeReports{"aaaaaaaaaaaa": true}, sourceErr: errors.New("gone"), want: "on ", wantSources: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tested := evidence.SourceState{Commit: "c1", Tree: "t1"}
			git := &sourceCounter{fakeGit: &fakeGit{
				branches:   map[string]string{"/wt/a": "feature"},
				source:     map[string]evidence.SourceState{"/wt/a": tested},
				sourceErr:  tt.sourceErr,
				baseCommit: "b1",
			}}
			store := &fakeStore{}
			r := New(git, store, fakeClock{})
			r.UseReports(tt.reports)
			finished := run("r1", "aaaaaaaaaaaa", "/wt/a", evidence.StatusFinished, t0)
			finished.Source = &evidence.Source{Start: &tested, End: &tested}
			r.Note(context.Background(), finished)

			git.sources = 0
			got, _ := r.Get("aaaaaaaaaaaa")
			state := ""
			if got.Report != nil {
				state = string(got.Report.State)
			}
			if (got.Report != nil) != (tt.want != "") || state != tt.want {
				t.Fatalf("Get report = %+v, want state %q", got.Report, tt.want)
			}
			// The verdict and the report share one read of the worktree.
			if git.sources != tt.wantSources {
				t.Fatalf("worktree read %d times, want %d", git.sources, tt.wantSources)
			}
			list := r.List()
			if (list[0].Report != nil) != (tt.want != "") {
				t.Fatalf("List report = %+v", list[0].Report)
			}
			// The cache holds no report: it is worked out on every read.
			if last := store.saved[len(store.saved)-1]; last[0].Report != nil {
				t.Fatalf("cached report = %+v, want none", last[0].Report)
			}
		})
	}
}

// A checkout without a verdict yet, such as one whose first run is queued,
// still shows its report.
func TestReportWithoutAVerdict(t *testing.T) {
	git := &fakeGit{branches: map[string]string{"/wt/a": "feature"}, source: map[string]evidence.SourceState{"/wt/a": {Tree: "t1"}}}
	r := New(git, &fakeStore{}, fakeClock{})
	r.UseReports(fakeReports{"aaaaaaaaaaaa": true})
	r.Note(context.Background(), run("r1", "aaaaaaaaaaaa", "/wt/a", evidence.StatusQueued, t0))
	got, _ := r.Get("aaaaaaaaaaaa")
	if got.Report == nil || got.Report.State != "on t1" {
		t.Fatalf("report = %+v, want one read on t1", got.Report)
	}
}

// fakeDelivering answers a report with one delivery for every checkout.
type fakeDelivering evidence.Delivery

func (f fakeDelivering) Ref(id string, _ func() evidence.SourceState) (*evidence.ReportRef, evidence.Delivery) {
	return &evidence.ReportRef{ID: id, State: "review", SubmittedAt: t0}, evidence.Delivery(f).Whole()
}

// A queued delivery carries its place in the merge queue; one under way
// or done has none.
func TestDeliveryPosition(t *testing.T) {
	tests := []struct {
		name  string
		state evidence.DeliveryState
		queue Queue
		want  int
	}{
		{name: "queued", state: evidence.DeliveryStateQueued, queue: fakeQueue{"aaaaaaaaaaaa": 2}, want: 2},
		{name: "queued, no merge queue", state: evidence.DeliveryStateQueued},
		{name: "merging", state: evidence.DeliveryStateMerging, queue: fakeQueue{"aaaaaaaaaaaa": 1}},
		{name: "merged", state: evidence.DeliveryStateMerged, queue: fakeQueue{"aaaaaaaaaaaa": 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{}
			r := New(&fakeGit{branches: map[string]string{"/wt/a": "feature"}}, store, fakeClock{})
			r.UseReports(fakeDelivering{State: tt.state, How: evidence.HowMerge, Into: "main"})
			if tt.queue != nil {
				r.UseMergeQueue(tt.queue)
			}
			r.Note(context.Background(), run("r1", "aaaaaaaaaaaa", "/wt/a", evidence.StatusFinished, t0))

			got, _ := r.Get("aaaaaaaaaaaa")
			if got.Delivery == nil || got.Delivery.Position != tt.want {
				t.Fatalf("Get delivery = %+v, want position %d", got.Delivery, tt.want)
			}
			if list := r.List(); list[0].Delivery == nil || list[0].Delivery.Position != tt.want {
				t.Fatalf("List delivery = %+v, want position %d", list[0].Delivery, tt.want)
			}
		})
	}
}
