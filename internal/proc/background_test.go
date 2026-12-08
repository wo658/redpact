package proc

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestStartRunsUntilStopped(t *testing.T) {
	dir := t.TempDir()
	child := filepath.Join(dir, "child")
	var out syncBuffer
	bg, err := Shell{Grace: time.Second}.Start(dir, "echo up; (sleep 30; touch "+child+") & sleep 30", nil, &out)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-bg.Exited():
		t.Fatal("exited before it was stopped")
	case <-time.After(200 * time.Millisecond):
	}
	bg.Stop()
	select {
	case <-bg.Exited():
	default:
		t.Fatal("Stop returned before the command ended")
	}
	if !strings.Contains(out.String(), "up") {
		t.Fatalf("output = %q", out.String())
	}
	time.Sleep(100 * time.Millisecond)
	if _, err := os.Stat(child); err == nil {
		t.Fatal("a child process survived Stop")
	}
}

func TestStartReportsTheExitCode(t *testing.T) {
	bg, err := Shell{}.Start(t.TempDir(), "exit 3", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-bg.Exited():
	case <-time.After(5 * time.Second):
		t.Fatal("did not exit")
	}
	if bg.ExitCode() != 3 {
		t.Fatalf("code = %d", bg.ExitCode())
	}
	bg.Stop()
}
