package proc

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestRunStopsTheProcessGroup starts commands that leave a child sleeping
// and checks the child is gone when Run returns.
func TestRunStopsTheProcessGroup(t *testing.T) {
	tests := []struct {
		name    string
		line    string
		timeout time.Duration
		wantErr error
	}{
		{name: "on timeout", line: "sleep 30 & echo $! > pid; wait", timeout: 200 * time.Millisecond, wantErr: context.DeadlineExceeded},
		{name: "when SIGTERM is ignored", line: "trap '' TERM; sleep 30 & echo $! > pid; wait", timeout: 200 * time.Millisecond, wantErr: context.DeadlineExceeded},
		{name: "left behind after a normal exit", line: "sleep 30 > /dev/null 2>&1 & echo $! > pid"},
		{name: "holding the output open", line: "sleep 30 & echo $! > pid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			ctx := context.Background()
			if tt.timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tt.timeout)
				defer cancel()
			}
			start := time.Now()
			var out bytes.Buffer
			_, err := Shell{Grace: 200 * time.Millisecond}.Run(ctx, dir, tt.line, nil, &out)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if took := time.Since(start); took > 5*time.Second {
				t.Fatalf("Run took %v, want it to stop the command promptly", took)
			}
			data, err := os.ReadFile(filepath.Join(dir, "pid"))
			if err != nil {
				t.Fatal(err)
			}
			pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
			if err != nil {
				t.Fatal(err)
			}
			waitGone(t, pid)
		})
	}
}

// waitGone waits for a process to exit and be reaped by init.
func waitGone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	t.Fatalf("child process %d still running", pid)
}
