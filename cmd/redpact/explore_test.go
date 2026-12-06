package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExploratoryRequestKeepsConflictAsEvidence(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer private" {
			t.Error("request lost authorization")
		}
		w.Header().Set("Set-Cookie", "private")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte("already waiting"))
	}))
	defer server.Close()
	var out bytes.Buffer
	exchange, err := curlExchange(context.Background(), []string{"-i", "-X", "POST", "-H", "Authorization: Bearer private", "--data-raw", "user=one", server.URL + "/wait?token=private"}, &out)
	if err != nil || exchange.Method != "POST" || exchange.Status != "409" || exchange.Path != "/wait" || exchange.Response != "already waiting" || exchange.Request != "user=one" || !strings.Contains(out.String(), "409") {
		t.Fatalf("exchange=%+v terminal=%q err=%v", exchange, out.String(), err)
	}
}
