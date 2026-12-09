package api

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/config"
)

func TestMachineSettings(t *testing.T) {
	tests := []struct {
		name     string
		machine  config.Local
		err      error
		want     int
		wantBody string
	}{
		{
			name:     "listed with secrets named only",
			machine:  config.Local{DockerHost: "unix:///d.sock", Secrets: map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": "t"}},
			want:     http.StatusOK,
			wantBody: `{"port":23357,"portFixed":false,"dockerHost":"unix:///d.sock","secrets":["CLAUDE_CODE_OAUTH_TOKEN"]}`,
		},
		{
			name:     "config.json that cannot be used",
			err:      errors.New("config.json: docker.host must start with unix:// or tcp://"),
			want:     http.StatusUnprocessableEntity,
			wantBody: `"code":"config_invalid"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			s.machine, s.machineErr = tt.machine, tt.err
			resp := s.do(t, "GET", "/api/v1/machineSettings", "", nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.want || !strings.Contains(body, tt.wantBody) {
				t.Fatalf("GET /api/v1/machineSettings = %d %s, want %d containing %s", resp.StatusCode, body, tt.want, tt.wantBody)
			}
		})
	}
}
