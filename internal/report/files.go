package report

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/store"
)

// fileFormat is the report.json layout this version writes.
const fileFormat = 1

// Files keeps reports in a Redpact data folder, one file per checkout.
type Files struct {
	// Dir is the data folder.
	Dir string
}

type reportRecord struct {
	Format int             `json:"format"`
	Report json.RawMessage `json:"report"`
}

// SaveReport writes reports/<checkout-id>/report.json. It is a record, kept
// like the runs.
func (s Files) SaveReport(checkoutID string, r Report) error {
	path, err := s.reportPath(checkoutID)
	if err != nil {
		return err
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	out, err := json.Marshal(reportRecord{Format: fileFormat, Report: data})
	if err != nil {
		return err
	}
	return store.WriteFileAtomic(path, out, 0o600)
}

// LoadReport reads a checkout's stored report; found is false when nobody
// reported on the checkout yet.
func (s Files) LoadReport(checkoutID string) (r Report, found bool, err error) {
	path, err := s.reportPath(checkoutID)
	if err != nil {
		return Report{}, false, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Report{}, false, nil
	}
	if err != nil {
		return Report{}, false, err
	}
	var rec reportRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return Report{}, false, fmt.Errorf("report %s: %w", checkoutID, err)
	}
	switch {
	case rec.Format > fileFormat:
		return Report{}, false, fmt.Errorf("report %s was written by a newer redpact (format %d)", checkoutID, rec.Format)
	case rec.Format < 1:
		return Report{}, false, fmt.Errorf("report %s: unknown format %d", checkoutID, rec.Format)
	}
	if err := json.Unmarshal(rec.Report, &r); err != nil {
		return Report{}, false, fmt.Errorf("report %s: %w", checkoutID, err)
	}
	return r, true, nil
}

// ReportIDs lists the checkouts that have a stored report, in ID order.
func (s Files) ReportIDs() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(s.Dir, "reports"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if !e.IsDir() || !evidence.ValidCheckoutID(e.Name()) {
			continue
		}
		if _, err := os.Stat(filepath.Join(s.Dir, "reports", e.Name(), "report.json")); err == nil {
			ids = append(ids, e.Name())
		}
	}
	return ids, nil
}

func (s Files) reportPath(checkoutID string) (string, error) {
	// The ID comes from requests; its shape keeps the path in the folder.
	if !evidence.ValidCheckoutID(checkoutID) {
		return "", fmt.Errorf("invalid checkout id %q", checkoutID)
	}
	return filepath.Join(s.Dir, "reports", checkoutID, "report.json"), nil
}
