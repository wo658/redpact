package report

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

// fakeMergeCheckGit records what WorkMerged was asked.
type fakeMergeCheckGit struct {
	head, into string
	merged     bool
	err        error
	asked      bool
}

func (g *fakeMergeCheckGit) WorkMerged(_ context.Context, _, head, into string) (bool, error) {
	g.head, g.into, g.asked = head, into, true
	return g.merged, g.err
}

func TestMergeCheck(t *testing.T) {
	const root = "/repo/wt"
	merged := &evidence.Delivery{State: evidence.DeliveryStateMerged, Version: 2, Head: "h2", Into: "main"}
	tests := []struct {
		name               string
		report             *Report // nil: no report
		corrupt            bool    // report.json cannot be read
		gitErr             error
		wantHead, wantInto string
		wantErr            bool
	}{
		{name: "no report asks git alone"},
		{name: "not delivered", report: &Report{Version: 2}},
		{
			name:     "a merged delivery of this version proves the head landed",
			report:   &Report{Version: 2, Delivery: merged},
			wantHead: "h2", wantInto: "main",
		},
		{name: "a merged delivery of an older version does not", report: &Report{Version: 3, Delivery: merged}},
		{
			name:   "a delivery not merged yet does not",
			report: &Report{Version: 2, Delivery: &evidence.Delivery{State: evidence.DeliveryStateQueued, Version: 2, Head: "h2", Into: "main"}},
		},
		{name: "git fails", gitErr: errors.New("not a repository"), wantErr: true},
		{name: "an unreadable report stops before git", corrupt: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := Files{Dir: t.TempDir()}
			if tt.report != nil {
				if err := files.SaveReport(evidence.CheckoutID(root), *tt.report); err != nil {
					t.Fatal(err)
				}
			}
			if tt.corrupt {
				dir := filepath.Join(files.Dir, "reports", evidence.CheckoutID(root))
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "report.json"), []byte("{"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			git := &fakeMergeCheckGit{merged: true, err: tt.gitErr}
			got, err := MergeCheck{Files: files, Git: git}.Merged(context.Background(), root)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Merged error = %v, want error %v", err, tt.wantErr)
			}
			if !tt.wantErr && !got {
				t.Fatal("Merged = false, want git's answer")
			}
			if tt.corrupt == git.asked {
				t.Fatalf("git asked = %v with corrupt report %v", git.asked, tt.corrupt)
			}
			if git.head != tt.wantHead || git.into != tt.wantInto {
				t.Fatalf("asked git for head %q into %q, want %q into %q", git.head, git.into, tt.wantHead, tt.wantInto)
			}
		})
	}
}
