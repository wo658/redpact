package api

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/domain/config"
)

func TestMachineSettings(t *testing.T) {
	tests := []struct {
		name     string
		machine  config.MachineListing
		err      error
		want     int
		wantBody string
	}{
		{
			name:     "listed with secrets named only",
			machine:  config.MachineListing{Port: 23357, DockerHost: "unix:///d.sock", Secrets: []string{"CLAUDE_CODE_OAUTH_TOKEN"}},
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
			resp := s.do(t, "GET", "/api/machine", "", nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.want || !strings.Contains(body, tt.wantBody) {
				t.Fatalf("GET /api/machine = %d %s, want %d containing %s", resp.StatusCode, body, tt.want, tt.wantBody)
			}
		})
	}
}

func TestLocalValueNames(t *testing.T) {
	s := newServer(t, nil)
	s.localNames = map[string][]string{"r1": {"DATABASE_URL", "OPENAI_API_KEY"}}
	tests := []struct{ repo, want string }{
		{repo: "r1", want: `{"names":["DATABASE_URL","OPENAI_API_KEY"]}`},
		{repo: "r2", want: `{"names":[]}`},
	}
	for _, tt := range tests {
		body := readBody(t, s.do(t, "GET", "/api/repos/"+tt.repo+"/local-values", "", nil))
		if strings.TrimSpace(body) != tt.want {
			t.Fatalf("local values of %s = %s, want %s", tt.repo, body, tt.want)
		}
	}
}
