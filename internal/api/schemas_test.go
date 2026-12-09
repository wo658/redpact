package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/wo658/redpact/schema"
)

func TestSchemaRoutes(t *testing.T) {
	settings, err := schema.Read("settings")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		method   string
		path     string
		want     int
		wantType string
		wantBody string
		wantCode string
	}{
		{name: "list", method: "GET", path: "/api/v1/schemas", want: 200, wantType: "application/json", wantBody: `{"schemas":["config","settings","stack"]}` + "\n"},
		{name: "get", method: "GET", path: "/api/v1/schemas/settings", want: 200, wantType: "application/schema+json", wantBody: string(settings)},
		{name: "unknown", method: "GET", path: "/api/v1/schemas/test-output", want: 404, wantCode: "not_found"},
		{name: "a file name", method: "GET", path: "/api/v1/schemas/settings.schema.json", want: 404, wantCode: "not_found"},
		{name: "written", method: "POST", path: "/api/v1/schemas/settings", want: 404, wantCode: "not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			resp := s.do(t, tt.method, tt.path, "", nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.want {
				t.Fatalf("status = %d, want %d: %s", resp.StatusCode, tt.want, body)
			}
			if tt.wantCode != "" {
				var out ErrorBody
				if err := json.Unmarshal([]byte(body), &out); err != nil || out.Error.Code != tt.wantCode {
					t.Fatalf("body = %s, want code %s", body, tt.wantCode)
				}
				return
			}
			if got := resp.Header.Get("Content-Type"); got != tt.wantType {
				t.Fatalf("Content-Type = %q, want %q", got, tt.wantType)
			}
			if body != tt.wantBody {
				t.Fatalf("body =\n%s\nwant\n%s", body, tt.wantBody)
			}
		})
	}
}

// The schemas are served to anyone the runtime serves, as every route is,
// and not without its token.
func TestSchemaRoutesNeedTheToken(t *testing.T) {
	s := newServer(t, nil)
	resp := s.do(t, "GET", "/api/v1/schemas", "", map[string]string{"Authorization": ""})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}
