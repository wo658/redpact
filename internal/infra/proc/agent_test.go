package proc

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/domain/agent"
)

func TestAgentsExec(t *testing.T) {
	tests := []struct {
		name        string
		cmd         agent.Command
		env         []string
		stdin       string
		wantCode    int
		wantStarted bool
		wantOut     string
	}{
		{name: "prompt on stdin", cmd: agent.Command{Name: "cat"}, stdin: "fix it", wantStarted: true, wantOut: "fix it"},
		{name: "only the given env", cmd: agent.Command{Name: "sh", Args: []string{"-c", `echo "[$ONLY][$HOME]"; exit 3`}}, env: []string{"ONLY=1"}, wantCode: 3, wantStarted: true, wantOut: "[1][]\n"},
		{name: "missing CLI", cmd: agent.Command{Name: "redpact-no-such-cli"}, wantCode: -1, wantOut: "redpact-no-such-cli"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.cmd.Dir = t.TempDir()
			if tt.env == nil {
				tt.env = []string{"PATH=/usr/bin:/bin"}
			}
			var out bytes.Buffer
			code, started, _ := Agents{}.Exec(context.Background(), tt.cmd, tt.env, strings.NewReader(tt.stdin), &out)
			if code != tt.wantCode || started != tt.wantStarted || !strings.Contains(out.String(), tt.wantOut) {
				t.Fatalf("Exec = %d, %v, %q; want %d, %v, %q", code, started, out.String(), tt.wantCode, tt.wantStarted, tt.wantOut)
			}
		})
	}
	t.Run("absolute path that does not exist", func(t *testing.T) {
		var out bytes.Buffer
		_, started, err := Agents{}.Exec(context.Background(), agent.Command{Name: filepath.Join(t.TempDir(), "claude"), Dir: t.TempDir()}, nil, strings.NewReader(""), &out)
		if started || err == nil {
			t.Fatalf("started, err = %v, %v", started, err)
		}
	})
}
