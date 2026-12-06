package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReportCalls(t *testing.T) {
	var posted map[string]string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/reports/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			return
		}
		if r.PathValue("id") != "aaaaaaaaaaaa" {
			w.WriteHeader(404)
			fmt.Fprint(w, `{"error":{"code":"not_found","message":"unknown checkout"}}`)
			return
		}
		fmt.Fprint(w, `{"id":"aaaaaaaaaaaa","checkoutId":"aaaaaaaaaaaa","version":0,"state":"draft","summary":null,"facts":{"branch":"feature"},"changeRequests":[]}`)
	})
	mux.HandleFunc("POST /api/reports", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&posted)
		if posted["summary"] == "" {
			w.WriteHeader(400)
			fmt.Fprint(w, `{"error":{"code":"invalid_request","message":"the text is empty"}}`)
			return
		}
		fmt.Fprint(w, `{"id":"aaaaaaaaaaaa","version":1,"state":"review","summary":{"text":"s","stale":false}}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := Client{Addr: strings.TrimPrefix(srv.URL, "http://"), Token: "tok"}
	ctx := context.Background()

	got, err := c.Report(ctx, "aaaaaaaaaaaa")
	if err != nil || got.ID != "aaaaaaaaaaaa" || got.State != "draft" || got.Facts.Branch != "feature" {
		t.Fatalf("Report = %+v, %v", got, err)
	}
	var apiErr *Error
	if _, err := c.Report(ctx, "bbbbbbbbbbbb"); !errors.As(err, &apiErr) || apiErr.Code != "not_found" {
		t.Fatalf("Report of an unknown checkout: error = %v, want not_found", err)
	}

	got, err = c.SubmitReport(ctx, "/wt/a", "s", "markdown")
	if err != nil || got.Version != 1 || got.State != "review" || got.Summary == nil || got.Summary.Text != "s" {
		t.Fatalf("SubmitReport = %+v, %v", got, err)
	}
	if posted["dir"] != "/wt/a" || posted["summary"] != "s" || posted["format"] != "markdown" {
		t.Fatalf("posted %v, want the dir, the summary and its format", posted)
	}
	if _, err := c.SubmitReport(ctx, "/wt/a", "", "markdown"); !errors.As(err, &apiErr) || apiErr.Code != "invalid_request" {
		t.Fatalf("SubmitReport without text: error = %v, want invalid_request", err)
	}
	if got, want := c.ReportLink("aaaaaaaaaaaa"), srv.URL+"/#/reports/aaaaaaaaaaaa"; got != want {
		t.Fatalf("ReportLink = %q, want %q", got, want)
	}
}
