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
	"time"
)

func TestSubmitDiagram(t *testing.T) {
	var posted map[string]string
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/diagrams", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&posted)
		if posted["html"] == "" {
			w.WriteHeader(400)
			fmt.Fprint(w, `{"error":{"code":"invalid_request","message":"the page is empty"}}`)
			return
		}
		fmt.Fprint(w, `{"projectId":"community","updatedAt":"2026-12-04T09:00:00Z","bytes":9,"url":"/api/projects/community/diagram/page?v=1"}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := Client{Addr: strings.TrimPrefix(srv.URL, "http://"), Token: "tok"}
	ctx := context.Background()

	got, err := c.SubmitDiagram(ctx, "/wt/a", []byte("<p>x</p>"))
	if err != nil {
		t.Fatal(err)
	}
	if got.ProjectID != "community" || got.Bytes != 9 || !got.UpdatedAt.Equal(time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("SubmitDiagram = %+v", got)
	}
	if want := srv.URL + "/api/projects/community/diagram/page?v=1"; got.Link != want {
		t.Fatalf("Link = %q, want %q", got.Link, want)
	}
	if posted["dir"] != "/wt/a" || posted["html"] != "<p>x</p>" {
		t.Fatalf("posted %v, want the dir and the page", posted)
	}
	var apiErr *Error
	if _, err := c.SubmitDiagram(ctx, "/wt/a", nil); !errors.As(err, &apiErr) || apiErr.Code != "invalid_request" {
		t.Fatalf("SubmitDiagram of nothing: error = %v, want invalid_request", err)
	}
}
