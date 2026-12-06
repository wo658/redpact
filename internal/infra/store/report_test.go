package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/report"
)

const checkoutID = "816fc349d3fa"

func TestReportIDs(t *testing.T) {
	s := New(t.TempDir())
	if ids, err := s.ReportIDs(); err != nil || len(ids) != 0 {
		t.Fatalf("ReportIDs of an empty data folder = %v, %v", ids, err)
	}
	for _, id := range []string{"bbbbbbbbbbbb", checkoutID} {
		if err := s.SaveReport(id, report.Report{Version: 1, Delivery: &evidence.Delivery{State: evidence.DeliveryMerging, Into: "main"}}); err != nil {
			t.Fatal(err)
		}
	}
	// Folders that are not reports are skipped.
	for _, name := range []string{"not-an-id", "cccccccccccc"} {
		if err := os.MkdirAll(filepath.Join(s.Dir, "reports", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := s.ReportIDs()
	if want := []string{checkoutID, "bbbbbbbbbbbb"}; err != nil || !reflect.DeepEqual(ids, want) {
		t.Fatalf("ReportIDs = %v, %v; want %v", ids, err, want)
	}
	// The delivery is stored with the report.
	got, _, err := s.LoadReport(checkoutID)
	if err != nil || got.Delivery == nil || got.Delivery.State != evidence.DeliveryMerging || got.Delivery.Into != "main" {
		t.Fatalf("stored delivery = %+v, %v", got.Delivery, err)
	}
}

func TestReportRoundTrip(t *testing.T) {
	s := New(t.TempDir())
	if _, found, err := s.LoadReport(checkoutID); found || err != nil {
		t.Fatalf("LoadReport before any save = found %v, %v; want no report and no error", found, err)
	}

	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	code := evidence.SourceState{Commit: "abc", Changes: "", Tree: "t1"}
	want := report.Report{
		Version:        2,
		Summary:        &report.Summary{Text: "what and why", At: at, Source: code},
		ChangeRequests: []report.ChangeRequest{{ID: 1, Body: "rename it", At: at}},
		SubmittedAt:    at,
		UpdatedAt:      at,
	}
	if err := s.SaveReport(checkoutID, want); err != nil {
		t.Fatal(err)
	}
	got, found, err := s.LoadReport(checkoutID)
	if err != nil || !found || !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadReport = %+v, %v, %v; want %+v", got, found, err, want)
	}

	// The record is {"format": 1, "report": {...}} where 0014 says.
	path := filepath.Join(s.Dir, "reports", checkoutID, "report.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Format int
		Report struct {
			Version int
			Summary struct{ Text string }
		}
	}
	if err := json.Unmarshal(data, &rec); err != nil || rec.Format != 1 || rec.Report.Version != 2 || rec.Report.Summary.Text != "what and why" {
		t.Fatalf("report.json = %s (%v)", data, err)
	}
	// Written atomically: no temporary file is left beside it.
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("report folder holds %v (%v), want report.json alone", entries, err)
	}
}

func TestReportRejects(t *testing.T) {
	s := New(t.TempDir())
	for _, id := range []string{"", "../../etc", "816FC349D3FA", "816fc349d3f"} {
		if err := s.SaveReport(id, report.Report{}); err == nil {
			t.Errorf("SaveReport(%q): want an error", id)
		}
		if _, _, err := s.LoadReport(id); err == nil {
			t.Errorf("LoadReport(%q): want an error", id)
		}
	}

	tests := []struct {
		name string
		data string
	}{
		{name: "a newer format", data: `{"format": 2, "report": {}}`},
		{name: "no format", data: `{"report": {}}`},
		{name: "not JSON", data: `{`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(s.Dir, "reports", checkoutID, "report.json")
			if err := WriteFileAtomic(path, []byte(tt.data), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, found, err := s.LoadReport(checkoutID); err == nil || found {
				t.Fatalf("LoadReport = found %v, %v; want an error", found, err)
			}
		})
	}
}
