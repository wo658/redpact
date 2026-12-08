package proc

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCurlKeepsConflictAsEvidence(t *testing.T) {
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
	exchange, err := Curl(context.Background(), []string{"-i", "-X", "POST", "-H", "Authorization: Bearer private", "--data-raw", "user=one", server.URL + "/wait?token=private"}, &out)
	if err != nil || exchange.Method != "POST" || exchange.Status != "409" || exchange.Path != "/wait" || exchange.Response != "already waiting" || exchange.Request != "user=one" || !strings.Contains(out.String(), "409") {
		t.Fatalf("exchange=%+v terminal=%q err=%v", exchange, out.String(), err)
	}
}

func TestCurlRefusesArguments(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"no URL", []string{"-i"}, "expected one HTTP URL"},
		{"not HTTP", []string{"file:///etc/passwd"}, "expected one HTTP URL"},
		{"a file as data", []string{"-d", "@secrets", "http://127.0.0.1:1/"}, "use literal request data"},
		{"an unknown flag", []string{"-o", "out", "http://127.0.0.1:1/"}, `unexpected curl argument "-o"`},
		{"a flag without its value", []string{"http://127.0.0.1:1/", "-H"}, "missing value for -H"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Curl(context.Background(), tc.args, &bytes.Buffer{})
			if err == nil || err.Error() != tc.want || got.Method != "" {
				t.Fatalf("Curl = %+v, %v; want no request and %q", got, err, tc.want)
			}
			if !errors.As(err, new(CurlArgError)) {
				t.Fatalf("Curl err = %T, want a CurlArgError the caller can tell apart", err)
			}
		})
	}
}
