package proc

import (
	"context"
	"strings"
	"testing"
)

func TestSystemOutput(t *testing.T) {
	out, err := System{}.Output(context.Background(), "sh", "-c", "echo hi")
	if err != nil || out != "hi\n" {
		t.Fatalf("Output = %q, %v; want \"hi\\n\"", out, err)
	}
	_, err = System{}.Output(context.Background(), "sh", "-c", "echo oops >&2; exit 1")
	if err == nil || !strings.Contains(err.Error(), "oops") {
		t.Fatalf("error = %v, want it to carry stderr", err)
	}
}

func TestSystemLookPath(t *testing.T) {
	if _, err := (System{}).LookPath("sh"); err != nil {
		t.Fatalf("LookPath(sh): %v", err)
	}
	if _, err := (System{}).LookPath("redpact-no-such-program"); err == nil {
		t.Fatal("LookPath found a program that does not exist")
	}
}
