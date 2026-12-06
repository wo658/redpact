package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/wo658/redpact/internal/domain/ident"
	"github.com/wo658/redpact/internal/domain/report"
)

// ReportFormat is the report.json layout this version writes.
const ReportFormat = 1

type reportRecord struct {
	Format int             `json:"format"`
	Report json.RawMessage `json:"report"`
}

// SaveReport writes reports/<checkout-id>/report.json. It is a record, kept
// like the runs (decision 0014).
func (s Store) SaveReport(checkoutID string, r report.Report) error {
	path, err := s.reportPath(checkoutID)
	if err != nil {
		return err
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	out, err := json.Marshal(reportRecord{Format: ReportFormat, Report: data})
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, out, 0o600)
}

// LoadReport reads a checkout's stored report; found is false when nobody
// reported on the checkout yet.
func (s Store) LoadReport(checkoutID string) (r report.Report, found bool, err error) {
	path, err := s.reportPath(checkoutID)
	if err != nil {
		return report.Report{}, false, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return report.Report{}, false, nil
	}
	if err != nil {
		return report.Report{}, false, err
	}
	var rec reportRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return report.Report{}, false, fmt.Errorf("report %s: %w", checkoutID, err)
	}
	switch {
	case rec.Format > ReportFormat:
		return report.Report{}, false, fmt.Errorf("report %s was written by a newer redpact (format %d)", checkoutID, rec.Format)
	case rec.Format < 1:
		return report.Report{}, false, fmt.Errorf("report %s: unknown format %d", checkoutID, rec.Format)
	}
	if err := json.Unmarshal(rec.Report, &r); err != nil {
		return report.Report{}, false, fmt.Errorf("report %s: %w", checkoutID, err)
	}
	return r, true, nil
}

// ReportIDs lists the checkouts that have a stored report, in ID order.
func (s Store) ReportIDs() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(s.Dir, "reports"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if !e.IsDir() || !ident.ValidCheckout(e.Name()) {
			continue
		}
		if _, err := os.Stat(filepath.Join(s.Dir, "reports", e.Name(), "report.json")); err == nil {
			ids = append(ids, e.Name())
		}
	}
	return ids, nil
}

func (s Store) reportPath(checkoutID string) (string, error) {
	// The ID comes from requests; its shape keeps the path in the folder.
	if !ident.ValidCheckout(checkoutID) {
		return "", fmt.Errorf("invalid checkout id %q", checkoutID)
	}
	return filepath.Join(s.Dir, "reports", checkoutID, "report.json"), nil
}
