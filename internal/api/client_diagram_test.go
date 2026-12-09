package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/diagram"
)

func TestClientDiagram(t *testing.T) {
	var posted DiagramRequest
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/api/agent/diagrams" || r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&posted)
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"ok":false,"error":{"code":"no_worktree","message":"x"},"next":"n"}`))
	}))
	defer srv.Close()
	c := Client{Addr: strings.TrimPrefix(srv.URL, "http://"), Token: "tok"}
	ctx := context.Background()

	req := DiagramRequest{Dir: "/wt/a", HTML: "<p>x</p>", File: "arch.html"}
	out, err := c.Diagram(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if posted != req || out.Error == nil || out.Error.Code != "no_worktree" || out.Next != "n" {
		t.Fatalf("posted %+v, answer %+v", posted, out)
	}
	// A page the runtime would refuse is not sent.
	out, err = c.Diagram(ctx, DiagramRequest{Dir: "/wt/a", HTML: strings.Repeat("a", diagram.MaxBytes+1), File: "huge.html"})
	if err != nil || calls != 1 || out.Error == nil || out.Error.Code != "too_large" || out.Next == "" {
		t.Fatalf("calls %d, answer %+v, error %v", calls, out, err)
	}
}
