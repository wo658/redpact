package daemon

import (
	"context"
	"net/http"
	"net/url"

	"github.com/wo658/redpact/internal/domain/report"
)

// Report returns the work report of a checkout (decision 0014).
func (c Client) Report(ctx context.Context, checkoutID string) (report.View, error) {
	var v report.View
	err := c.call(ctx, http.MethodGet, "/api/reports/"+url.PathEscape(checkoutID), nil, &v)
	return v, err
}

// SubmitReport submits a summary in format for the worktree that contains
// dir and returns its report.
func (c Client) SubmitReport(ctx context.Context, dir, summary, format string) (report.View, error) {
	var v report.View
	err := c.call(ctx, http.MethodPost, "/api/reports", map[string]string{"dir": dir, "summary": summary, "format": format}, &v)
	return v, err
}

// ReportLink is the web page of a report.
func (c Client) ReportLink(id string) string {
	return "http://" + c.Addr + "/#/reports/" + url.PathEscape(id)
}
